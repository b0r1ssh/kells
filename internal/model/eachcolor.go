package model

// EachColor implements Colored.
func (d *Document) EachColor(fn func(c *Color)) {
	d.DefaultRun.eachColor(fn)
	for _, s := range d.Styles {
		s.Run.eachColor(fn)
	}
	for _, l := range d.Lists {
		for i := range l.Levels {
			eachOpt(&l.Levels[i].Color, fn)
		}
	}
	d.TableStyles.eachColor(fn)
	d.Background.eachColor(fn)
	for _, blocks := range d.Texts() {
		for _, b := range blocks {
			switch b := b.(type) {
			case *Paragraph:
				b.eachColor(fn)
			case *Table:
				b.eachColor(fn)
			}
		}
	}
}

// EachColor implements Colored.
func (p *Presentation) EachColor(fn func(c *Color)) {
	p.TableStyles.eachColor(fn)
	for _, s := range p.Slides {
		if s.Theme == nil {
			s.eachColor(fn)
		}
		for _, n := range s.Notes {
			n.eachColor(fn)
		}
	}
}

// eachColor calls fn on the colors of s but those of its notes.
func (s *Slide) eachColor(fn func(c *Color)) {
	s.Background.eachColor(fn)
	for _, sh := range s.Shapes {
		sh.eachColor(fn)
	}
}

// EachColor implements Colored.
func (wb *Workbook) EachColor(fn func(c *Color)) {
	wb.TableStyles.eachColor(fn)
	wb.Font.eachColor(fn)
	for i := range wb.Formats {
		f := &wb.Formats[i]
		eachOpt(&f.Color, fn)
		eachOpt(&f.Fill, fn)
		for _, b := range []*Border{&f.Top, &f.Bottom, &f.Left, &f.Right} {
			b.eachColor(fn)
		}
	}
	wb.formatIDs = nil // of the formats before
	for _, s := range wb.Sheets {
		eachOpt(&s.TabColor, fn)
		for _, sh := range s.Drawings {
			sh.eachColor(fn)
		}
	}
}

func eachOpt(o *Opt[Color], fn func(c *Color)) {
	if o.Set {
		fn(&o.Value)
	}
}

func (f *RunFormat) eachColor(fn func(c *Color)) {
	eachOpt(&f.Color, fn)
	eachOpt(&f.Highlight, fn)
}

func (b *Border) eachColor(fn func(c *Color)) {
	if b.Style != NoBorder {
		fn(&b.Color)
	}
}

func (f *CellFill) eachColor(fn func(c *Color)) {
	if f.Filled {
		fn(&f.Color)
	}
}

func (f *Filling) eachColor(fn func(c *Color)) {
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

func (p *Paragraph) eachColor(fn func(c *Color)) {
	for _, r := range p.Runs {
		r.Format.eachColor(fn)
		if r.Shape != nil {
			r.Shape.eachColor(fn)
		}
	}
}

func (sh *Shape) eachColor(fn func(c *Color)) {
	sh.Filling.eachColor(fn)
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
		p.eachColor(fn)
	}
	if sh.Table != nil {
		sh.Table.eachColor(fn)
	}
	for _, member := range sh.Shapes {
		member.eachColor(fn)
	}
}

func (t *Table) eachColor(fn func(c *Color)) {
	for _, row := range t.Cells {
		for i := range row {
			c := &row[i]
			c.Fill.Value.eachColor(fn)
			for _, b := range []*Opt[Border]{&c.Top, &c.Bottom, &c.Left, &c.Right} {
				b.Value.eachColor(fn)
			}
			for _, p := range c.Paragraphs {
				p.eachColor(fn)
			}
		}
	}
}

func (ts TableStyles) eachColor(fn func(c *Color)) {
	for _, s := range ts {
		for i := range s.Parts {
			s.Parts[i].eachColor(fn)
		}
	}
}

func (f *PartFormat) eachColor(fn func(c *Color)) {
	f.Fill.Value.eachColor(fn)
	f.Run.eachColor(fn)
	for i := range f.Lines {
		f.Lines[i].Value.eachColor(fn)
	}
}
