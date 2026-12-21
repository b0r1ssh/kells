package model

import (
	"time"
)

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
}

// Property is a custom property of a file. Its Value is a string, an
// int64, a float64, a bool or a time.Time.
type Property struct {
	Name  string
	Value any
}
