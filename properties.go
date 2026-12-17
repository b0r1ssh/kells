package kells

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
)

// Properties are the properties of a file, the ones office suites show in
// their File > Properties dialog.
type Properties struct {
	Title       string
	Subject     string
	Author      string   // who created the file
	Keywords    []string // each without commas nor semicolons
	Description string   // the comments
	Category    string
	Company     string
	Manager     string
	Language    string // a BCP 47 tag, such as "fr-FR"

	Created        time.Time
	Modified       time.Time
	LastModifiedBy string
	Revision       int           // how many times the file was saved
	EditingTime    time.Duration // total time spent editing the file
	Application    string        // the program that wrote the file
}

// CustomProperty is a property of a file that its author named. Its Value
// is a string, an int64, a float64, a bool or a time.Time.
type CustomProperty struct {
	Name  string
	Value any
}

// Statistics are the counts a file states about its content, as the
// program that wrote it counted. A count the file does not state is 0.
type Statistics struct {
	Pages                int
	Paragraphs           int
	Lines                int
	Words                int
	Characters           int // without spaces
	CharactersWithSpaces int
	Tables               int
	Images               int
	Objects              int
	Slides               int
	HiddenSlides         int
	Notes                int
	Sheets               int
	Cells                int
}

// The application kells names as the writer of the files it creates.
const application = "kells"

// newMeta returns the properties of a file created now.
func newMeta() model.Meta {
	now := time.Now().UTC().Truncate(time.Second)
	return model.Meta{Created: now, Modified: now, Revision: 1, Application: application}
}

// propertiesOf returns the properties of m.
func propertiesOf(m *model.Meta) Properties {
	return Properties{
		Title:          m.Title,
		Subject:        m.Subject,
		Author:         m.Author,
		Keywords:       slices.Clone(m.Keywords),
		Description:    m.Description,
		Category:       m.Category,
		Company:        m.Company,
		Manager:        m.Manager,
		Language:       m.Language,
		Created:        m.Created,
		Modified:       m.Modified,
		LastModifiedBy: m.LastModifiedBy,
		Revision:       m.Revision,
		EditingTime:    m.EditingTime,
		Application:    m.Application,
	}
}

// languageTag matches the form of a BCP 47 tag: a language, then subtags.
var languageTag = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

// setProperties replaces the properties of m by p, after checking them.
func setProperties(m *model.Meta, p Properties) error {
	if p.Language != "" && !languageTag.MatchString(p.Language) {
		return fmt.Errorf("kells: language %q is not a BCP 47 tag, such as \"fr-FR\"", p.Language)
	}
	if p.Revision < 0 {
		return fmt.Errorf("kells: negative revision %d", p.Revision)
	}
	if p.EditingTime < 0 {
		return fmt.Errorf("kells: negative editing time %v", p.EditingTime)
	}
	for _, k := range p.Keywords {
		if strings.TrimSpace(k) == "" {
			return fmt.Errorf("kells: empty keyword")
		}
		if strings.ContainsAny(k, ",;") {
			return fmt.Errorf("kells: keyword %q holds a comma or a semicolon, which separate keywords", k)
		}
	}
	m.Title = p.Title
	m.Subject = p.Subject
	m.Author = p.Author
	m.Keywords = slices.Clone(p.Keywords)
	m.Description = p.Description
	m.Category = p.Category
	m.Company = p.Company
	m.Manager = p.Manager
	m.Language = p.Language
	m.Created = p.Created
	m.Modified = p.Modified
	m.LastModifiedBy = p.LastModifiedBy
	m.Revision = p.Revision
	m.EditingTime = p.EditingTime
	m.Application = p.Application
	return nil
}

// customOf returns the custom properties of m.
func customOf(m *model.Meta) []CustomProperty {
	custom := make([]CustomProperty, len(m.Custom))
	for i, p := range m.Custom {
		custom[i] = CustomProperty{Name: p.Name, Value: p.Value}
	}
	return custom
}

// setCustom sets the custom property name of m to value, in its place
// when m has it, at the end otherwise.
func setCustom(m *model.Meta, name string, value any) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("kells: custom property without a name")
	}
	v, err := customValue(value)
	if err != nil {
		return fmt.Errorf("kells: custom property %q: %w", name, err)
	}
	for i := range m.Custom {
		if m.Custom[i].Name == name {
			m.Custom[i].Value = v
			return nil
		}
	}
	m.Custom = append(m.Custom, model.Property{Name: name, Value: v})
	return nil
}

// customValue returns v as one of the types of a custom property value.
func customValue(v any) (any, error) {
	switch v := v.(type) {
	case string, bool, int64:
		return v, nil
	case int:
		return int64(v), nil
	case int8:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case uint:
		return unsigned(uint64(v))
	case uint8:
		return int64(v), nil
	case uint16:
		return int64(v), nil
	case uint32:
		return int64(v), nil
	case uint64:
		return unsigned(v)
	case float32:
		return finite(float64(v))
	case float64:
		return finite(v)
	case time.Time:
		if v.IsZero() {
			return nil, fmt.Errorf("zero time")
		}
		return v.UTC(), nil
	}
	return nil, fmt.Errorf("values of type %T are not supported: use a string, an integer, a float, a bool or a time.Time", v)
}

func unsigned(v uint64) (any, error) {
	if v > math.MaxInt64 {
		return nil, fmt.Errorf("%d is too large", v)
	}
	return int64(v), nil
}

func finite(f float64) (any, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("%v is not a finite number", f)
	}
	return f, nil
}

// deleteCustom removes the custom property name of m.
func deleteCustom(m *model.Meta, name string) error {
	i := slices.IndexFunc(m.Custom, func(p model.Property) bool { return p.Name == name })
	if i < 0 {
		return fmt.Errorf("kells: no custom property %q", name)
	}
	m.Custom = slices.Delete(m.Custom, i, i+1)
	return nil
}

// touch records in m a save by by, now: the date of modification, the
// revision and, when by is not empty, the last author.
func touch(m *model.Meta, by string) {
	m.Modified = time.Now().UTC().Truncate(time.Second)
	m.Revision++
	if by != "" {
		m.LastModifiedBy = by
	}
}

// statisticsOf returns the counts of s.
func statisticsOf(s model.Stats) Statistics {
	return Statistics(s)
}
