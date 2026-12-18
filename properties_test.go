package kells

import (
	"math"
	"reflect"
	"testing"
	"time"
)

// propertied is what the three kinds of file have in common for their
// properties.
type propertied interface {
	File
	SetProperties(p Properties) error
	Properties() Properties
	SetCustomProperty(name string, value any) error
	DeleteCustomProperty(name string) error
	CustomProperties() []CustomProperty
	Touch(by string)
}

// files returns a new file of each kind, in each format kells writes.
func files(t *testing.T) []propertied {
	t.Helper()
	formats := []Format{Odt, Docx, Odp, Pptx, Ods, Xlsx}
	all := make([]propertied, 0, len(formats))
	for _, f := range formats {
		file, err := newFile(f.kind(), f)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, file.(propertied))
	}
	return all
}

// fullProperties sets every property, at a precision the files keep.
var fullProperties = Properties{
	Title:          "Q3 report",
	Subject:        "Sales",
	Author:         "Boris",
	Keywords:       []string{"sales", "2026", "été"},
	Description:    "Quarterly figures <draft> & notes",
	Category:       "Finance",
	Company:        "ACME",
	Manager:        "Alice",
	Language:       "fr-FR",
	Created:        time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC),
	Modified:       time.Date(2026, 12, 17, 18, 5, 42, 0, time.UTC),
	LastModifiedBy: "Claire",
	Revision:       7,
	EditingTime:    90 * time.Minute,
	Application:    "kells",
}

func TestNewProperties(t *testing.T) {
	t.Parallel()

	before := time.Now().UTC().Truncate(time.Second)
	for _, f := range files(t) {
		p := f.Properties()
		after := time.Now().UTC()
		if p.Created.Before(before) || p.Created.After(after) || !p.Modified.Equal(p.Created) {
			t.Errorf("%v: created %v, modified %v, not now", f.Format(), p.Created, p.Modified)
		}
		if p.Revision != 1 || p.Application != "kells" || p.Title != "" || len(f.CustomProperties()) != 0 {
			t.Errorf("%v: new properties %+v", f.Format(), p)
		}
	}
}

func TestSetProperties(t *testing.T) {
	t.Parallel()

	for _, f := range files(t) {
		if err := f.SetProperties(fullProperties); err != nil {
			t.Fatal(err)
		}
		got := f.Properties()
		if !reflect.DeepEqual(got, fullProperties) {
			t.Errorf("%v: got %+v", f.Format(), got)
		}
		got.Keywords[0] = "changed"
		if f.Properties().Keywords[0] != "sales" {
			t.Errorf("%v: Properties shares its keywords", f.Format())
		}
		if err := f.SetProperties(Properties{Title: "Only"}); err != nil {
			t.Fatal(err)
		}
		if got := f.Properties(); !reflect.DeepEqual(got, Properties{Title: "Only"}) {
			t.Errorf("%v: SetProperties did not replace every field: %+v", f.Format(), got)
		}
	}
}

func TestSetPropertiesInvalid(t *testing.T) {
	t.Parallel()

	invalid := map[string]Properties{
		"language with underscore": {Language: "fr_FR"},
		"language of one letter":   {Language: "f"},
		"language with space":      {Language: "en US"},
		"negative revision":        {Revision: -1},
		"negative editing time":    {EditingTime: -time.Second},
		"empty keyword":            {Keywords: []string{"a", " "}},
		"keyword with comma":       {Keywords: []string{"a,b"}},
		"keyword with semicolon":   {Keywords: []string{"a;b"}},
	}
	doc, _ := NewDocument(Docx)
	if err := doc.SetProperties(fullProperties); err != nil {
		t.Fatal(err)
	}
	for name, p := range invalid {
		if err := doc.SetProperties(p); err == nil {
			t.Errorf("%s: no error", name)
		}
		if !reflect.DeepEqual(doc.Properties(), fullProperties) {
			t.Fatalf("%s: properties changed by a refused SetProperties", name)
		}
	}
	for _, lang := range []string{"fr", "fr-FR", "zh-Hant-TW", "en-US-x-twain"} {
		if err := doc.SetProperties(Properties{Language: lang}); err != nil {
			t.Errorf("language %q: %v", lang, err)
		}
	}
}

func TestCustomProperties(t *testing.T) {
	t.Parallel()

	paris := time.FixedZone("Paris", 3600)
	when := time.Date(2026, 6, 1, 12, 0, 0, 0, paris)
	doc, _ := NewDocument(Odt)
	for _, c := range []CustomProperty{
		{"Client", "ACME"}, {"Budget", 12000}, {"Small", uint8(7)}, {"Rate", float32(0.5)},
		{"Signed", true}, {"Due", when}, {"Huge", uint64(1 << 40)},
	} {
		if err := doc.SetCustomProperty(c.Name, c.Value); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
	}
	if err := doc.SetCustomProperty("Budget", 15000.5); err != nil {
		t.Fatal(err)
	}
	if err := doc.DeleteCustomProperty("Small"); err != nil {
		t.Fatal(err)
	}
	want := []CustomProperty{
		{"Client", "ACME"}, {"Budget", 15000.5}, {"Rate", 0.5},
		{"Signed", true}, {"Due", when.UTC()}, {"Huge", int64(1 << 40)},
	}
	if got := doc.CustomProperties(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if err := doc.DeleteCustomProperty("Small"); err == nil {
		t.Error("deleting a missing property succeeded")
	}
	for name, value := range map[string]any{
		"struct": struct{}{}, "nil": nil, "NaN": math.NaN(), "infinite": math.Inf(1),
		"too large": uint64(math.MaxUint64), "zero time": time.Time{}, "slice": []string{"a"},
	} {
		if err := doc.SetCustomProperty(name, value); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := doc.SetCustomProperty(" ", "x"); err == nil {
		t.Error("blank name: no error")
	}
	if got := doc.CustomProperties(); len(got) != len(want) {
		t.Errorf("refused values were set: %v", got)
	}
}

func TestTouch(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	if err := pres.SetProperties(fullProperties); err != nil {
		t.Fatal(err)
	}
	before := time.Now().UTC().Truncate(time.Second)
	pres.Touch("Denis")
	p := pres.Properties()
	if p.Revision != 8 || p.LastModifiedBy != "Denis" || p.Modified.Before(before) || !p.Created.Equal(fullProperties.Created) {
		t.Errorf("after Touch: %+v", p)
	}
	pres.Touch("")
	if p := pres.Properties(); p.Revision != 9 || p.LastModifiedBy != "Denis" {
		t.Errorf("after Touch(\"\"): revision %d, by %q", p.Revision, p.LastModifiedBy)
	}
}
