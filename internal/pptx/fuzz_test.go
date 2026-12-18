package pptx

import (
	"bytes"
	"io"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// seedPresentation returns a presentation of what the reader reads: text
// boxes of formatted text, rectangles, ellipses and lines with fills,
// outlines and arrowheads.
func seedPresentation() *model.Presentation {
	bold := model.RunFormat{Bold: model.Some(true), Size: model.Some[int64](355600), Color: model.Some[model.Color](0xC00000), Font: "Arial"}
	text := func(runs ...model.Run) []*model.Paragraph {
		return []*model.Paragraph{{Runs: runs, Format: model.ParagraphFormat{Align: model.Some(model.AlignCenter), LineSpacing: model.Some(model.LineSpacing{Multiple: 1.5})}}}
	}
	return &model.Presentation{
		SlideWidth: 9144000, SlideHeight: 6858000,
		Slides: []*model.Slide{{Shapes: []*model.Shape{
			{Kind: model.TextBoxShape, Frame: model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000},
				Paragraphs: text(model.Run{Text: "Sales "}, model.Run{Text: "up\t12%", Format: bold}, model.Run{Text: " here", Link: "https://example.com"})},
			{Kind: model.RectangleShape, Frame: model.Rect{X: 360000, Y: 1440000, Width: 1800000, Height: 900000},
				HasFill: true, Fill: 0x4472C4, HasLine: true, Line: 0x2F528F, LineWidth: 12700, Alt: "box", Paragraphs: text(model.Run{Text: "a\nb"})},
			{Kind: model.EllipseShape, Frame: model.Rect{X: 2520000, Y: 1440000, Width: 900000, Height: 900000}},
			{Kind: model.LineShape, Frame: model.Rect{X: 360000, Y: 2880000, Width: 1800000, Height: 360000}, FlipH: true,
				HasLine: true, Line: 0x008000, LineWidth: 25400, HeadEnd: model.OvalArrowhead, TailEnd: model.TriangleArrowhead},
		}}},
	}
}

// FuzzRead fuzzes the presentation, its first slide, the master and the theme of a pptx file, in a package otherwise
// sound: reading them, then writing what is read, may not panic or hang.
func FuzzRead(f *testing.F) {
	var b bytes.Buffer
	if err := Write(&b, seedPresentation(), ""); err != nil {
		f.Fatal(err)
	}
	seed, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		f.Fatal(err)
	}
	names := []string{"ppt/presentation.xml", "ppt/slides/slide1.xml", "ppt/slideMasters/slideMaster1.xml", "ppt/theme/theme1.xml"}
	seeds := make([][]byte, 0, len(names))
	for _, n := range names {
		data, err := seed.ReadFile(n)
		if err != nil {
			f.Fatal(err)
		}
		seeds = append(seeds, data)
	}
	f.Add(seeds[0], seeds[1], seeds[2], seeds[3])
	// The parts of the seed, read once: the runs only change some.
	type part struct {
		name string
		data []byte
	}
	files := make([]part, 0, len(seed.Files()))
	for _, file := range seed.Files() {
		data, err := seed.ReadFile(file.Name)
		if err != nil {
			f.Fatal(err)
		}
		files = append(files, part{file.Name, data})
	}
	f.Fuzz(func(t *testing.T, presentation, slide, master, themePart []byte) {
		fuzzed := map[string][]byte{}
		for i, data := range [][]byte{presentation, slide, master, themePart} {
			fuzzed[names[i]] = data
		}
		var pkg bytes.Buffer
		w := zipx.NewWriter(&pkg)
		for _, file := range files {
			data, ok := fuzzed[file.name]
			if !ok {
				data = file.data
			}
			// Stored: deflate is slow under the instrumentation of fuzzing.
			if err := w.Stored(file.name, data); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		zr, err := zipx.NewReader(bytes.NewReader(pkg.Bytes()), int64(pkg.Len()), zipx.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		p, err := Read(zr)
		if err != nil {
			return // errors are expected: only panics and hangs fail
		}
		_ = Write(io.Discard, p, "")
	})
}
