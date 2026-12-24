package xls

import (
	"slices"

	"github.com/b0r1ssh/kells/internal/msbin"
)

// parseLink returns the target of the hyperlink of an HLINK record
// ([MS-XLS] 2.4.140): a URL or a path, and where in it after a #, or a
// place in the workbook after a # alone, as xlsx reads them; false for
// none.
func (rd *reader) parseLink(r *record) (string, bool) {
	if len(r.data) < 32 {
		return "", false
	}
	data := slices.Clip(r.data) // appending copies it
	for _, m := range r.more {
		data = append(data, m...)
	}
	return msbin.Hyperlink(data[24:], rd.decode) // past the range and the class of the object
}
