package opc

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// Count is a count of the content stated in the extended properties, such
// as Words or Slides.
type Count struct {
	Name string
	N    int
}

// Names of the property parts kells writes.
const (
	CoreName     = "docProps/core.xml"
	ExtendedName = "docProps/app.xml"
	CustomName   = "docProps/custom.xml"
)

// fmtidUser is the format identifier Office gives custom properties.
const fmtidUser = "{D5CDD505-2E9C-101B-9397-08002B2CF9AE}"

// Properties returns the property parts of m, the custom one only when m
// has custom properties, and the relationships of the package to them.
// The extended properties state counts, in their order.
func Properties(m *model.Meta, counts []Count) ([]Part, []Rel) {
	parts := []Part{
		{Name: CoreName, ContentType: TypeCore, Write: XML(func(x *xmlx.Writer) { writeCore(x, m) })},
		{Name: ExtendedName, ContentType: TypeExtended, Write: XML(func(x *xmlx.Writer) { writeExtended(x, m, counts) })},
	}
	rels := []Rel{{Type: RelCore, Target: CoreName}, {Type: RelExtended, Target: ExtendedName}}
	if len(m.Custom) > 0 {
		parts = append(parts, Part{Name: CustomName, ContentType: TypeCustom, Write: XML(func(x *xmlx.Writer) { writeCustom(x, m.Custom) })})
		rels = append(rels, Rel{Type: RelCustom, Target: CustomName})
	}
	return parts, rels
}

func leaf(x *xmlx.Writer, name, value string) {
	if value != "" {
		x.Leaf(name, value)
	}
}

func writeCore(x *xmlx.Writer, m *model.Meta) {
	x.Start("cp:coreProperties")
	x.Attr("xmlns:cp", NSCore)
	x.Attr("xmlns:dc", NSDC)
	x.Attr("xmlns:dcterms", NSDCTerms)
	x.Attr("xmlns:dcmitype", NSDCMIType)
	x.Attr("xmlns:xsi", NSXSI)
	leaf(x, "dc:title", m.Title)
	leaf(x, "dc:subject", m.Subject)
	leaf(x, "dc:creator", m.Author)
	leaf(x, "cp:keywords", strings.Join(m.Keywords, ", "))
	leaf(x, "dc:description", m.Description)
	leaf(x, "cp:category", m.Category)
	leaf(x, "dc:language", m.Language)
	leaf(x, "cp:lastModifiedBy", m.LastModifiedBy)
	if m.Revision > 0 {
		x.Leaf("cp:revision", strconv.Itoa(m.Revision))
	}
	for _, d := range []struct {
		name string
		t    time.Time
	}{{"dcterms:created", m.Created}, {"dcterms:modified", m.Modified}} {
		if !d.t.IsZero() {
			x.Start(d.name)
			x.Attr("xsi:type", "dcterms:W3CDTF")
			x.Text(xmlx.FormatDateTime(d.t))
			x.End()
		}
	}
	x.End()
}

func writeExtended(x *xmlx.Writer, m *model.Meta, counts []Count) {
	x.Start("Properties")
	x.Attr("xmlns", NSExtended)
	x.Attr("xmlns:vt", NSVTypes)
	leaf(x, "Application", m.Application)
	if minutes := int64(m.EditingTime / time.Minute); minutes > 0 {
		x.Leaf("TotalTime", strconv.FormatInt(minutes, 10))
	}
	leaf(x, "Company", m.Company)
	leaf(x, "Manager", m.Manager)
	for _, c := range counts {
		x.Leaf(c.Name, strconv.Itoa(c.N))
	}
	x.End()
}

func writeCustom(x *xmlx.Writer, custom []model.Property) {
	x.Start("Properties")
	x.Attr("xmlns", NSCustom)
	x.Attr("xmlns:vt", NSVTypes)
	pid := 2 // 0 and 1 are reserved
	for _, p := range custom {
		var typ, text string
		switch v := p.Value.(type) {
		case string:
			typ, text = "vt:lpwstr", v
		case int64:
			if v >= math.MinInt32 && v <= math.MaxInt32 {
				typ, text = "vt:i4", strconv.FormatInt(v, 10)
			} else {
				typ, text = "vt:r8", strconv.FormatFloat(float64(v), 'g', -1, 64)
			}
		case float64:
			typ, text = "vt:r8", strconv.FormatFloat(v, 'g', -1, 64)
		case bool:
			typ, text = "vt:bool", strconv.FormatBool(v)
		case time.Time:
			typ, text = "vt:filetime", xmlx.FormatDateTime(v)
		default:
			continue
		}
		x.Start("property")
		x.Attr("fmtid", fmtidUser)
		x.AttrInt("pid", int64(pid))
		x.Attr("name", p.Name)
		x.Leaf(typ, text)
		x.End()
		pid++
	}
	x.End()
}

// ReadProperties reads the property parts of the package, which its
// relationships name, into a Meta. A part missing is no error.
func ReadProperties(zr *zipx.Reader) (model.Meta, error) {
	var m model.Meta
	rels, err := ReadRels(zr, "")
	if err != nil {
		return m, err
	}
	for _, r := range rels {
		name := resolve("", r.Target)
		if zr.File(name) == nil {
			continue
		}
		switch r.Type {
		case RelCore, RelCoreOld:
			err = readXML(zr, name, func(x *xmlx.Reader) error { return readCore(x, &m) })
		case RelExtended:
			err = readXML(zr, name, func(x *xmlx.Reader) error { return readExtended(x, &m) })
		case RelCustom:
			err = readXML(zr, name, func(x *xmlx.Reader) error { return readCustom(x, &m) })
		}
		if err != nil {
			return m, err
		}
	}
	return m, nil
}

func readCore(x *xmlx.Reader, m *model.Meta) error {
	return x.Children(func(se xml.StartElement) error {
		text, err := x.Text()
		if err != nil {
			return err
		}
		text = strings.TrimSpace(text)
		switch se.Name {
		case xml.Name{Space: NSDC, Local: "title"}:
			m.Title = text
		case xml.Name{Space: NSDC, Local: "subject"}:
			m.Subject = text
		case xml.Name{Space: NSDC, Local: "creator"}:
			m.Author = text
		case xml.Name{Space: NSCore, Local: "keywords"}:
			m.Keywords = splitKeywords(text)
		case xml.Name{Space: NSDC, Local: "description"}:
			m.Description = text
		case xml.Name{Space: NSCore, Local: "category"}:
			m.Category = text
		case xml.Name{Space: NSDC, Local: "language"}:
			m.Language = text
		case xml.Name{Space: NSCore, Local: "lastModifiedBy"}:
			m.LastModifiedBy = text
		case xml.Name{Space: NSCore, Local: "revision"}:
			m.Revision = count(text)
		case xml.Name{Space: NSDCTerms, Local: "created"}:
			m.Created = xmlx.ParseDateTime(text)
		case xml.Name{Space: NSDCTerms, Local: "modified"}:
			m.Modified = xmlx.ParseDateTime(text)
		}
		return nil
	})
}

// splitKeywords splits the keywords of a file, which Word separates with
// semicolons and other programs with commas.
func splitKeywords(s string) []string {
	var keywords []string
	for _, k := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
		if k = strings.TrimSpace(k); k != "" {
			keywords = append(keywords, k)
		}
	}
	return keywords
}

// count parses a count, 0 when it is not one.
func count(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func readExtended(x *xmlx.Reader, m *model.Meta) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name.Space != NSExtended {
			return nil
		}
		text, err := x.Text()
		if err != nil {
			return err
		}
		text = strings.TrimSpace(text)
		s := &m.Stats
		switch se.Name.Local {
		case "Application":
			m.Application = text
		case "Company":
			m.Company = text
		case "Manager":
			m.Manager = text
		case "TotalTime":
			if n := count(text); int64(n) < math.MaxInt64/int64(time.Minute) {
				m.EditingTime = time.Duration(n) * time.Minute
			}
		case "Pages":
			s.Pages = count(text)
		case "Words":
			s.Words = count(text)
		case "Characters":
			s.Characters = count(text)
		case "CharactersWithSpaces":
			s.CharactersWithSpaces = count(text)
		case "Lines":
			s.Lines = count(text)
		case "Paragraphs":
			s.Paragraphs = count(text)
		case "Slides":
			s.Slides = count(text)
		case "HiddenSlides":
			s.HiddenSlides = count(text)
		case "Notes":
			s.Notes = count(text)
		}
		return nil
	})
}

func readCustom(x *xmlx.Reader, m *model.Meta) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != (xml.Name{Space: NSCustom, Local: "property"}) {
			return nil
		}
		name, _ := xmlx.Attr(se, "", "name")
		return x.Children(func(v xml.StartElement) error {
			text, err := x.Text()
			if err != nil || name == "" || v.Name.Space != NSVTypes {
				return err
			}
			if value, ok := vtValue(v.Name.Local, text); ok {
				m.Custom = append(m.Custom, model.Property{Name: name, Value: value})
			}
			return nil
		})
	})
}

// vtValue decodes a value of the docPropsVTypes schema of type typ. The
// types kells does not keep, such as vectors and blobs, give false.
func vtValue(typ, text string) (any, bool) {
	s := strings.TrimSpace(text)
	switch typ {
	case "lpwstr", "lpstr", "bstr":
		return text, true
	case "i1", "i2", "i4", "i8", "int", "ui1", "ui2", "ui4", "ui8", "uint":
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n, true
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil && !math.IsInf(f, 0)
	case "r4", "r8", "decimal", "cy":
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
	case "bool":
		return s == "true" || s == "1", true
	case "filetime", "date":
		t := xmlx.ParseDateTime(s)
		return t, !t.IsZero()
	}
	return nil, false
}
