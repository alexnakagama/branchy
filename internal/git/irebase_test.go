package git

import (
	"errors"
	"strings"
	"testing"
)

func fakeHash(c byte) string { return strings.Repeat(string(c), 40) }

func fakeScan() RebaseScan {
	return RebaseScan{
		Commits: []Commit{{Hash: fakeHash('a')}, {Hash: fakeHash('b')}, {Hash: fakeHash('c')}},
	}
}

// plan builds steps from "<action><commit letter>" words, e.g. "pa sb dc".
func plan(spec string) []RebaseStep {
	actions := map[byte]RebaseAction{'p': ActionPick, 's': ActionSquash, 'f': ActionFixup, 'd': ActionDrop}
	var out []RebaseStep
	for _, w := range strings.Fields(spec) {
		out = append(out, RebaseStep{Action: actions[w[0]], Commit: Commit{Hash: fakeHash(w[1])}})
	}
	return out
}

func TestRebaseValidate(t *testing.T) {
	tests := []struct {
		name, plan, want string
		first            int
	}{
		{"reorder", "pa pc pb", "", 1},
		{"squash rewrites its target", "pa pb sc", "", 1},
		{"fixup", "pa fb pc", "", 0},
		{"drop", "pa pb dc", "", 2},
		{"drop then squash", "pa db sc", "", 0},
		{"drop then fixup later", "pa pb dc", "", 2},
		{"leading squash", "sa pb pc", "nothing before it", 0},
		{"fixup after only drops", "da fb pc", "nothing before it", 0},
		{"all dropped", "da db dc", "every commit is dropped", 0},
		{"unchanged", "pa pb pc", "nothing to change", -1},
		{"missing commit", "pa pb", "the plan has 2", 2},
		{"duplicate", "pa pa pc", "doesn't match", 1},
		{"foreign", "pa pb pd", "doesn't match", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, steps := fakeScan(), plan(tt.plan)
			err := s.Validate(steps)
			if (tt.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tt.want)) {
				t.Fatalf("Validate = %v, want %q", err, tt.want)
			}
			if tt.want == "" || tt.first == -1 {
				if got := s.FirstChanged(steps); got != tt.first {
					t.Errorf("FirstChanged = %d, want %d", got, tt.first)
				}
			}
		})
	}
	if err := fakeScan().Validate(plan("pa pb pc")); !errors.Is(err, ErrNothingToChange) {
		t.Errorf("unchanged: %v", err)
	}
}

func TestRebaseValidateMessages(t *testing.T) {
	s := fakeScan()
	reword := plan("pa pb pc")
	reword[1].Message = "new"
	if err := s.Validate(reword); err != nil || s.FirstChanged(reword) != 1 {
		t.Errorf("reword: %v, first %d", err, s.FirstChanged(reword))
	}
	for _, bad := range []string{" \n ", "a\x00b"} {
		reword[1].Message = bad
		if s.Validate(reword) == nil {
			t.Errorf("message %q accepted", bad)
		}
	}
	squash := plan("pa sb pc")
	squash[1].Message = "new"
	if s.Validate(squash) == nil {
		t.Error("a reworded squash was accepted")
	}

}

func TestChooseCommentChar(t *testing.T) {
	tests := []struct {
		prefix, want string
		messages     []string
	}{
		{"#", "", []string{"fix # 1", "  # indented"}},
		{"#", ";", []string{"#1 fix"}},
		{"#", "%", []string{"a\n# b", "\n; c"}},
		{"", ";", []string{"anything"}},
		{"//", "", []string{"# heading"}},
	}
	for _, tt := range tests {
		if got, err := chooseCommentChar(tt.prefix, tt.messages); err != nil || got != tt.want {
			t.Errorf("chooseCommentChar(%q, %q) = %q, %v; want %q", tt.prefix, tt.messages, got, err, tt.want)
		}
	}
	if _, err := chooseCommentChar("#", []string{"#\n;\n%\n|\n~\n^\n\x01"}); err == nil {
		t.Error("want an error when every stand-in is used")
	}
}

func TestParseCommentPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "#",
		"core.commentchar\n;\x00": ";",
		"core.commentchar\n;\x00core.commentstring\n//\x00": "//",
		"core.commentchar\nauto\x00":                        "",
	} {
		if got := parseCommentPrefix(in); got != want {
			t.Errorf("parseCommentPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTodoText(t *testing.T) {
	a, b, c := fakeHash('a'), fakeHash('b'), fakeHash('c')
	start := `exec test "$(cat "$(git rev-parse --git-path rebase-merge/orig-head)")" = ` + c + ` && ` +
		`test "$(cat "$(git rev-parse --git-path rebase-merge/head-name)")" = 'refs/heads/it'\''s;$(x)' || ` +
		"{ echo 'branchy: the branch changed as the rebase started, abort it (X)' >&2; false; }\n"
	todo := func(dir string, steps []RebaseStep) string { return todoText(dir, c, "it's;$(x)", steps) }

	if got, want := todo("/r", plan("pc fa db")), start+"exec git rev-parse --verify HEAD >'/r/head-0'\n"+
		"pick "+c+"\n"+
		`exec before=$(cat '/r/head-0') && test "$(git rev-parse HEAD)" != "$before" || `+
		"{ echo 'branchy: the commit to squash into was dropped, abort the rebase (X)' >&2; false; }\n"+
		"fixup "+a+"\ndrop "+b+"\n"; got != want {
		t.Errorf("squash todo:\n%s\nwant:\n%s", got, want)
	}

	if got, want := todo("/r", plan("pb pa dc")), start+"pick "+b+"\npick "+a+"\ndrop "+c+"\n"; got != want {
		t.Errorf("reorder todo:\n%s", got)
	}

	reword := plan("pa pb pc")
	reword[1].Message = "$(touch pwned)\nexec false"
	got := todo("/it's/dir", reword)
	amend := `exec test -e '/it'\''s/dir/done-1' || { before=$(cat '/it'\''s/dir/head-1') && { test "$(git rev-parse HEAD)" = "$before" || ` +
		`git commit --quiet --amend --only --allow-empty --cleanup=whitespace -F '/it'\''s/dir/message-1'; } && : >'/it'\''s/dir/done-1'; }` + "\n"
	want := start + "pick " + a + "\n" +
		`exec git rev-parse --verify HEAD >'/it'\''s/dir/head-1'` + "\n" +
		"pick " + b + "\n" + amend + amend +
		"pick " + c + "\n"
	if got != want {
		t.Errorf("reword todo:\n%s\nwant:\n%s", got, want)
	}
}
