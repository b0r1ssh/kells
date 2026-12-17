package kells

import (
	"bytes"
	"testing"
)

// FuzzMetadata fuzzes the files Metadata reads: it may not panic or hang,
// whatever the file.
func FuzzMetadata(f *testing.F) {
	for _, format := range []Format{Odt, Docx, Odp, Pptx, Ods, Xlsx} {
		created, err := newFile(format.kind(), format)
		if err != nil {
			f.Fatal(err)
		}
		file := created.(propertied)
		file.SetProperties(fullProperties)
		for _, c := range fullCustom {
			file.SetCustomProperty(c.Name, c.Value)
		}
		var b bytes.Buffer
		if err := file.Write(&b); err == nil {
			f.Add(b.Bytes())
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		readMetadata(bytes.NewReader(data), int64(len(data)))
	})
}
