package model

import (
	"reflect"
	"testing"
)

func TestSplitKeywords(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{" ; , ", nil},
		{"sales", []string{"sales"}},
		{"sales; 2026, été ;", []string{"sales", "2026", "été"}},
		{"two words, one", []string{"two words", "one"}},
	} {
		if got := SplitKeywords(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q split as %q, want %q", tt.in, got, tt.want)
		}
	}
}
