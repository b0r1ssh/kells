package opc

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// TestPropertiesRoundTrip checks that the property parts read back what
// they write, keywords split again.
func TestPropertiesRoundTrip(t *testing.T) {
	t.Parallel()

	m := model.Meta{
		Title:          "Q3 report",
		Subject:        "Sales",
		Author:         "Boris",
		Keywords:       []string{"sales", "2026", "été"},
		Description:    "Quarterly figures",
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
		Custom:         []model.Property{{Name: "Client", Value: "ACME & Co"}, {Name: "Budget", Value: int64(12000)}},
	}
	parts, rels := Properties(&m)
	var b bytes.Buffer
	if err := Write(&b, append(parts, RelsPart("", rels))); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadProperties(zr)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, m) {
		t.Errorf("read\n%+v\nwant\n%+v", got, m)
	}
}
