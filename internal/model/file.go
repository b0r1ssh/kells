package model

// File is what a model of every kind holds besides its content: the
// properties of its file, the password asked before it is changed, and
// what its file keeps.
type File struct {
	Meta Meta
	// ModifyPassword holds the hashes of the password office suites ask
	// before they let the file be changed, at most one per family of
	// formats: none for a file anyone may change.
	ModifyPassword []PasswordHash
	// Original is what its file keeps, nil for none: see [Original].
	Original *Original
}

// Shared returns f, for code that handles the models of every kind alike.
func (f *File) Shared() *File { return f }
