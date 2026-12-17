package kells

import "testing"

func TestFormatOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		path string
		want Format
	}{
		{"report.docx", Docx},
		{"REPORT.DOCX", Docx},
		{"dir.odt/slides.odp", Odp},
		{"/tmp/a.b.xlsx", Xlsx},
		{"old.doc", Doc},
		{"old.ppt", Ppt},
		{"old.xls", Xls},
		{"sheet.ods", Ods},
		{"text.odt", Odt},
		{"deck.pptx", Pptx},
		{"notes.txt", 0},
		{"docx", 0},
		{"", 0},
		{"archive.docx.zip", 0},
	}
	for _, tt := range tests {
		if got := FormatOf(tt.path); got != tt.want {
			t.Errorf("FormatOf(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestFormatProperties(t *testing.T) {
	t.Parallel()

	tests := []struct {
		f        Format
		ext      string
		kind     kind
		writable bool
	}{
		{Odt, ".odt", document, true},
		{Docx, ".docx", document, true},
		{Doc, ".doc", document, false},
		{Odp, ".odp", presentation, true},
		{Pptx, ".pptx", presentation, true},
		{Ppt, ".ppt", presentation, false},
		{Ods, ".ods", workbook, true},
		{Xlsx, ".xlsx", workbook, true},
		{Xls, ".xls", workbook, false},
	}
	for _, tt := range tests {
		if got := tt.f.Extension(); got != tt.ext {
			t.Errorf("%v.Extension() = %q, want %q", tt.f, got, tt.ext)
		}
		if got := FormatOf("x" + tt.ext); got != tt.f {
			t.Errorf("FormatOf(%q) = %v, want %v", "x"+tt.ext, got, tt.f)
		}
		if tt.f.IsDocument() != (tt.kind == document) ||
			tt.f.IsPresentation() != (tt.kind == presentation) ||
			tt.f.IsWorkbook() != (tt.kind == workbook) {
			t.Errorf("%v is not a %v format only", tt.f, tt.kind)
		}
		if got := tt.f.IsWritable(); got != tt.writable {
			t.Errorf("%v.IsWritable() = %v, want %v", tt.f, got, tt.writable)
		}
		if tt.f.MediaType() == "" {
			t.Errorf("%v has no media type", tt.f)
		}
	}
}

func TestInvalidFormat(t *testing.T) {
	t.Parallel()

	for _, f := range []Format{0, -1, Xls + 1} {
		if f.Extension() != "" || f.MediaType() != "" || f.IsWritable() ||
			f.IsDocument() || f.IsPresentation() || f.IsWorkbook() {
			t.Errorf("%v has properties", f)
		}
		if f.String() == "" {
			t.Errorf("Format(%d).String() is empty", int(f))
		}
	}
}
