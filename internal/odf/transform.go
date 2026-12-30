package odf

import (
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// radians returns the rotation r of the model, clockwise, in radians.
func radians(r int32) float64 { return float64(r) / 60000 * math.Pi / 180 }

// turn returns the point dx, dy from the center of a frame turned
// clockwise by the angle of sin and cos, y going down.
func turn(dx, dy, sin, cos float64) (float64, float64) {
	return dx*cos - dy*sin, dx*sin + dy*cos
}

// WritePosition writes where the frame f of a shape turned by rotation
// is: svg:x and svg:y, or, turned, draw:transform, which turns the shape
// about its top left corner, counterclockwise, then moves it there.
func WritePosition(x *xmlx.Writer, f model.Rect, rotation int32) {
	if rotation == 0 {
		x.Attr("svg:x", Length(f.X))
		x.Attr("svg:y", Length(f.Y))
		return
	}
	left, top := TurnedCorner(f, rotation)
	x.Attr("draw:transform", "rotate ("+strconv.FormatFloat(-radians(rotation), 'f', -1, 64)+") translate ("+Length(left)+" "+Length(top)+")")
}

// TurnedCorner returns where the top left corner of the frame f goes, f
// turned by rotation about its center.
func TurnedCorner(f model.Rect, rotation int32) (x, y int64) {
	sin, cos := math.Sincos(radians(rotation))
	w, h := float64(f.Width), float64(f.Height)
	dx, dy := turn(-w/2, -h/2, sin, cos)
	return int64(math.Round(float64(f.X) + w/2 + dx)), int64(math.Round(float64(f.Y) + h/2 + dy))
}

// LinePoints returns the points of the line sh, its frame turned by its
// rotation about its center: the start and the end, flipped as it is.
func LinePoints(sh *model.Shape) (x1, y1, x2, y2 int64) {
	f := sh.Frame
	w, h := float64(f.Width), float64(f.Height)
	ax, ay, bx, by := -w/2, -h/2, w/2, h/2
	if sh.FlipH {
		ax, bx = bx, ax
	}
	if sh.FlipV {
		ay, by = by, ay
	}
	if sh.Rotation != 0 {
		sin, cos := math.Sincos(radians(sh.Rotation))
		ax, ay = turn(ax, ay, sin, cos)
		bx, by = turn(bx, by, sin, cos)
	}
	cx, cy := float64(f.X)+w/2, float64(f.Y)+h/2
	r := func(v float64) int64 { return int64(math.Round(v)) }
	return r(cx + ax), r(cy + ay), r(cx + bx), r(cy + by)
}

// Turned gives sh, its width and height read, the position and the
// rotation of draw:transform t: its frame turned about its center. It
// reports whether t turns and moves the shape alone, as kells writes it
// and as LibreOffice does.
func Turned(sh *model.Shape, t string) bool {
	var angle float64
	var tx, ty int64
	turned, moved := false, false
	for t = strings.TrimSpace(t); t != ""; t = strings.TrimSpace(t) {
		open := strings.IndexByte(t, '(')
		end := strings.IndexByte(t, ')')
		if open < 0 || end < open {
			return false
		}
		name, args := strings.TrimSpace(t[:open]), strings.Fields(strings.ReplaceAll(t[open+1:end], ",", " "))
		t = t[end+1:]
		switch {
		case name == "rotate" && len(args) == 1 && !turned && !moved:
			v, err := strconv.ParseFloat(args[0], 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return false
			}
			angle, turned = v, true
		case name == "translate" && len(args) >= 1 && len(args) <= 2 && !moved:
			var ok bool
			if tx, ok = ParseLength(args[0]); !ok {
				return false
			}
			if len(args) == 2 {
				if ty, ok = ParseLength(args[1]); !ok {
					return false
				}
			}
			moved = true
		default:
			return false
		}
	}
	if !moved {
		return false
	}
	deg := -angle * 180 / math.Pi
	sh.Rotation = model.Turn(int32(math.Round(math.Mod(deg, 360)*60000)), 0)
	sin, cos := math.Sincos(radians(sh.Rotation))
	w, h := float64(sh.Frame.Width), float64(sh.Frame.Height)
	dx, dy := turn(w/2, h/2, sin, cos) // from the corner to the center
	sh.Frame.X = int64(math.Round(float64(tx) + dx - w/2))
	sh.Frame.Y = int64(math.Round(float64(ty) + dy - h/2))
	return true
}
