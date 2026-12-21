// Package errs defines the errors that every format returns, for package
// kells to export: the internal packages cannot import it. Their text has
// no "kells:" prefix: the function of package kells that returns one adds
// it.
package errs

import "errors"

var (
	// ErrUnsupported is returned for a format kells does not read or
	// write, or not yet.
	ErrUnsupported = errors.New("unsupported format")
	// ErrCorrupt is returned for a file that is damaged or breaks the rules
	// of its format.
	ErrCorrupt = errors.New("corrupt file")
	// ErrTooLarge is returned for a file that exceeds the limits kells
	// reads files with, such as a ZIP bomb.
	ErrTooLarge = errors.New("file exceeds the limits")
	// ErrPassword is returned for a file protected by a password, opened
	// without it or with a wrong one.
	ErrPassword = errors.New("wrong or missing password")
)
