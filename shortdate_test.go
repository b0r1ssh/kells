package kells

import "testing"

// TestShortDates checks the dates each language shows its own way.
func TestShortDates(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		wb, _ := NewWorkbook(format)
		s, _ := wb.AddSheet("S")
		for ref, code := range map[string]string{"A1": "mm-dd-yy", "A2": "m/d/yy h:mm", "A3": "d-mmm", "A4": `mm\-dd\-yy`} {
			check(t, s.SetCellNumber(ref, 46374.5))
			r, _ := s.Range(ref)
			check(t, r.SetNumberFormat(code))
		}
		parts := written(t, wb)
		if format == Xlsx {
			wantIn(t, parts, "xl/styles.xml", `<numFmts count="1"><numFmt numFmtId="164" formatCode="mm\-dd\-yy"/></numFmts>`, `<xf numFmtId="14"`, `<xf numFmtId="22"`, `<xf numFmtId="16"`, `<xf numFmtId="164"`)
		} else {
			wantIn(t, parts, "content.xml", `number:format-source="language"`, `<text:p>2026-12-18</text:p>`, `<text:p>2026-12-18 12:00</text:p>`)
		}
		read := resaved(t, wb).Sheets()[0]
		for ref, want := range map[string]string{"A1": "mm-dd-yy", "A2": "m/d/yy h:mm", "A3": "d-mmm"} {
			r, _ := read.Range(ref)
			if got := r.NumberFormat(); got != want {
				t.Errorf("%v: %s shown as %q, want %q", format, ref, got, want)
			}
		}
	}
}
