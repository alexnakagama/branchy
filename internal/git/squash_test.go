package git

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseCherry(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	got, err := parseCherry("- " + a + "\n+ " + b + "\n")
	want := []cherryLine{{false, a}, {true, b}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := parseCherry(""); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
	for _, bad := range []string{"* " + a + "\n", "-" + a + "\n", "- zz\n"} {
		if _, err := parseCherry(bad); err == nil {
			t.Errorf("%q must be an error", bad)
		}
	}
}

func TestParsePatchIDs(t *testing.T) {
	id, c := strings.Repeat("1", 40), strings.Repeat("2", 40)
	got, err := parsePatchIDs(id + " " + c + "\n" + id + " " + strings.Repeat("0", 40) + "\n")
	if err != nil || len(got) != 2 || got[0] != (patchID{id, c}) {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := parsePatchIDs(""); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
	if _, err := parsePatchIDs(id + "\n"); err == nil {
		t.Error("a line without a commit must be an error")
	}
}
