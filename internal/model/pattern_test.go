package model

import (
	"reflect"
	"testing"
)

func TestPatternTiles(t *testing.T) {
	t.Parallel()

	// Every pattern comes back from its tile, its colors told apart by the
	// foreground written with it, which keeps its link, or else the darker one.
	for p := range Patterns {
		f := PatternFill{Pattern: Pattern(p), Foreground: DefaultTheme.At(Accent4), Background: 0x002060}
		got, ok := PatternTile(f.Tile(), Some(f.Foreground))
		if !ok || *got != f {
			t.Errorf("%v: %+v %v", f.Pattern, got, ok)
		}
	}
	f := PatternFill{Pattern: Percent25Pattern, Foreground: 0x000000, Background: 0xFFFFFF}
	if got, ok := PatternTile(f.Tile(), Opt[Color]{}); !ok || *got != f {
		t.Errorf("of no foreground: %+v", got)
	}
	// A tile of one color, of three, or of another size is no pattern.
	for _, pic := range []*Picture{
		PatternFill{Pattern: Percent5Pattern, Foreground: 1, Background: 1}.Tile(),
		{Type: PNG, Data: f.Tile().Data, PixelWidth: 16, PixelHeight: 16},
		{Type: JPEG, Data: []byte("jpeg"), PixelWidth: 8, PixelHeight: 8},
	} {
		if got, ok := PatternTile(pic, Opt[Color]{}); ok {
			t.Errorf("a pattern %+v", got)
		}
	}
	if !reflect.DeepEqual(f.Tile().Data, f.Tile().Data) {
		t.Error("tiles differ")
	}
}
