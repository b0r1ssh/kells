package kells

// Convert writes the office file at src to dst, in the format the
// extension of dst names: a text document as odt or docx, a presentation
// as odp or pptx, a spreadsheet as ods or xlsx. The kind and the format of
// src are found from its content, not from its name, as Open finds them:
// src may be any file kells reads, the legacy binary formats doc, ppt and
// xls included. A file of one kind is not converted to another: a
// presentation saved as .docx fails, as does an extension kells does not
// write, before src is read.
//
// A file protected by a password opens with WithPassword, and dst is
// protected by the same password, unless WithoutPassword writes it plain;
// WithEncryption chooses its encryption. A ppt or xls file Office protects
// from changes alone opens without one, and dst has none. dst may be src.
func Convert(src, dst string, opts ...Option) error {
	if f := FormatOf(dst); !f.IsWritable() {
		_, err := saveFormat(dst, f.kind())
		return err
	}
	f, err := Open(src, opts...)
	if err != nil {
		return err
	}
	return f.Save(dst, opts...)
}
