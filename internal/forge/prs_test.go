package forge

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParsePRs(t *testing.T) {
	got, err := parsePRs(fixture(t, "prs.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]PR{
		"feat/mixed": {Number: 12, Title: "mixed checks", State: Open, Review: "APPROVED", Checks: Fail},
		"feat/draft": {Number: 11, Title: "draft", State: Open, Draft: true, Checks: Pending},
		"feat/green": {Number: 10, Title: "green", State: Merged, Checks: Pass},
		"feat/dup":   {Number: 5, Title: "older open", State: Open, Checks: None},
		"feat/twice": {Number: 4, Title: "new", State: Closed, Checks: None},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d branches, want %d", len(got), len(want))
	}
	for branch, w := range want {
		g := got[branch]
		if g.Branch != branch || g.URL == "" {
			t.Errorf("%s: branch/url = %q %q", branch, g.Branch, g.URL)
		}
		g.Branch, g.URL = "", ""
		if g != w {
			t.Errorf("%s = %+v, want %+v", branch, g, w)
		}
	}

	if got, err := parsePRs(fixture(t, "empty.json")); err != nil || len(got) != 0 {
		t.Errorf("empty = %v, %v", got, err)
	}
	for name, bad := range map[string]string{
		"not json":      "nope",
		"unknown state": `[{"number":1,"state":"WAT"}]`,
	} {
		if _, err := parsePRs([]byte(bad)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestListPRs(t *testing.T) {
	path, err := filepath.Abs("testdata/prs.json")
	if err != nil {
		t.Fatal(err)
	}
	stubGH(t, `[ "$1 $2 $3 $4" = "pr list --state all" ] || exit 1
cat '`+path+`'`)
	got, err := Client{Dir: t.TempDir()}.ListPRs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got["feat/mixed"].Number != 12 {
		t.Errorf("got %+v", got)
	}
}
