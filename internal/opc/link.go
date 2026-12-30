package opc

import (
	"path/filepath"
	"strings"
)

// LinkTarget returns the target of a relationship to target, a file kept
// out of the package, such as a linked picture: a URL, or a path. Word and
// PowerPoint find no such file by a relative path, so a path becomes a file
// URL, as they and Excel write it: an absolute path as it is, a relative one
// from dir, the folder of the file written. A relative path stays as it is
// when dir is empty.
//
// The URL keeps the path as it is, spaces and accents included: Word finds
// no file at a URL with them escaped, %20 for a space.
func LinkTarget(target, dir string) string {
	switch {
	case filepath.IsAbs(target):
		return fileURL(target)
	case target == "" || strings.HasPrefix(target, "#"):
		return target
	}
	if i := strings.IndexAny(target, `:/\#?`); i > 0 && target[i] == ':' {
		return target // a URL, or a path with a drive letter written elsewhere
	}
	if dir == "" {
		return target
	}
	return fileURL(filepath.Join(dir, filepath.FromSlash(target)))
}

// fileURL returns the URL of the file at the absolute path p, unescaped:
// file:///home/me/a b.png, file:///C:/Users/me/a.png.
func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/Users
	}
	return "file://" + p
}
