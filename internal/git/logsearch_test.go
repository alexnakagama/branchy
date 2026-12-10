package git

import (
	"context"
	"slices"
	"testing"
)

func TestSearchLog(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "alpha\n", "add alpha")
	commit(t, r, "dir/with space.txt", "beta --all\n", "add beta")
	g(t, r, "commit", "-q", "--allow-empty", "--author=Zed <zed@example.com>", "-m", "empty by zed")
	g(t, r, "commit", "-q", "--allow-empty", "--author=Zed <zed@example.com>", "-m", "second ALPHA note")
	g(t, r, "switch", "-q", "-c", "side")
	commit(t, r, "side.txt", "gamma\n", "only on side")
	g(t, r, "switch", "-q", "main")

	tests := []struct {
		name string
		q    LogQuery
		all  bool
		want []string
	}{
		{"text ignores case", LogQuery{Text: "alpha"}, false, []string{"second ALPHA note", "add alpha"}},
		{"author", LogQuery{Author: "zed"}, false, []string{"second ALPHA note", "empty by zed"}},
		{"pickaxe", LogQuery{Pickaxe: "beta"}, false, []string{"add beta"}},
		{"regex", LogQuery{Regex: "^al.ha$"}, false, []string{"add alpha"}},
		{"path with spaces", LogQuery{Path: "dir/with space.txt"}, false, []string{"add beta"}},
		{"author and text", LogQuery{Author: "zed", Text: "alpha"}, false, []string{"second ALPHA note"}},
		{"author and pickaxe", LogQuery{Author: "zed", Pickaxe: "alpha"}, false, nil},
		{"text and pickaxe", LogQuery{Text: "add", Pickaxe: "beta"}, false, []string{"add beta"}},
		{"value like an option", LogQuery{Pickaxe: "--all"}, false, []string{"add beta"}},
		{"path like an option", LogQuery{Path: "--all"}, false, nil},
		{"HEAD only", LogQuery{Text: "side"}, false, nil},
		{"all branches", LogQuery{Text: "side"}, true, []string{"only on side"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := r.SearchLog(context.Background(), tt.q, tt.all, 50)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, row := range rows {
				if row.Graph != "" || !row.IsCommit {
					t.Errorf("row is not a bare commit: %+v", row)
				}
				got = append(got, row.Commit.Subject)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSearchLogEmpty(t *testing.T) {
	r := newRepo(t)
	if _, err := r.SearchLog(context.Background(), LogQuery{}, false, 50); err == nil {
		t.Error("empty query: want an error")
	}
	rows, err := r.SearchLog(context.Background(), LogQuery{Text: "x"}, false, 50)
	if err != nil || rows != nil {
		t.Errorf("unborn HEAD: got %v, %v", rows, err)
	}
}
