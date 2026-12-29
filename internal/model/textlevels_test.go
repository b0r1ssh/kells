package model

import (
	"reflect"
	"testing"
)

// Levels are laid over others and taken off them level by level.
func TestTextLevels(t *testing.T) {
	t.Parallel()

	size := func(n int64) TextLevel { return TextLevel{Run: RunFormat{Size: Some(n)}} }
	bullet := TextLevel{Label: Some(ListLevel{Style: NumBullet, Text: "-"}), Paragraph: ParagraphFormat{Align: Some(AlignRight)}}
	under, top := TextLevels{size(9), size(8)}, TextLevels{bullet, {}, size(7)}
	all := under.Overlay(top)
	if want := (TextLevels{bullet.Overlay(size(9)), size(8), size(7)}); !reflect.DeepEqual(all, want) {
		t.Errorf("over the others, the levels are %+v", all)
	}
	if got := all.Minus(under); !reflect.DeepEqual(got, TextLevels{bullet, {}, size(7)}) {
		t.Errorf("without the others, the levels are %+v", got)
	}
	if all.Minus(all) != nil || (TextLevels{{}, {}}).Trim() != nil || len((TextLevels{{}, size(1), {}}).Trim()) != 2 {
		t.Error("levels that set nothing are left")
	}
	if got := under.Overlay(nil); &got[0] != &under[0] {
		t.Error("nothing over levels copies them")
	}
	if all.At(2) != size(7) || all.At(3) != (TextLevel{}) {
		t.Errorf("the levels past the last are %+v", all.At(3))
	}
	colored := TextLevels{{Run: RunFormat{Color: Some(Color(1))}, Label: Some(ListLevel{Color: Some(Color(2))})}, {}}
	colored.EachColor(func(c *Color) { *c += 5 })
	if colored[0].Run.Color.Value != 6 || colored[0].Label.Value.Color.Value != 7 || colored[1] != (TextLevel{}) {
		t.Errorf("their colors are %+v", colored)
	}
}

// What text shows beyond another is said whole: what the other alone has is turned off.
func TestBeyond(t *testing.T) {
	t.Parallel()

	under := TextLevel{Run: RunFormat{Bold: Some(true), Font: "Arial", Size: Some[int64](9)}, Paragraph: ParagraphFormat{IndentLeft: Some[int64](5)},
		Label: Some(ListLevel{Style: NumBullet, Text: "-"})}
	got := TextLevel{Run: RunFormat{Italic: Some(true), Size: Some[int64](9)}}.Beyond(under)
	want := TextLevel{Run: RunFormat{Bold: Some(false), Italic: Some(true)}, Paragraph: ParagraphFormat{IndentLeft: Some[int64](0)}, Label: Some(ListLevel{Style: NoLabel})}
	if got != want {
		t.Errorf("beyond the other is %+v", got)
	}
	if got := under.Beyond(under); got != (TextLevel{}) {
		t.Errorf("beyond itself is %+v", got)
	}
	if got := (TextLevel{Label: Some(ListLevel{Style: NoLabel}), Run: RunFormat{Bold: Some(false)}}).Beyond(TextLevel{}); got != (TextLevel{}) {
		t.Errorf("what text shows by itself is beyond nothing: %+v", got)
	}
}
