package xmlx

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

// FuzzReader fuzzes documents walked with Children and Text: reading may
// not panic, hang or leave the depth out of step.
func FuzzReader(f *testing.F) {
	f.Add(doc)
	f.Add(`<a><b><c>x</c></b><d>y</d></a>`)
	f.Fuzz(func(t *testing.T, s string) {
		r := NewReader(strings.NewReader(s))
		if _, err := r.Root(); err != nil {
			return
		}
		var walk func(xml.StartElement) error
		walk = func(se xml.StartElement) error {
			if len(se.Attr) > 0 {
				_, err := r.Text()
				return err
			}
			return r.Children(walk)
		}
		if err := r.Children(walk); err != nil {
			return
		}
		if r.Depth() != 0 {
			t.Fatalf("depth %d after the root", r.Depth())
		}
		for {
			if _, err := r.Next(); err != nil {
				if !errors.Is(err, io.EOF) && r.Depth() < 0 {
					t.Fatalf("depth %d", r.Depth())
				}
				return
			}
		}
	})
}
