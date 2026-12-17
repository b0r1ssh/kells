package opc

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestLinkTarget(t *testing.T) {
	t.Parallel()

	// A full path and its URL on the system the test runs on.
	root, url := "/", "file:///"
	if runtime.GOOS == "windows" {
		root, url = `C:\`, "file:///C:/"
	}
	dir := filepath.Join(root, "home", "me")
	for _, c := range []struct{ target, dir, want string }{
		{"https://example.com/a.png", dir, "https://example.com/a.png"},
		{"file:///srv/a.png", dir, "file:///srv/a.png"},
		{"#bookmark", dir, "#bookmark"},
		{"", dir, ""},
		{"a.png", "", "a.png"},
		{"photos/a b.png", "", "photos/a b.png"},
		{"a.png", dir, url + "home/me/a.png"},
		{"photos/a b.png", dir, url + "home/me/photos/a b.png"},
		{"../été.png", dir, url + "home/été.png"},
		{filepath.Join(root, "srv", "a#1.png"), "", url + "srv/a#1.png"},
	} {
		if got := LinkTarget(c.target, c.dir); got != c.want {
			t.Errorf("LinkTarget(%q, %q) = %q, want %q", c.target, c.dir, got, c.want)
		}
	}
	// A path with a drive letter is full on Windows only.
	want := `D:\a.png`
	if runtime.GOOS == "windows" {
		want = "file:///D:/a.png"
	}
	if got := LinkTarget(`D:\a.png`, dir); got != want {
		t.Errorf("LinkTarget of a drive letter = %q, want %q", got, want)
	}
}
