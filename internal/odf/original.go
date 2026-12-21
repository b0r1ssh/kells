package odf

import "github.com/b0r1ssh/kells/internal/model"

// Original is what a file of an OpenDocument format read keeps of itself,
// as a model.Original: the files and folders of its package that the
// model does not hold.
type Original struct {
	Format string // the format of the file, as the package that read it names it: "odt"
	Parts  []KeptPart
}

// OriginalFormat names the format of the file o was kept from.
func (o *Original) OriginalFormat() string {
	if o == nil {
		return ""
	}
	return o.Format
}

// OriginalOf returns what o holds when a file of format kept it, nil when
// it is nil or of another format.
func OriginalOf(o model.Original, format string) *Original {
	if k, ok := o.(*Original); ok && k != nil && k.Format == format {
		return k
	}
	return nil
}

// KeptPart is a file of the package of a file kept, or a folder, whose
// name ends with a slash.
type KeptPart struct {
	Name string // its name in the package, without a leading slash
	Type string // its media type
	Data []byte
}
