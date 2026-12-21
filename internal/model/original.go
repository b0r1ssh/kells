package model

// Original is what a file read keeps of itself that the model does not
// hold and nothing it holds points to, such as the theme of a docx file or
// the settings of an odt file. The package of its format alone knows what
// it holds: it copies it when it writes the file again, and the packages
// of other formats leave it.
type Original interface {
	// OriginalFormat names the format of the file, as the package that
	// read it names it: "docx", "odt".
	OriginalFormat() string
}
