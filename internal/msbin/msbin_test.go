package msbin

import (
	"bytes"
	"testing"

	"github.com/b0r1ssh/cfb"
)

func TestKindOf(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		streams []string
		want    Kind
	}{
		{[]string{"WordDocument", "1Table"}, Doc},
		{[]string{"PowerPoint Document", "Current User"}, Ppt},
		{[]string{"Workbook"}, Xls},
		{[]string{"Book"}, Xls}, // Excel 5 and 95
		{[]string{"WORKBOOK"}, Xls},
		{[]string{summaryStream}, NoKind},
		{[]string{"EncryptionInfo", "EncryptedPackage"}, NoKind}, // an OOXML file protected by a password
		{nil, NoKind},
	} {
		var args []any
		for _, s := range tt.streams {
			args = append(args, s, []byte{0})
		}
		if got := KindOf(compound(t, args...)); got != tt.want {
			t.Errorf("streams %q: kind %d, want %d", tt.streams, got, tt.want)
		}
	}

	// A storage of the name of a stream of content.
	root := cfb.NewRoot()
	if _, err := root.AddStorage("WordDocument"); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err := root.WriteTo(&b); err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if got := KindOf(c); got != NoKind {
		t.Errorf("a storage WordDocument: kind %d", got)
	}
}
