package model

import "testing"

func TestUnits(t *testing.T) {
	t.Parallel()

	for name, u := range map[string][2]int64{
		"inch": {Inch, 914400}, "centimeter": {Centimeter, 360000}, "millimeter": {Millimeter, 36000},
		"point": {Point, 12700}, "pica": {Pica, 152400}, "pixel": {Pixel, 9525}, "half point": {HalfPoint, 6350},
		"twip": {Twip, 635}, "hundredth of a point": {HundredthPoint, 127}, "digit": {DigitWidth, 66675},
	} {
		if u[0] != u[1] {
			t.Errorf("%s is %d EMU, want %d", name, u[0], u[1])
		}
	}
	for emu, want := range map[int64]string{0: "0", Point: "1", 10*Point + HalfPoint: "10.5", 190: "0.01", 191: "0.02", -Point: "-1"} {
		if got := FormatPoints(emu); got != want {
			t.Errorf("FormatPoints(%d) = %q, want %q", emu, got, want)
		}
	}
}

func TestIsExcelWidth(t *testing.T) {
	t.Parallel()

	for px, want := range map[int64]bool{61: false, 62: true, 64: true, 66: true, 67: false} {
		if IsExcelWidth(px*Pixel) != want {
			t.Errorf("%d pixels: %t", px, !want)
		}
	}
}
