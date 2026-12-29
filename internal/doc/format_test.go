package doc

import (
	"reflect"
	"testing"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// sprm returns the sprm op of operand arg, as a grpprl holds it.
func sprm(op uint16, arg ...byte) []byte {
	return append([]byte{byte(op), byte(op >> 8)}, arg...)
}

// grpprl returns the sprms one after the other.
func grpprl(sprms ...[]byte) []byte {
	var b []byte
	for _, s := range sprms {
		b = append(b, s...)
	}
	return b
}

func TestApplyPara(t *testing.T) {
	t.Parallel()

	g := grpprl(
		sprm(sprmPJc80, 1), sprm(sprmPJc, 3),
		sprm(sprmPDxaLeft80, 0x40, 0x01), sprm(sprmPDxaRight, 0xEC, 0xFF), sprm(sprmPDxaLeft1, 0xF0, 0xFF),
		sprm(sprmPDyaBefore, 0x78, 0), sprm(sprmPDyaAfter, 0xF0, 0),
		sprm(sprmPFKeep, 1), sprm(sprmPFKeepFollow, 1), sprm(sprmPFPageBreakBefore, 1), sprm(sprmPFBiDi, 1),
		sprm(sprmPOutLvl, 2), sprm(sprmPIlfo, 3, 0), sprm(sprmPIlvl, 4), sprm(sprmPFTtp, 1),
		sprm(0x9999, 0xAA, 0xBB), // a sprm kells does not read, of two bytes
	)
	var f model.ParagraphFormat
	var x paraState
	eachSprm(g, func(op uint16, arg []byte) { applyPara(&f, &x, op, arg) })
	twips := func(v int64) model.Opt[int64] { return model.Some(v * model.Twip) }
	want := model.ParagraphFormat{
		Align: model.Some(model.AlignJustify), IndentLeft: twips(320), IndentRight: twips(-20), FirstLine: twips(-16),
		SpaceBefore: twips(120), SpaceAfter: twips(240),
		KeepTogether: model.Some(true), KeepWithNext: model.Some(true), BreakBefore: model.Some(model.PageBreak),
		RightToLeft: model.Some(true),
	}
	if f != want {
		t.Errorf("format\n%+v\nwant\n%+v", f, want)
	}
	if want := (paraState{ilfo: 3, ilvl: 4, hasIlfo: true, hasIlvl: true, outline: 3, ttp: true}); x != want {
		t.Errorf("state %+v, want %+v", x, want)
	}

	for _, tt := range []struct {
		arg  []byte
		want model.LineSpacing
	}{
		{[]byte{0x68, 0x01, 1, 0}, model.LineSpacing{Rule: model.LineMultiple, Multiple: 1.5}},
		{[]byte{0x10, 0xFF, 0, 0}, model.LineSpacing{Rule: model.LineExact, Height: 240 * model.Twip}},
		{[]byte{0xF0, 0x00, 0, 0}, model.LineSpacing{Rule: model.LineAtLeast, Height: 240 * model.Twip}},
	} {
		var f model.ParagraphFormat
		applyPara(&f, &x, sprmPDyaLine, tt.arg)
		if f.LineSpacing != model.Some(tt.want) {
			t.Errorf("line spacing % x read as %+v, want %+v", tt.arg, f.LineSpacing, tt.want)
		}
	}
	for v, want := range map[byte]model.Align{0: model.AlignLeft, 1: model.AlignCenter, 2: model.AlignRight, 4: model.AlignJustify} {
		var f model.ParagraphFormat
		applyPara(&f, &x, sprmPJc, []byte{v})
		if f.Align != model.Some(want) {
			t.Errorf("jc %d read as %+v", v, f.Align)
		}
	}
	applyPara(&f, &x, sprmPFPageBreakBefore, []byte{0})
	applyPara(&f, &x, sprmPOutLvl, []byte{9}) // body text
	if f.BreakBefore != model.Some(model.NoBreak) || x.outline != 0 {
		t.Errorf("break %+v, outline %d", f.BreakBefore, x.outline)
	}
}

func TestApplyChar(t *testing.T) {
	t.Parallel()

	rd := &reader{fonts: []string{"Times New Roman", "Arial", "MS Mincho", "Arial Unicode MS"}}
	g := grpprl(
		sprm(sprmCFBold, 1), sprm(sprmCFItalic, 0x81), sprm(sprmCFCaps, 0x80), sprm(sprmCFSmallCaps, 0),
		sprm(sprmCFStrike, 0), sprm(sprmCFDStrike, 1),
		sprm(sprmCKul, 11), sprm(sprmCHps, 24, 0), sprm(sprmCIco, 6), sprm(sprmCHighlight, 7),
		sprm(sprmCIss, 2), sprm(sprmCDxaSpace, 0xEC, 0xFF),
		sprm(sprmCRgFtc0, 1, 0), sprm(sprmCRgFtc1, 2, 0), sprm(sprmCRgFtc2, 0, 0), sprm(sprmCFtcBi, 3, 0),
		sprm(sprmCRgLid0, 0x0C, 0x04), sprm(sprmCIstd, 12, 0), sprm(sprmCSymbol, 9, 0, 0xB7, 0xF0),
		sprm(sprmCFSpec, 1), sprm(sprmCFRMarkDel, 1), sprm(sprmCShd80, 0x05, 0x04), // solid magenta
	)
	var f model.RunFormat
	x := newCharState()
	styled := model.RunFormat{Italic: model.Some(true)}
	eachSprm(g, func(op uint16, arg []byte) { rd.applyChar(&f, &x, op, arg, &styled) })
	want := model.RunFormat{
		Font: "Arial", EastAsianFont: "MS Mincho", ComplexFont: "Arial Unicode MS", Language: "fr-FR",
		Size: model.Some(int64(12 * model.Point)), Bold: model.Some(true), Italic: model.Some(false),
		Strike: model.Some(true), SmallCaps: model.Some(false), Underline: model.Some(model.UnderlineWavy),
		Color: model.Some(model.Color(0xFF0000)), Highlight: model.Some(model.Color(0xFFFF00)),
		VertAlign: model.Some(model.Subscript), LetterSpacing: model.Some(int64(-20 * model.Twip)),
	}
	if f != want {
		t.Errorf("format\n%+v\nwant\n%+v", f, want)
	}
	wantState := charState{istd: 12, spec: true, deleted: true, symFont: 9, symChar: 0xF0B7, shading: model.Some(model.Color(0xFF00FF)), ftc0: true, picLoc: -1}
	if x != wantState {
		t.Errorf("state %+v, want %+v", x, wantState)
	}

	// The fonts of other scripts when Latin text has none, an unknown
	// underline, the automatic color, a language of none, and a plain run.
	f, x = model.RunFormat{}, newCharState()
	for _, s := range [][]byte{
		sprm(sprmCRgFtc2, 0, 0), sprm(sprmCKul, 99), sprm(sprmCCv, 1, 2, 3, 0xFF), sprm(sprmCRgLid0_80, 0, 4),
		sprm(sprmCIss, 1), sprm(sprmCHps, 0, 0),
	} {
		eachSprm(s, func(op uint16, arg []byte) { rd.applyChar(&f, &x, op, arg, &styled) })
	}
	want = model.RunFormat{Font: "Times New Roman", Underline: model.Some(model.UnderlineSingle), VertAlign: model.Some(model.Superscript)}
	if f != want {
		t.Errorf("format\n%+v\nwant\n%+v", f, want)
	}
	rd.applyChar(&f, &x, sprmCCv, []byte{0x12, 0x34, 0x56, 0}, &styled)
	rd.applyChar(&f, &x, sprmCIss, []byte{0}, &styled)
	if f.Color != model.Some(model.Color(0x123456)) || f.VertAlign != model.Some(model.Baseline) {
		t.Errorf("color %+v, vertical alignment %+v", f.Color, f.VertAlign)
	}
	rd.applyChar(&f, &x, sprmCPlain, []byte{0}, &styled)
	if f != (model.RunFormat{}) || x.ftc0 {
		t.Errorf("plain: %+v", f)
	}
}

func TestShading(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		v    uint16
		want model.Opt[model.Color]
	}{
		{0xFFFF, model.Opt[model.Color]{}},
		{6 << 5, model.Some(model.Color(0xFF0000))},            // clear: the color behind
		{1<<10 | 2, model.Some(model.Color(0x0000FF))},         // solid: the color in front
		{12<<10 | 2 | 6<<5, model.Some(model.Color(0x3300CC))}, // 80 % of blue over red
		{3 << 10, model.Some(model.Color(0xE6E6E6))},           // 10 % of the automatic colors: black over white
		{24<<10 | 8<<5 | 1, model.Some(model.Color(0x8F8F8F))}, // thin lines that cross, black over white
		{30<<10 | 6<<5 | 2, model.Some(model.Color(0xFF0000))}, // a pattern that is none: the color behind
		{0, model.Opt[model.Color]{}},                          // clear of the automatic color
		{1<<10 | 17, model.Some(model.Color(0))},               // solid of an ico out of range, automatic
		{1<<10 | 16, model.Some(model.Color(0xC0C0C0))},        // the last ico
		{1<<10 | 1, model.Some(model.Color(0x000000))},         // the first one
		{1 << 10, model.Some(model.Color(0))},                  // solid of the automatic color
		{62<<10 | 6<<5 | 2, model.Some(model.Color(0x0800F7))}, // the last pattern, 97 %
		{63<<10 | 6<<5 | 2, model.Some(model.Color(0xFF0000))}, // past it
		{0x1F | 0x1F<<5, model.Opt[model.Color]{}},             // icos out of range, clear
		{16<<5 | 0<<10, model.Some(model.Color(0xC0C0C0))},     // clear, the last ico behind
	} {
		if got := shd80(tt.v); got != tt.want {
			t.Errorf("Shd80 %#04x read as %+v, want %+v", tt.v, got, tt.want)
		}
	}
	for _, tt := range []struct {
		arg  []byte
		want model.Opt[model.Color]
	}{
		{[]byte{10, 1, 2, 3, 0, 4, 5, 6, 0, 0, 0}, model.Some(model.Color(0x040506))}, // clear, after its size
		{[]byte{1, 2, 3, 0, 4, 5, 6, 0, 1, 0}, model.Some(model.Color(0x010203))},     // solid
		{[]byte{1, 2, 3, 0, 4, 5, 6, 0, 5, 0}, model.Some(model.Color(0x030405))},     // 25 %
		{[]byte{0, 0, 0, 0xFF, 0, 0, 0, 0xFF, 0, 0}, model.Opt[model.Color]{}},        // automatic, clear
		{[]byte{1, 2, 3}, model.Opt[model.Color]{}},                                   // cut
	} {
		if got := shd(tt.arg); got != tt.want {
			t.Errorf("SHDOperand % x read as %+v, want %+v", tt.arg, got, tt.want)
		}
	}
}

func TestToggle(t *testing.T) {
	t.Parallel()

	on, off, unset := model.Some(true), model.Some(false), model.Opt[bool]{}
	for _, tt := range []struct {
		v      byte
		styled model.Opt[bool]
		want   model.Opt[bool]
	}{
		{0, on, off}, {1, off, on}, {0x80, on, unset}, {0x81, on, off}, {0x81, unset, on}, {0x7F, off, on},
	} {
		if got := toggle(tt.v, tt.styled); got != tt.want {
			t.Errorf("toggle %#x of a style %+v read as %+v, want %+v", tt.v, tt.styled, got, tt.want)
		}
	}
}

func TestSprms(t *testing.T) {
	t.Parallel()

	// The sizes of the operands of each spra, and of those that state
	// their own.
	g := grpprl(
		sprm(0x0800, 1), sprm(0x2A00, 2), sprm(0x4A00, 3, 3), sprm(0x6A00, 4, 4, 4, 4), sprm(0x8800, 5, 5),
		sprm(0xA800, 6, 6), sprm(0xE800, 7, 7, 7), sprm(0xC800, 2, 8, 8),
		sprm(sprmTDefTable, 3, 0, 9, 9), sprm(sprmPChgTabs, 2, 10, 10),
		sprm(sprmPChgTabs, 255, 1, 0, 0, 0, 0, 1, 0, 0, 0), // closing tabs: one deleted, one added
	)
	var got [][]byte
	eachSprm(g, func(op uint16, arg []byte) { got = append(got, arg) })
	want := [][]byte{
		{1}, {2}, {3, 3}, {4, 4, 4, 4}, {5, 5}, {6, 6}, {7, 7, 7}, {8, 8},
		{9, 9}, {10, 10}, {1, 0, 0, 0, 0, 1, 0, 0, 0}, // its operand past the 255 that stands for its size
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("operands\n%v\nwant\n%v", got, want)
	}
	// A sprm whose operand runs past the end ends the grpprl.
	n := 0
	eachSprm(grpprl(sprm(0x0800, 1), sprm(0x6A00, 4)), func(uint16, []byte) { n++ })
	if n != 1 {
		t.Errorf("%d sprms of a cut grpprl", n)
	}

	for _, tt := range []struct {
		prm  uint16
		want []byte
	}{
		{0x55<<1 | 1<<8, sprm(0x0835, 1)}, // bold, by its index
		{0x00, nil},
		{0x01 << 1, nil}, // an index of no sprm
	} {
		if got := prm0(tt.prm); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Prm0 %#04x read as % x, want % x", tt.prm, got, tt.want)
		}
	}
}

func TestFields(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		instr, link string
	}{
		{` HYPERLINK "https://example.com/a b" `, "https://example.com/a b"},
		{`HYPERLINK "file.doc" \l "part 2" \o "tip"`, "file.doc#part 2"},
		{`hyperlink \t "_blank" "https://example.com"`, "https://example.com"},
		{`HYPERLINK "say \"hi\""`, `say "hi"`},
		{`HYPERLINK \l "only"`, "#only"},
		{` PAGE `, ""},
		{``, ""},
	} {
		if got := fieldLink(tt.instr); got != tt.link {
			t.Errorf("%q links to %q, want %q", tt.instr, got, tt.link)
		}
	}
	for instr, want := range map[string]model.Field{
		" PAGE \\* MERGEFORMAT ": model.PageNumber, "numpages": model.PageCount, " DATE ": model.NoField, "  ": model.NoField,
	} {
		if got := fieldKind(instr); got != want {
			t.Errorf("%q is the field %d, want %d", instr, got, want)
		}
	}
	if got := fieldArgs(`a "" "b c"d`); !reflect.DeepEqual(got, []string{"a", "", "b c", "d"}) {
		t.Errorf("words %q", got)
	}
}

// TestSymbol checks that a symbol, a character of a font of its own, is a
// run apart in that font.
func TestSymbol(t *testing.T) {
	t.Parallel()

	s := &story{rd: &reader{d: &model.Document{}, text: &text{chars: utf16.Encode([]rune("a(b("))}, fonts: []string{"Arial", "Wingdings"}}}
	x := newCharState()
	x.symFont, x.symChar = 1, 0xF0E0
	p := &model.Paragraph{}
	s.chars(p, 0, 3, model.Run{Format: model.RunFormat{Font: "Arial"}}, &x)
	x.symFont = 9 // a font the file lacks
	s.chars(p, 3, 4, model.Run{Format: model.RunFormat{Font: "Arial"}}, &x)
	want := []*model.Run{
		{Text: "a", Format: model.RunFormat{Font: "Arial"}}, {Text: "\uF0E0", Format: model.RunFormat{Font: "Wingdings"}},
		{Text: "b", Format: model.RunFormat{Font: "Arial"}}, {Text: "\uF0E0", Format: model.RunFormat{Font: "Arial"}},
	}
	if !reflect.DeepEqual(p.Runs, want) {
		t.Errorf("runs %+v, want %+v", p.Runs, want)
	}
}

func TestReadTextDamaged(t *testing.T) {
	t.Parallel()

	doc := []byte("abcdefgh")
	// pcd returns a PCD of the characters at fc, compressed.
	pcd := func(fc uint32) []byte {
		b := make([]byte, 8)
		le.PutUint32(b[2:], fc*2|0x40000000)
		return b
	}
	plcPcd := func(cps []int32, pcds ...[]byte) []byte {
		var b []byte
		for _, cp := range cps {
			b = le.AppendUint32(b, uint32(cp))
		}
		for _, p := range pcds {
			b = append(b, p...)
		}
		return b
	}
	clx := func(plc []byte) []byte {
		// A Prc of a sprm, then the Pcdt.
		b := append(append([]byte{1, 3, 0}, sprm(sprmCFBold, 1)...), 2)
		b = le.AppendUint32(b, uint32(len(plc)))
		return append(b, plc...)
	}
	// A piece past the stream, cut to it; one overlapping it, left out;
	// one of no characters, left out.
	tx := readText(clx(plcPcd([]int32{0, 3, 20, 2, 4}, pcd(0), pcd(5), pcd(0), pcd(1))), doc)
	if got := string(utf16Chars(tx.chars)); got != "abcfgh" {
		t.Errorf("characters %q", got)
	}
	if tx.fc(4) != 6 || tx.fc(99) != -1 || tx.prm(99) != nil {
		t.Errorf("fc %d, %d", tx.fc(4), tx.fc(99))
	}
	if len(tx.grpprls) != 1 || !reflect.DeepEqual(tx.grpprls[0], sprm(sprmCFBold, 1)) {
		t.Errorf("grpprls % x", tx.grpprls)
	}
	// A Prm1 names a grpprl of the Clx, or none.
	tx.pieces[0].prm = 0<<1 | 1
	tx.pieces[1].prm = 5<<1 | 1
	if !reflect.DeepEqual(tx.prm(0), sprm(sprmCFBold, 1)) || tx.prm(4) != nil {
		t.Errorf("prms % x, % x", tx.prm(0), tx.prm(4))
	}
	if tx := readText(nil, doc); len(tx.chars) != 0 {
		t.Errorf("no Clx: %d characters", len(tx.chars))
	}
}

// utf16Chars returns the characters u, each a rune.
func utf16Chars(u []uint16) []rune {
	r := make([]rune, len(u))
	for i, c := range u {
		r[i] = rune(c)
	}
	return r
}
