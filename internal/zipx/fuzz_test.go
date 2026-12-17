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
	check(f, w.Stored("mimetype", []byte(mime)))
	for name, content := range map[string][]byte{
		"content.xml":  []byte(`<?xml version="1.0"?><a xmlns:x="urn:x"><x:b c="d">text</x:b></a>`),
		"dir/data.bin": bytes.Repeat([]byte{1, 2, 3}, 100),
	} {
		fw, err := w.Create(name)
		check(f, err)
		_, err = fw.Write(content)
		check(f, err)
	}
	check(f, w.Close())
	f.Add(b.Bytes())
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := NewReader(bytes.NewReader(data), int64(len(data)), Limits{MaxTotalSize: 64 << 20})
		if err != nil {
			return
		}
		// Errors are expected: only panics and hangs fail.
		out := NewWriter(io.Discard)
		for _, f := range r.Files() {
			_, _ = r.ReadFile(f.Name)
			_ = out.Copy(f.Name, f)
		}
		_ = out.Close()
	})
}
