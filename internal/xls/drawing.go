package xls

import (
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// The types of the objects of shapes kells reads, of FtCmo ([MS-XLS]
// 2.5.143): the others, charts, comments, controls, it leaves out; groups
// it reads as groups.
var drawnObjects = map[uint16]bool{0x01: true, 0x02: true, 0x03: true, 0x06: true, 0x08: true, 0x1E: true}

// drawing reads a record of the drawings of a sheet: a piece of its
// OfficeArt, the object of a shape or the text of a text box. It reports
// whether r is one. The CONTINUE records after an OBJ record, and after
// the text of a TXO record, go on with the OfficeArt, as some writers
// give it.
func (sr *sheetReader) drawing(r *record) bool {
	more := r.more
	switch r.typ {
	case recMsoDrawing:
		sr.art = append(sr.art, r.data...)
	case recObj:
		// The first subrecord, FtCmo, gives the type of the object.
		if binx.U16(r.data, 0) == 0x15 {
			sr.objs = append(sr.objs, binx.U16(r.data, 4))
		} else {
			sr.objs = append(sr.objs, 0)
		}
	case recTxo:
		var box txoBox
		box, more = sr.txo(r)
		sr.texts = append(sr.texts, box)
	default:
		return false
	}
	for _, m := range more {
		sr.art = append(sr.art, m...)
	}
	return true
}

// txoBox is the text of a text box of a TXO record: its paragraphs, and
// how it sits in the box, where from top to bottom and its direction.
type txoBox struct {
	paras []*model.Paragraph
	frame model.TextFrame
}

// txoAnchors are the anchors of the text of a TXO record by its value,
// those that spread the lines at the top.
var txoAnchors = map[uint16]model.VAlign{1: model.VAlignTop, 2: model.VAlignMiddle, 3: model.VAlignBottom, 4: model.VAlignTop, 7: model.VAlignTop}

// txoDirections are the directions of the text of a TXO record by its
// rotation: the letters stacked run down as a turned text does.
var txoDirections = map[uint16]model.TextDirection{1: model.Vertical, 2: model.Vertical270, 3: model.Vertical}

// txoAligns are the alignments of the text of a TXO record by its value.
var txoAligns = map[uint16]model.Align{1: model.AlignLeft, 2: model.AlignCenter, 3: model.AlignRight, 4: model.AlignJustify, 7: model.AlignJustify}

// txo returns the text box of a TXO record r, and the CONTINUE records
// after it that hold something else: its characters come first, each
// record of them a byte that says whether they take two bytes, then those
// characters; then come the runs of their fonts, each the character it
// starts at and its font.
func (sr *sheetReader) txo(r *record) (txoBox, [][]byte) {
	var box txoBox
	if a, ok := txoAnchors[binx.U16(r.data, 0)>>4&7]; ok {
		box.frame.Anchor = model.Some(a)
	}
	box.frame.Direction = txoDirections[binx.U16(r.data, 2)]
	paras, more := sr.txoText(r)
	box.paras = paras
	return box, more
}

// txoText returns the paragraphs of the text of a TXO record r, and the
// CONTINUE records after it that hold something else.
func (sr *sheetReader) txoText(r *record) ([]*model.Paragraph, [][]byte) {
	n, size := int(binx.U16(r.data, 10)), int(binx.U16(r.data, 12))
	var u []uint16
	more := r.more
	for len(more) > 0 && len(u) < n {
		m := more[0]
		more = more[1:]
		if len(m) == 0 {
			continue
		}
		if m[0]&1 != 0 {
			for i := 1; i+1 < len(m) && len(u) < n; i += 2 {
				u = append(u, binx.U16(m, i))
			}
		} else {
			for i := 1; i < len(m) && len(u) < n; i++ {
				u = append(u, uint16(m[i]))
			}
		}
	}
	var runs []byte
	for n > 0 && len(runs) < size && len(more) > 0 {
		runs = append(runs, more[0]...)
		more = more[1:]
	}
	if len(u) == 0 {
		return nil, more
	}
	align, hasAlign := txoAligns[binx.U16(r.data, 0)>>1&7]
	p := &model.Paragraph{}
	if hasAlign {
		p.Format.Align = model.Some(align)
	}
	paras := []*model.Paragraph{p}
	// add adds the characters from to end of the font of the run at i.
	add := func(from, end int, f model.RunFormat) {
		for i := from; i < end; i++ {
			if u[i] != '\r' && u[i] != '\n' {
				continue
			}
			if i > from {
				p.Runs = append(p.Runs, &model.Run{Text: string(utf16.Decode(u[from:i])), Format: f})
			}
			if u[i] == '\r' && i+1 < end && u[i+1] == '\n' {
				i++
			}
			from = i + 1
			p = &model.Paragraph{Format: p.Format}
			paras = append(paras, p)
		}
		if end > from {
			p.Runs = append(p.Runs, &model.Run{Text: string(utf16.Decode(u[from:end])), Format: f})
		}
	}
	fontOf := func(i int) model.RunFormat {
		f := sr.font(&xf{font: i})
		if !f.Color.Set {
			f.Color = model.Some[model.Color](0) // automatic: black
		}
		return f
	}
	at, font := 0, fontOf(0)
	for i := 0; i+8 <= len(runs); i += 8 {
		ich := min(int(binx.U16(runs, i)), len(u))
		if ich > at {
			add(at, ich, font)
			at = ich
		}
		font = fontOf(int(binx.U16(runs, i+2)))
	}
	add(at, len(u), font)
	return paras, more
}

// settleDrawings reads the drawings of the sheet from its OfficeArt, the
// types of their objects and the texts of their text boxes, once its sizes
// are known: those of the drawing kells models, not in a group, a line, a
// rectangle, an ellipse, a text box or a picture, placed by their cells.
func (sr *sheetReader) settleDrawings() {
	if len(sr.art) == 0 {
		return
	}
	dg, _, ok := msbin.ReadRecord(sr.art, 0)
	if !ok || dg.Type != msbin.RecDgContainer {
		return
	}
	root, ok := dg.Child(msbin.RecSpgrContainer)
	if !ok {
		return
	}
	var store []msbin.Record
	if dgg, _, ok := msbin.ReadRecord(sr.reader.art, 0); ok && dgg.Type == msbin.RecDggContainer {
		if bs, ok := dgg.Child(msbin.RecBStoreContainer); ok {
			store = bs.Children()
		}
	}
	// The colors shapes name by index: those of the palette, then those of
	// the text and of the background of windows.
	scheme := make([]model.Color, 66)
	for i := range 64 {
		scheme[i], _ = sr.color(i)
	}
	scheme[64], scheme[65] = 0x000000, 0xFFFFFF
	obj, texts := 0, 0
	spids := map[uint32]*model.Shape{} // the shapes read, by id, which the rules of connectors join them by
	defer msbin.Connect(dg, spids)
	// next returns the type of the object of the shape sp and the
	// paragraphs of its text box, which come in the order of the shapes.
	next := func(sp msbin.Record) (uint16, txoBox) {
		ot, text := uint16(0), txoBox{}
		if _, ok := sp.Child(msbin.RecClientData); ok && obj < len(sr.objs) {
			ot = sr.objs[obj]
			obj++
		}
		if _, ok := sp.Child(msbin.RecClientTextbox); ok && texts < len(sr.texts) {
			text = sr.texts[texts]
			texts++
		}
		return ot, text
	}
	// drawn returns the shape of sp, with its text, nil for an object
	// kells leaves out.
	drawn := func(sp msbin.Record) *model.Shape {
		ot, text := next(sp)
		if !drawnObjects[ot] {
			return nil
		}
		s := sr.look(sp, store, scheme)
		if id, ok := msbin.ShapeID(sp); ok && s != nil {
			spids[id] = s
		}
		if s != nil && s.Kind != model.LineShape && s.Kind != model.PictureShape {
			s.Paragraphs = text.paras
			// Excel keeps where the text sits and its direction in the TXO.
			if text.frame.Anchor.Set {
				s.Text.Anchor = text.frame.Anchor
			}
			if text.frame.Direction != model.Horizontal {
				s.Text.Direction = text.frame.Direction
			}
			model.SettleText(s)
		}
		return s
	}
	for i, c := range root.Children() {
		switch c.Type {
		case msbin.RecSpContainer:
			if i == 0 {
				next(c) // the group of all the shapes
				continue
			}
			cells, frame, ok := sr.place(c)
			if s := drawn(c); s != nil && ok {
				s.Cells, s.Frame, s.Rotation = cells, frame, msbin.Rotation(msbin.ShapeProps(c))
				msbin.SetGeometry(s, c)
				sr.sh.Drawings = append(sr.sh.Drawings, s)
			}
		case msbin.RecSpgrContainer:
			// A group, placed by the anchor of its first shape, which is
			// the group itself.
			kids := c.Children()
			if len(kids) == 0 {
				continue
			}
			cells, frame, ok := sr.place(kids[0])
			g := msbin.Group(c, frame, func(sp msbin.Record, self bool) *model.Shape {
				if self {
					next(sp)
					return nil
				}
				return drawn(sp)
			})
			if g != nil && ok {
				g.Cells, g.Action = cells, msbin.Click(msbin.ShapeProps(kids[0]), sr.decode)
				sr.sh.Drawings = append(sr.sh.Drawings, g)
			}
		}
	}
}

// place returns where the SpContainer sp is placed by its anchor in the
// cells of the sheet, the offsets of its corners in 1024ths of the width
// of their column and in 256ths of the height of their row, and its frame
// on the sheet, turned back where its anchor is that of the shape turned;
// false for a shape without anchor.
func (sr *sheetReader) place(sp msbin.Record) (model.CellAnchor, model.Rect, bool) {
	a, ok := sp.Child(msbin.RecClientAnchor)
	if !ok || len(a.Data) < 18 {
		return model.CellAnchor{}, model.Rect{}, false
	}
	sh, d := sr.sh, a.Data
	width, height := sr.width, sr.height
	if width == 0 {
		width = model.ExcelColumnWidth
	}
	if height == 0 {
		height = model.ExcelRowHeight
	}
	point := func(off int) model.CellPoint {
		col := min(int(binx.U16(d, off)), model.MaxColumns-1)
		row := min(int(binx.U16(d, off+4)), model.MaxRows-1)
		return model.CellPoint{
			Col: col, Row: row,
			X: sh.ColumnWidth(col, width) * int64(min(binx.U16(d, off+2), 1024)) / 1024,
			Y: sh.RowHeight(row, height) * int64(min(binx.U16(d, off+6), 256)) / 256,
		}
	}
	cells := model.CellAnchor{From: point(2), To: point(10)}
	// Its flags: kept in place when the cells move, kept in size when
	// they change theirs.
	switch flags := binx.U16(d, 0); {
	case flags&1 != 0:
		cells.Move = model.Fixed
	case flags&2 != 0:
		cells.Move = model.MoveOnly
	}
	x0, y0 := sh.Place(cells.From, width, height)
	x1, y1 := sh.Place(cells.To, width, height)
	frame := model.Rect{X: x0, Y: y0, Width: max(x1-x0, 0), Height: max(y1-y0, 0)}
	if f := msbin.Unturned(frame, msbin.ShapeProps(sp)); f != frame {
		frame = f
		cells.From = sh.PointAt(f.X, f.Y, width, height)
		cells.To = sh.PointAt(f.X+f.Width, f.Y+f.Height, width, height)
	}
	return cells, frame, true
}

// look returns the shape of the SpContainer sp, unplaced: a picture, of the
// pictures of store, a line, a text box or a shape of a preset geometry,
// which msbin.SetGeometry gives it once placed, its colors by index from
// scheme. It returns nil for a shape of no type, or a picture kells does
// not take.
func (sr *sheetReader) look(sp msbin.Record, store []msbin.Record, scheme []model.Color) *model.Shape {
	s := &model.Shape{}
	props := msbin.ShapeProps(sp)
	s.Alt, s.Action = props[msbin.PropDescription].Text(), msbin.Click(props, sr.decode)
	typ, flags, ok := msbin.ShapeType(sp)
	if !ok {
		return nil
	}
	s.FlipH, s.FlipV = flags&msbin.FSPFlipH != 0, flags&msbin.FSPFlipV != 0
	if pib, ok := props[msbin.PropPib]; ok {
		s.Kind = model.PictureShape
		if i := int(pib.Value); pib.Complex == nil && i >= 1 && i <= len(store) {
			s.Picture = msbin.Picture(store[i-1], nil)
		}
		msbin.Paint(s, props, scheme, nil, false, false)
		s.HasFill = false
		return msbin.FinishPicture(s, props, "")
	}
	switch {
	case typ == msbin.SptLine || flags&msbin.FSPConnector != 0 || typ == msbin.SptStraightConnector:
		s.Kind = model.LineShape
		s.Geometry = msbin.LineGeometry(int(typ), props, s.Frame)
		msbin.Paint(s, props, scheme, nil, false, true)
		s.HasFill, s.Fill = false, 0
		return s
	case typ == msbin.SptTextBox:
		s.Kind = model.TextBoxShape
	default:
		s.Kind = model.DrawnShape // of the geometry of its type, once placed
	}
	msbin.Paint(s, props, scheme, func(i int) *model.Picture {
		if i < 1 || i > len(store) {
			return nil
		}
		return msbin.Picture(store[i-1], nil)
	}, true, true)
	s.Text = msbin.TextFrame(props)
	return s
}
