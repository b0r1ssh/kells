package odf

import (
	"math"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// TestTurned reads back the draw:transform WritePosition writes, and the
// one LibreOffice writes for a picture turned 45° counterclockwise.
func TestTurned(t *testing.T) {
	t.Parallel()

	f := model.Rect{X: 360000, Y: 720000, Width: 1440000, Height: 720000}
	for _, deg := range []int32{0, 30, 90, 180, 315} {
		var b strings.Builder
		x := xmlx.NewWriter(&b)
		x.Start("e")
		WritePosition(x, f, deg*60000)
		x.End()
		check := func(err error) {
			if err != nil {
				t.Fatal(err)
			}
		}
		check(x.Flush())
		s := b.String()
		if deg == 0 {
			if !strings.Contains(s, `svg:x="1cm" svg:y="2cm"`) || strings.Contains(s, "transform") {
				t.Errorf("unturned: %s", s)
			}
			continue
		}
		v := s[strings.Index(s, `draw:transform="`)+len(`draw:transform="`):]
		v = v[:strings.IndexByte(v, '"')]
		sh := &model.Shape{Frame: model.Rect{Width: f.Width, Height: f.Height}}
		if !Turned(sh, v) || sh.Rotation != deg*60000 || abs(sh.Frame.X-f.X) > 360 || abs(sh.Frame.Y-f.Y) > 360 {
			t.Errorf("%d°: %q read as %+v, %d", deg, v, sh.Frame, sh.Rotation)
		}
	}
	sh := &model.Shape{Frame: model.Rect{Width: 1440360, Height: 720360}}
	if !Turned(sh, "rotate (-0.785398163397449) translate (12.2925416666667cm 0.878416666666667cm)") ||
		sh.Rotation != 45*60000 || abs(sh.Frame.X-11*360000) > 360 || abs(sh.Frame.Y-2*360000) > 360 {
		t.Errorf("as LibreOffice writes it: %+v, %d", sh.Frame, sh.Rotation)
	}
	for _, bad := range []string{"", "rotate (1)", "skewX (1) translate (1cm 1cm)", "rotate (x) translate (1cm 1cm)", "translate (1cm 1cm) rotate (1)", "rotate (1 translate"} {
		if Turned(&model.Shape{}, bad) {
			t.Errorf("%q read", bad)
		}
	}
}

func abs(v int64) int64 { return int64(math.Abs(float64(v))) }

func TestLinePoints(t *testing.T) {
	t.Parallel()

	l := &model.Shape{Kind: model.LineShape, Frame: model.Rect{X: 0, Y: 0, Width: 200, Height: 0}, Rotation: 90 * 60000}
	if x1, y1, x2, y2 := LinePoints(l); x1 != 100 || y1 != -100 || x2 != 100 || y2 != 100 {
		t.Errorf("turned line from %d,%d to %d,%d", x1, y1, x2, y2)
	}
	l.Rotation, l.FlipH = 0, true
	if x1, _, x2, _ := LinePoints(l); x1 != 200 || x2 != 0 {
		t.Errorf("flipped line from %d to %d", x1, x2)
	}
}

// TestTurnedCorner checks where the top left corner of a frame goes, turned
// about its center.
func TestTurnedCorner(t *testing.T) {
	t.Parallel()

	f := model.Rect{X: 1000, Y: 2000, Width: 400, Height: 200}
	for deg, want := range map[int32][2]int64{0: {1000, 2000}, 90: {1300, 1900}, 180: {1400, 2200}, 270: {1100, 2300}} {
		if x, y := TurnedCorner(f, deg*60000); x != want[0] || y != want[1] {
			t.Errorf("turned by %d degrees, at %d, %d, want %d, %d", deg, x, y, want[0], want[1])
		}
	}
}
