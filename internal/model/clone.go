package model

import (
	"maps"
	"slices"
)

// Clone returns a copy of s that shares nothing with it but its pictures
// and what its file keeps, which nothing changes: its shapes, their text
// and tables, its notes.
func (s *Slide) Clone() *Slide {
	c := *s
	c.Shapes = make([]*Shape, len(s.Shapes))
	for i, sh := range s.Shapes {
		c.Shapes[i] = sh.Clone()
	}
	c.Notes = cloneParagraphs(s.Notes)
	return &c
}

// Clone returns a copy of sh that shares nothing with it but its picture:
// its adjust values, its path, its paragraphs, its table and the shapes of
// a group.
func (sh *Shape) Clone() *Shape {
	c := *sh
	c.Geometry.Adjust = maps.Clone(sh.Geometry.Adjust)
	c.Geometry.Path = sh.Geometry.Path.Clone()
	c.Paragraphs = cloneParagraphs(sh.Paragraphs)
	if sh.Table != nil {
		c.Table = sh.Table.Clone()
	}
	if sh.Shapes != nil {
		c.Shapes = make([]*Shape, len(sh.Shapes))
		for i, s := range sh.Shapes {
			c.Shapes[i] = s.Clone()
		}
	}
	return &c
}

// Clone returns a copy of p that shares nothing with it but its list: its
// runs and their drawings.
func (p *Paragraph) Clone() *Paragraph {
	c := *p
	c.Runs = slices.Clone(p.Runs)
	for i, r := range c.Runs {
		if r.Shape != nil {
			c.Runs[i].Shape = r.Shape.Clone()
		}
	}
	return &c
}

// Clone returns a copy of t that shares nothing with it: its cells, their
// paragraphs, its widths and its merges.
func (t *Table) Clone() *Table {
	c := *t
	c.Cells = make([][]TableCell, len(t.Cells))
	for r, row := range t.Cells {
		c.Cells[r] = slices.Clone(row)
		for i := range c.Cells[r] {
			c.Cells[r][i].Paragraphs = cloneParagraphs(row[i].Paragraphs)
		}
	}
	c.ColumnWidths = slices.Clone(t.ColumnWidths)
	c.Merges = slices.Clone(t.Merges)
	return &c
}

func cloneParagraphs(ps []*Paragraph) []*Paragraph {
	if ps == nil {
		return nil
	}
	c := make([]*Paragraph, len(ps))
	for i, p := range ps {
		c[i] = p.Clone()
	}
	return c
}
