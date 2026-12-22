package model

import "testing"

func TestPasswordHashKind(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		algorithm   string
		office, odf bool
	}{
		{HashSHA512, true, false},
		{HashSHA384, true, false},
		{HashSHA256, true, false},
		{HashSHA1, true, false},
		{HashPBKDF2, false, true},
		{"MD5", false, false}, // an algorithm of Office that kells does not hash
		{"", false, false},
	} {
		h := PasswordHash{Algorithm: tt.algorithm}
		if h.Office() != tt.office || h.ODF() != tt.odf {
			t.Errorf("%q: Office %v, ODF %v, want %v, %v", tt.algorithm, h.Office(), h.ODF(), tt.office, tt.odf)
		}
	}
}

func TestOfficeAndODFHash(t *testing.T) {
	t.Parallel()

	// The first of each kind is returned in place, not a copy of it.
	hs := []PasswordHash{
		{Algorithm: "MD5"},
		{Algorithm: HashPBKDF2, Count: 1},
		{Algorithm: HashSHA1, Count: 2},
		{Algorithm: HashSHA512, Count: 3},
		{Algorithm: HashPBKDF2, Count: 4},
	}
	if h := OfficeHash(hs); h != &hs[2] {
		t.Errorf("OfficeHash returned %+v, want the third hash", h)
	}
	if h := ODFHash(hs); h != &hs[1] {
		t.Errorf("ODFHash returned %+v, want the second hash", h)
	}

	// Neither returns a hash of the other kind.
	office := []PasswordHash{{Algorithm: HashSHA512}}
	if h := ODFHash(office); h != nil {
		t.Errorf("ODFHash of a hash of Office returned %+v", h)
	}
	odf := []PasswordHash{{Algorithm: HashPBKDF2}}
	if h := OfficeHash(odf); h != nil {
		t.Errorf("OfficeHash of a hash of PBKDF2 returned %+v", h)
	}

	for _, hs := range [][]PasswordHash{nil, {}, {{Algorithm: "MD5"}}} {
		if h := OfficeHash(hs); h != nil {
			t.Errorf("OfficeHash(%v) returned %+v", hs, h)
		}
		if h := ODFHash(hs); h != nil {
			t.Errorf("ODFHash(%v) returned %+v", hs, h)
		}
	}
}
