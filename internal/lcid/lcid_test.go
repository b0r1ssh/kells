package lcid

import "testing"

func TestTag(t *testing.T) {
	t.Parallel()

	for id, want := range map[uint16]string{
		0x0409: "en-US", 0x040C: "fr-FR", 0x0809: "en-GB", 0x0C0A: "es-ES", 0x042C: "az-Latn-AZ",
		0x281A: "sr-Cyrl-RS",
		0x3C0C: "fr", // a region kells does not know: the language alone
		0x0C1A: "sr-Cyrl-CS",
		0x101A: "hr-BA",
		0x201A: "hr", // the language of sublanguage 1 of 0x1A, Croatian
		0x0000: "", 0x007F: "", 0xFFFF: "",
	} {
		if got := Tag(id); got != want {
			t.Errorf("Tag(%#04x) = %q, want %q", id, got, want)
		}
	}
}

func TestID(t *testing.T) {
	t.Parallel()

	for tag, want := range map[string]uint16{
		"en-US": 0x0409, "EN-us": 0x0409, "fr-FR": 0x040C, "fr-CA": 0x0C0C, "az-latn-az": 0x042C,
		"es-ES": 0x040A, // 0x040A and 0x0C0A share it: the lowest
		"fr":    0x040C, // a language alone: its main region
		"fr-XX": 0x040C, // a region kells does not know: the same
		"sr":    0x081A, // no main region: the lowest
		"nb":    0x0414,
		"":      0, "xx": 0, "xx-YY": 0, "en_US": 0,
	} {
		for range 20 { // the same every time, though maps have no order
			if got := ID(tag); got != want {
				t.Fatalf("ID(%q) = %#04x, want %#04x", tag, got, want)
			}
		}
	}
}

// TestRoundTrip checks that the LCID of the tag of each LCID kells knows
// has that tag.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	for id, tag := range lcids {
		if Tag(id) != tag {
			t.Errorf("Tag(%#04x) = %q, want %q", id, Tag(id), tag)
		}
		if back := ID(tag); lcids[back] != tag {
			t.Errorf("ID(%q) = %#04x, whose tag is %q", tag, back, lcids[back])
		}
	}
}
