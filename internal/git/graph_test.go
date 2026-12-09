package git

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// graphLine builds a commit line as ListGraph's format prints it.
func graphLine(graph, hash, author, refs, subject, parents string) string {
	return graph + "\x00" + strings.Join([]string{hash, hash[:4], author, "1700000000", refs, subject, parents}, "\x00") + "\x00\n"
}

func TestParseGraph(t *testing.T) {
	h := func(c string) string { return strings.Repeat(c, 40) }
	shape := func(rows []GraphRow) []string {
		var out []string
		for _, r := range rows {
			s := r.Graph
			if r.IsCommit {
				s += " " + r.Commit.Subject
			}
			out = append(out, s)
		}
		return out
	}
	for _, tc := range []struct {
		name, in string
		want     []string
	}{
		{"empty", "", nil},
		{"linear", graphLine("* ", h("a"), "Ada", "", "two", h("b")) + graphLine("* ", h("b"), "Ada", "", "one", ""),
			[]string{"* two", "* one"}},
		{"merge", graphLine("*   ", h("a"), "Ada", "", "merge", h("b")+" "+h("c")) + "|\\  \n" +
			graphLine("| * ", h("b"), "Ada", "", "side", h("d")) + graphLine("* | ", h("c"), "Ada", "", "main", h("d")) +
			"|/  \n" + graphLine("* ", h("d"), "Ada", "", "base", ""),
			[]string{"* merge", `|\`, "| * side", "* | main", "|/", "* base"}},
		{"octopus and crossing", graphLine("*-.   ", h("a"), "Ada", "", "octopus", h("b")+" "+h("c")+" "+h("d")) + "|\\ \\  \n" + "| | |/  \n" +
			graphLine("| |/  ", h("b"), "Ada", "", "side", h("d")),
			[]string{"*-. octopus", `|\ \`, "| | |/", "| |/ side"}},
	} {
		rows, err := parseGraph(tc.in)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := shape(rows); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}

	// Separators other than NUL are text, whoever typed them.
	rows, err := parseGraph(graphLine("* ", h("a"), "A\x1fB, C", "", "x\x1fy\x1e", ""))
	if err != nil || len(rows) != 1 {
		t.Fatalf("%v %v", rows, err)
	}
	c := rows[0].Commit
	if c.Hash != h("a") || c.Short != "aaaa" || c.Author != "A\x1fB, C" || c.Subject != "x\x1fy\x1e" || c.Date.Unix() != 1700000000 {
		t.Errorf("%+v", c)
	}

	// Parents are counted from %P: none for a root, two or more for a merge.
	rows, err = parseGraph(graphLine("* ", h("a"), "Ada", "", "m", h("b")+" "+h("c")) + graphLine("* ", h("b"), "Ada", "", "r", ""))
	if err != nil || len(rows) != 2 || rows[0].Parents != 2 || rows[1].Parents != 0 {
		t.Errorf("parents: %+v %v", rows, err)
	}

	good := graphLine("* ", h("a"), "Ada", "", "s", h("b"))
	for name, bad := range map[string]string{
		"truncated":   good[:len(good)-4],
		"extra field": strings.TrimSuffix(good, "\n") + "x\x00\n",
		"bad hash":    "* \x00--all\x00abcd\x00a\x001\x00\x00s\x00\x00\n",
		"bad short":   "* \x00" + h("a") + "\x00-x\x00a\x001\x00\x00s\x00\x00\n",
		"bad date":    "* \x00" + h("a") + "\x00abcd\x00a\x00soon\x00\x00s\x00\x00\n",
	} {
		if _, err := parseGraph(bad); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestParseDecor(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []Ref
	}{
		{"", nil},
		{"HEAD -> refs/heads/main", []Ref{{"main", RefHead}}},
		{"HEAD", []Ref{{"HEAD", RefHead}}},
		{"HEAD -> refs/heads/main, tag: refs/tags/v1.0, refs/remotes/origin/main, refs/remotes/origin/HEAD, refs/heads/a,b, refs/heads/origin/x",
			[]Ref{{"main", RefHead}, {"a,b", RefLocal}, {"origin/x", RefLocal}, {"origin/main", RefRemote}, {"v1.0", RefTag}}},
		{"refs/stash, refs/notes/commits, grafted, replaced", nil},
	} {
		if got := parseDecor(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestListGraph(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	if rows, err := r.ListGraph(ctx, true, 0); err != nil || len(rows) != 0 {
		t.Fatalf("empty repo: %v %v", rows, err)
	}
	commit(t, r, "a.txt", "1", "base")
	g(t, r, "switch", "-q", "-c", "side")
	commit(t, r, "b.txt", "2", "on side")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "c.txt", "3", "on main")
	g(t, r, "merge", "-q", "--no-ff", "-m", "merged", "side")
	g(t, r, "tag", "v1.0")
	addRemote(t, r)
	g(t, r, "push", "-q", "origin", "main")
	g(t, r, "switch", "-q", "-c", "elsewhere")
	commit(t, r, "d.txt", "4", "only elsewhere")
	g(t, r, "switch", "-q", "main")
	write(t, r, "a.txt", "dirty")
	g(t, r, "stash", "push", "-q")
	g(t, r, "notes", "add", "-m", "a note")
	// Config must not change what is parsed.
	g(t, r, "config", "log.decorate", "short")
	g(t, r, "config", "log.showSignature", "true")
	g(t, r, "config", "log.excludeDecoration", "refs/tags/*")
	// Refs that git tools write, holding commits no branch or tag has.
	for _, ref := range []string{"refs/prefetch/x", "refs/original/x"} {
		hidden := strings.TrimSpace(g(t, r, "commit-tree", "-m", "hidden", "HEAD^{tree}"))
		g(t, r, "update-ref", ref, hidden)
	}

	subjects := func(rows []GraphRow) (out []string, connectors int) {
		for _, row := range rows {
			if !row.IsCommit {
				connectors++
				continue
			}
			out = append(out, row.Commit.Subject)
		}
		return out, connectors
	}

	rows, err := r.ListGraph(ctx, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, connectors := subjects(rows)
	if len(got) != 4 || connectors == 0 || slices.Contains(got, "only elsewhere") {
		t.Errorf("HEAD scope: %q, %d connector rows", got, connectors)
	}
	want := []Ref{{"main", RefHead}, {"origin/main", RefRemote}, {"v1.0", RefTag}}
	if !slices.Equal(rows[0].Refs, want) {
		t.Errorf("tip refs: %+v, want %+v", rows[0].Refs, want)
	}

	rows, err = r.ListGraph(ctx, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := subjects(rows); len(got) != 5 || !slices.Contains(got, "only elsewhere") {
		t.Errorf("all scope must add the other branch and no other refs: %q", got)
	}

	if rows, err = r.ListGraph(ctx, false, 2); err != nil {
		t.Fatal(err)
	}
	if got, _ := subjects(rows); len(got) != 2 {
		t.Errorf("limit counts commits: %q", got)
	}

	// A detached HEAD that no ref holds is still listed with everything.
	g(t, r, "switch", "-q", "--detach")
	commit(t, r, "e.txt", "5", "detached")
	if rows, err = r.ListGraph(ctx, true, 0); err != nil {
		t.Fatal(err)
	}
	if got, _ := subjects(rows); !slices.Contains(got, "detached") {
		t.Errorf("all scope without the detached HEAD: %q", got)
	}

	// An unborn branch has no history of its own, but the others have.
	g(t, r, "switch", "-q", "--orphan", "unborn")
	if rows, err = r.ListGraph(ctx, false, 0); err != nil || len(rows) != 0 {
		t.Errorf("unborn HEAD: %v %v", rows, err)
	}
	if rows, err = r.ListGraph(ctx, true, 0); err != nil || len(rows) == 0 {
		t.Errorf("unborn HEAD, all: %v %v", rows, err)
	}
}

// A commit with a broken author line must not take the listing down.
func TestListGraphBrokenAuthor(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	tree := strings.TrimSpace(g(t, r, "rev-parse", "HEAD^{tree}"))
	raw := "tree " + tree + "\nauthor broken\ncommitter a <a@b> 1700000000 +0000\n\nbad\n"
	res, err := r.Run(context.Background(), []byte(raw), "hash-object", "-t", "commit", "-w", "--stdin", "--literally")
	if err != nil {
		t.Fatal(err)
	}
	g(t, r, "update-ref", "refs/heads/main", strings.TrimSpace(res.Stdout))
	rows, err := r.ListGraph(context.Background(), false, 0)
	if err != nil || len(rows) != 1 || rows[0].Commit.Subject != "bad" || !rows[0].Commit.Date.IsZero() {
		t.Fatalf("%+v %v", rows, err)
	}
}
