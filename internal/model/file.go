package model

// File is what a model of every kind holds besides its content: the
// properties of its file, its theme, the styles of its tables, the password
// asked before it is changed, and what its file keeps.
type File struct {
	Meta        Meta
	Theme       *Theme // nil for DefaultTheme: see SetTheme
	TableStyles TableStyles
	// ModifyPassword holds the hashes of the password office suites ask
	// before they let the file be changed, at most one per family of
	// formats: none for a file anyone may change.
	ModifyPassword []PasswordHash
	// Original is what its file keeps, nil for none: see [Original].
	Original *Original
}

// Shared returns f, for code that handles the models of every kind alike.
func (f *File) Shared() *File { return f }

// SetTheme makes t the theme of f.
func (f *File) SetTheme(t Theme) {
	f.Theme = nil
	if t != DefaultTheme {
		f.Theme = &t
	}
}

// ThemeOf returns the theme of page, a page of f: its own, or that of f, as for
// nil.
func (f *File) ThemeOf(page Page) *Theme {
	if page != nil {
		if own := page.OwnTheme(); own != nil {
			return own
		}
	}
	return f.Theme
}

// HasStyle reports whether f has a style called name, whatever the case.
func (f *File) HasStyle(name string) bool { return f.TableStyles.Index().Style(name) != nil }
