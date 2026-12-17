// Package model holds the content of a file as plain structs, the same for
// every format: the package of each format writes and reads them, and the
// methods of package kells build and change them.
package model

import "time"

// Document is a text document.
type Document struct {
	Meta Meta
}

// Presentation is a slide show.
type Presentation struct {
	Meta Meta
}

// Workbook is a spreadsheet.
type Workbook struct {
	Meta Meta
}

// Meta holds the properties of a file, the ones office suites show in
// their File > Properties dialog.
type Meta struct {
	Title       string
	Subject     string
	Author      string // who created the file
	Keywords    []string
	Description string // the comments
	Category    string
	Company     string
	Manager     string
	Language    string // a BCP 47 tag, such as "fr-FR"

	Created        time.Time
	Modified       time.Time
	LastModifiedBy string
	Revision       int           // how many times the file was saved
	EditingTime    time.Duration // total time spent editing the file
	Application    string        // the program that wrote the file

	Custom []Property

	// Stats are the counts a file states about its content, as read from
	// it. Writers ignore them: they count the content they write.
	Stats Stats
}

// Property is a custom property of a file. Its Value is a string, an
// int64, a float64, a bool or a time.Time.
type Property struct {
	Name  string
	Value any
}

// Stats are the counts a file states about its content. A count the file
// does not state is 0.
type Stats struct {
	Pages                int
	Paragraphs           int
	Lines                int
	Words                int
	Characters           int // without spaces
	CharactersWithSpaces int
	Tables               int
	Images               int
	Objects              int
	Slides               int
	HiddenSlides         int
	Notes                int
	Sheets               int
	Cells                int
}
