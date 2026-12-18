package kells

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/b0r1ssh/kells/internal/model"
)

// The bounds of the pages kells writes: Word takes pages from 0.1 to 22
// inches; kells asks for at least 1 cm, and text columns at least 1 cm
// wide.
var (
	minPageSide  = Cm(1)
	maxPageSide  = Inch(22)
	minTextWidth = Cm(1)
	maxColumns   = 45 // as Word
)

// Orientation is the orientation of the pages: portrait, taller than wide,
// or landscape.
type Orientation int

// The orientations.
const (
	Portrait Orientation = iota
	Landscape
)

// String returns "portrait" or "landscape".
func (o Orientation) String() string {
	switch o {
	case Portrait:
		return "portrait"
	case Landscape:
		return "landscape"
	}
	return fmt.Sprintf("Orientation(%d)", int(o))
}

// page returns the page setup of the document, with its defaults.
func (d *Document) page() model.PageSetup { return d.model.Page.Resolved() }

// SetPageSize sets the size of the pages, from 1 cm to 22 inches a side:
// A4 portrait is Cm(21) by Cm(29.7), US Letter Inch(8.5) by Inch(11). A
// width greater than the height makes the pages landscape. It fails for a
// size out of bounds, or one the margins leave no room for text in.
func (d *Document) SetPageSize(width, height Length) error {
	if width < minPageSide || width > maxPageSide || height < minPageSide || height > maxPageSide {
		return fmt.Errorf("kells: page of %v by %v, out of %v to %v a side", width, height, minPageSide, maxPageSide)
	}
	m := d.page().Margins.Value
	if err := checkMargins(m, int64(width), int64(height), d.page().Columns, d.page().ColumnGap.Value); err != nil {
		return err
	}
	d.model.Page.Width, d.model.Page.Height = int64(width), int64(height)
	return nil
}

// PageSize returns the size of the pages: A4 portrait, 21 by 29.7 cm, when
// the document does not set it.
func (d *Document) PageSize() (width, height Length) {
	p := d.page()
	return Length(p.Width), Length(p.Height)
}

// SetPageOrientation turns the pages to o, swapping their width and
// height when they are the other way. It fails for an orientation kells
// does not know.
func (d *Document) SetPageOrientation(o Orientation) error {
	if o != Portrait && o != Landscape {
		return fmt.Errorf("kells: unknown %v", o)
	}
	if d.PageOrientation() != o {
		w, h := d.PageSize()
		return d.SetPageSize(h, w)
	}
	return nil
}

// PageOrientation returns Landscape for pages wider than tall, Portrait
// otherwise.
func (d *Document) PageOrientation() Orientation {
	if w, h := d.PageSize(); w > h {
		return Landscape
	}
	return Portrait
}

// SetPageMargins sets the margins of the pages, from their edges to the
// text. It fails for a negative margin, or margins that leave less than 1
// cm of text across or down a page, or across a column.
func (d *Document) SetPageMargins(top, right, bottom, left Length) error {
	m := model.Margins{Top: int64(top), Right: int64(right), Bottom: int64(bottom), Left: int64(left)}
	p := d.page()
	if err := checkMargins(m, p.Width, p.Height, p.Columns, p.ColumnGap.Value); err != nil {
		return err
	}
	d.model.Page.Margins = model.Some(m)
	return nil
}

// PageMargins returns the margins of the pages: 2.5 cm each when the
// document does not set them.
func (d *Document) PageMargins() (top, right, bottom, left Length) {
	m := d.page().Margins.Value
	return Length(m.Top), Length(m.Right), Length(m.Bottom), Length(m.Left)
}

// checkMargins checks that margins m leave room for text on a page of
// width by height, in columns of gap.
func checkMargins(m model.Margins, width, height int64, columns int, gap int64) error {
	if m.Top < 0 || m.Right < 0 || m.Bottom < 0 || m.Left < 0 {
		return fmt.Errorf("kells: negative page margin")
	}
	across := width - m.Left - m.Right
	if across < int64(minTextWidth) || height-m.Top-m.Bottom < int64(minTextWidth) {
		return fmt.Errorf("kells: page margins of %v, %v, %v and %v leave less than %v of text on a page of %v by %v",
			Length(m.Top), Length(m.Right), Length(m.Bottom), Length(m.Left), minTextWidth, Length(width), Length(height))
	}
	if columns > 1 && (across-int64(columns-1)*gap)/int64(columns) < int64(minTextWidth) {
		return fmt.Errorf("kells: %d columns %v apart leave less than %v of text a column", columns, Length(gap), minTextWidth)
	}
	return nil
}

// SetHeaderDistance sets the distance from the top edge of the pages to
// their header. It fails for a negative distance, or one past the top
// margin.
func (d *Document) SetHeaderDistance(distance Length) error {
	if distance < 0 || int64(distance) > d.page().Margins.Value.Top {
		return fmt.Errorf("kells: header %v from the edge, out of 0 to the top margin", distance)
	}
	d.model.Page.HeaderDistance = model.Some(int64(distance))
	return nil
}

// HeaderDistance returns the distance from the top edge of the pages to
// their header: 1.25 cm when the document does not set it.
func (d *Document) HeaderDistance() Length { return Length(d.page().HeaderDistance.Value) }

// SetFooterDistance sets the distance from the bottom edge of the pages to
// their footer. It fails for a negative distance, or one past the bottom
// margin.
func (d *Document) SetFooterDistance(distance Length) error {
	if distance < 0 || int64(distance) > d.page().Margins.Value.Bottom {
		return fmt.Errorf("kells: footer %v from the edge, out of 0 to the bottom margin", distance)
	}
	d.model.Page.FooterDistance = model.Some(int64(distance))
	return nil
}

// FooterDistance returns the distance from the bottom edge of the pages to
// their footer: 1.25 cm when the document does not set it.
func (d *Document) FooterDistance() Length { return Length(d.page().FooterDistance.Value) }

// SetColumns lays the text of the pages out in count columns of the same
// width, gap apart; 1 for one column. The text fills a column, then the
// next. It fails for a count out of 1 to 45, a negative gap, or columns
// less than 1 cm wide.
func (d *Document) SetColumns(count int, gap Length) error {
	if count < 1 || count > maxColumns || gap < 0 {
		return fmt.Errorf("kells: %d columns %v apart, out of 1 to %d columns", count, gap, maxColumns)
	}
	p := d.page()
	if err := checkMargins(p.Margins.Value, p.Width, p.Height, count, int64(gap)); err != nil {
		return err
	}
	d.model.Page.Columns, d.model.Page.ColumnGap = count, model.Some(int64(gap))
	return nil
}

// Columns returns the number of columns of text of the pages and the gap
// between them: one column, and a gap of 1.25 cm, when the document does
// not set them.
func (d *Document) Columns() (count int, gap Length) {
	p := d.page()
	return p.Columns, Length(p.ColumnGap.Value)
}

// SetWatermark writes text across every page, diagonally, in light gray
// behind the text, as Word and LibreOffice make watermarks; it goes in the
// headers. It fails for an empty text, or one of several lines or with
// control characters.
func (d *Document) SetWatermark(text string) error {
	if strings.TrimSpace(text) == "" || strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return fmt.Errorf("kells: watermark %q empty or with control characters", text)
	}
	d.model.Watermark = text
	return nil
}

// Watermark returns the watermark of the document, and false for none.
func (d *Document) Watermark() (string, bool) { return d.model.Watermark, d.model.Watermark != "" }

// RemoveWatermark removes the watermark of the document.
func (d *Document) RemoveWatermark() { d.model.Watermark = "" }
