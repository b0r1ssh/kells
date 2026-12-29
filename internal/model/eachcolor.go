package model

// EachColor implements Colored.
func (d *Document) EachColor(fn func(c *Color)) {
	d.DefaultRun.EachColor(fn)
	for _, s := range d.Styles {
		s.Run.EachColor(fn)
	}
	for _, l := range d.Lists {
		for i := range l.Levels {
			eachOpt(&l.Levels[i].Color, fn)
		}
	}
	d.TableStyles.EachColor(fn)
	d.Background.EachColor(fn)
	for _, blocks := range d.Texts() {
		for _, b := range blocks {
			switch b := b.(type) {
			case *Paragraph:
				b.EachColor(fn)
			case *Table:
				b.EachColor(fn)
			}
		}
	}
}

// EachColor implements Colored.
func (p *Presentation) EachColor(fn func(c *Color)) {
	p.eachColorOut(fn)
	for _, page := range p.Pages() {
		if page.OwnTheme() == nil {
			eachColor(page, fn)
		}
	}
}

// eachColorOut calls fn on the colors of p out of its pages: those of its table
// styles and of the notes of its slides.
func (p *Presentation) eachColorOut(fn func(c *Color)) {
	p.TableStyles.EachColor(fn)
	for _, s := range p.Slides {
		for _, n := range s.Notes {
			n.EachColor(fn)
		}
	}
}

// eachColor calls fn on the colors of page, but those of the notes of a slide,
// and on those of the page its file has: see Original.Remember.
func eachColor(page Page, fn func(c *Color)) {
	if read := Remembered(page); read != nil {
		eachColor(read, fn)
	}
	shapes, background := page.Drawn()
	background.EachColor(fn)
	for _, sh := range *shapes {
		sh.EachColor(fn)
	}
	if m, ok := page.(*Master); ok {
		m.Titles.EachColor(fn)
		m.Content.EachColor(fn)
	}
}

func (ls TextLevels) EachColor(fn func(c *Color)) {
	for i := range ls {
		ls[i].Run.EachColor(fn)
		if ls[i].Label.Set {
			eachOpt(&ls[i].Label.Value.Color, fn)
		}
	}
}

// EachColor implements Colored.
func (wb *Workbook) EachColor(fn func(c *Color)) {
	wb.TableStyles.EachColor(fn)
	wb.Font.EachColor(fn)
	for i := range wb.Formats {
		f := &wb.Formats[i]
		eachOpt(&f.Color, fn)
		eachOpt(&f.Fill, fn)
		for _, b := range []*Border{&f.Top, &f.Bottom, &f.Left, &f.Right} {
			b.EachColor(fn)
		}
	}
	wb.formatIDs = nil // of the formats before
	for _, s := range wb.Sheets {
		eachOpt(&s.TabColor, fn)
		for _, sh := range s.Drawings {
			sh.EachColor(fn)
		}
	}
}

func eachOpt(o *Opt[Color], fn func(c *Color)) {
	if o.Set {
		fn(&o.Value)
	}
}

func (f *RunFormat) EachColor(fn func(c *Color)) {
	eachOpt(&f.Color, fn)
	eachOpt(&f.Highlight, fn)
}

func (b *Border) EachColor(fn func(c *Color)) {
	if b.Style != NoBorder {
		fn(&b.Color)
	}
}

func (f *CellFill) EachColor(fn func(c *Color)) {
	if f.Filled {
		fn(&f.Color)
	}
}

func (f *Filling) EachColor(fn func(c *Color)) {
	if !f.HasFill {
		return
	}
	fn(&f.Fill)
	if f.Gradient != nil {
		for i := range f.Gradient.Stops {
			fn(&f.Gradient.Stops[i].Color)
		}
	}
	if f.Pattern != nil {
		fn(&f.Pattern.Foreground)
		fn(&f.Pattern.Background)
	}
}

func (p *Paragraph) EachColor(fn func(c *Color)) {
	if p.Label != nil {
		eachOpt(&p.Label.Color, fn)
	}
	for _, r := range p.Runs {
		r.Format.EachColor(fn)
		if r.Shape != nil {
			r.Shape.EachColor(fn)
		}
	}
}

func (sh *Shape) EachColor(fn func(c *Color)) {
	sh.Filling.EachColor(fn)
	if sh.HasLine {
		fn(&sh.Line)
	}
	if sh.Shadow.Kind != NoShadow {
		fn(&sh.Shadow.Color)
	}
	if sh.Glow.Radius > 0 {
		fn(&sh.Glow.Color)
	}
	eachOpt(&sh.ThreeD.DepthColor, fn)
	eachOpt(&sh.ThreeD.ContourColor, fn)
	for _, p := range sh.Paragraphs {
		p.EachColor(fn)
	}
	sh.Levels.EachColor(fn)
	if sh.Table != nil {
		sh.Table.EachColor(fn)
	}
	for _, member := range sh.Shapes {
		member.EachColor(fn)
	}
}

func (t *Table) EachColor(fn func(c *Color)) {
	for _, row := range t.Cells {
		for i := range row {
			c := &row[i]
			c.Fill.Value.EachColor(fn)
			for _, b := range []*Opt[Border]{&c.Top, &c.Bottom, &c.Left, &c.Right} {
				b.Value.EachColor(fn)
			}
			for _, p := range c.Paragraphs {
				p.EachColor(fn)
			}
		}
	}
}

func (ts TableStyles) EachColor(fn func(c *Color)) {
	for _, s := range ts {
		for i := range s.Parts {
			s.Parts[i].EachColor(fn)
		}
	}
}

func (f *PartFormat) EachColor(fn func(c *Color)) {
	f.Fill.Value.EachColor(fn)
	f.Run.EachColor(fn)
	for i := range f.Lines {
		f.Lines[i].Value.EachColor(fn)
	}
}
