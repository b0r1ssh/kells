package zipx

import (
	"bytes"
	"io"
	"testing"
)

// FuzzReader fuzzes archives: opening one, reading its entries and copying
// them to another archive may not panic or hang.
func FuzzReader(f *testing.F) {
	var b bytes.Buffer
	w := NewWriter(&b)
	w.Stored("mimetype", []byte(mime))
	fw, _ := w.Create("content.xml")
	fw.Write([]byte(`<?xml version="1.0"?><a xmlns:x="urn:x"><x:b c="d">text</x:b></a>`))
	fw, _ = w.Create("dir/data.bin")
	fw.Write(bytes.Repeat([]byte{1, 2, 3}, 100))
	w.Close()
	f.Add(b.Bytes())
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := NewReader(bytes.NewReader(data), int64(len(data)), Limits{MaxTotalSize: 64 << 20})
		if err != nil {
			return
		}
		out := NewWriter(io.Discard)
		for _, f := range r.Files() {
			r.ReadFile(f.Name)
			out.Copy(f.Name, f)
		}
		out.Close()
	})
}
