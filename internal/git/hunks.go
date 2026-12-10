package git

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Hunk is one `@@` block of a unified diff.
type Hunk struct {
	OldStart, OldLines int
	NewStart, NewLines int
	// Lines are the hunk's lines exactly as git printed them, the `@@` line
	// first, without line terminators. A `\ No newline at end of file` marker
	// stays attached to the line it follows.
	Lines []string
	// Start is the index of the `@@` line in the diff text.
	Start int
}

// Patch is the parsed unified diff of one file.
type Patch struct {
	// Header holds the lines before the first hunk (`diff --git`, `index`,
	// `---`, `+++`).
	Header []string
	Hunks  []Hunk
	// Plain is true for an ordinary modification of a regular file, the only
	// kind hunk actions accept. It is false for binary, new, deleted, renamed,
	// copied, mode-changed, symlink and submodule diffs, and for anything this
	// parser does not understand.
	Plain bool
	// Reason says why Plain is false.
	Reason string
}

// ErrHunkRejected wraps the failure of `git apply` for a hunk. Because apply is
// atomic, nothing was changed.
var ErrHunkRejected = errors.New("hunk not applied (the file may have changed since the diff was read)")

// ErrNoLinesSelected is returned for a line selection with no `+` or `-` line.
var ErrNoLinesSelected = errors.New("no changed lines selected")

var hunkHeaderRe = regexp.MustCompile(`^@@ -(\d{1,9})(?:,(\d{1,9}))? \+(\d{1,9})(?:,(\d{1,9}))? @@`)

// ParsePatch parses the diff of a single file. It never returns nil and never
// edits a line. Anything unexpected makes the result non-plain, which refuses
// every hunk action.
func ParsePatch(diff string) *Patch {
	p := &Patch{}
	if diff == "" {
		return p.refuse("no textual changes")
	}
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	i := 0
	for i < len(lines) && !strings.HasPrefix(lines[i], "@@") {
		p.Header = append(p.Header, lines[i])
		i++
	}
	if reason := checkHeader(p.Header); reason != "" {
		return p.refuse(reason)
	}
	if i == len(lines) {
		return p.refuse("no hunks")
	}
	for i < len(lines) {
		h, next, reason := parseHunk(lines, i)
		if reason != "" {
			return p.refuse(reason)
		}
		p.Hunks = append(p.Hunks, h)
		i = next
	}
	p.Plain = true
	return p
}

func (p *Patch) refuse(reason string) *Patch {
	p.Plain, p.Reason, p.Hunks = false, reason, nil
	return p
}

// checkHeader accepts only `diff --git`, an optional `index` line for a
// regular file, then `---` and `+++`; every other form is named in the reason.
func checkHeader(h []string) string {
	if len(h) == 0 || !strings.HasPrefix(h[0], "diff --git ") {
		return "unrecognized diff"
	}
	seenIndex, seenOld, seenNew := false, false, false
	for _, l := range h[1:] {
		switch {
		case strings.HasPrefix(l, "new file mode"):
			return "new file"
		case strings.HasPrefix(l, "deleted file mode"):
			return "deleted file"
		case strings.HasPrefix(l, "old mode"), strings.HasPrefix(l, "new mode"):
			return "mode change"
		case strings.HasPrefix(l, "rename "), strings.HasPrefix(l, "copy "),
			strings.HasPrefix(l, "similarity "), strings.HasPrefix(l, "dissimilarity "):
			return "rename or copy"
		case strings.HasPrefix(l, "Binary files"), strings.HasPrefix(l, "GIT binary patch"):
			return "binary file"
		case strings.HasPrefix(l, "index ") && !seenIndex && !seenOld:
			seenIndex = true
			// "index <old>..<new> <mode>": the mode is present when it did not
			// change. Symlinks (120000) and submodules (160000) are not plain.
			if f := strings.Fields(l); len(f) == 3 && f[2] != "100644" && f[2] != "100755" {
				return "not a regular file"
			}
		case strings.HasPrefix(l, "--- ") && !seenOld:
			if l == "--- /dev/null" {
				return "new file"
			}
			seenOld = true
		case strings.HasPrefix(l, "+++ ") && seenOld && !seenNew:
			if l == "+++ /dev/null" {
				return "deleted file"
			}
			seenNew = true
		default:
			return "unsupported diff header"
		}
	}
	if !seenOld || !seenNew {
		return "unrecognized diff"
	}
	return ""
}

// parseHunk reads the hunk starting at lines[i]. The line counts in the `@@`
// header decide where it ends, so a content line that looks like `--- x` or
// `diff --git` can never be mistaken for structure.
func parseHunk(lines []string, i int) (h Hunk, next int, reason string) {
	m := hunkHeaderRe.FindStringSubmatch(lines[i])
	if m == nil {
		return h, 0, "malformed hunk header"
	}
	num := func(s string, def int) int {
		if s == "" {
			return def
		}
		n, _ := strconv.Atoi(s) // at most 9 digits, checked by the regexp
		return n
	}
	h = Hunk{OldStart: num(m[1], 0), OldLines: num(m[2], 1), NewStart: num(m[3], 0), NewLines: num(m[4], 1), Start: i}
	oldN, newN := 0, 0
	j := i + 1
	for oldN < h.OldLines || newN < h.NewLines {
		if j >= len(lines) {
			return h, 0, "truncated hunk"
		}
		l := lines[j]
		switch {
		case l == "" || l[0] == ' ': // an empty line is a blank context line
			oldN++
			newN++
		case l[0] == '-':
			oldN++
		case l[0] == '+':
			newN++
		case l[0] == '\\':
		default:
			return h, 0, "malformed hunk"
		}
		if oldN > h.OldLines || newN > h.NewLines {
			return h, 0, "malformed hunk"
		}
		j++
	}
	for j < len(lines) && strings.HasPrefix(lines[j], `\`) {
		j++
	}
	if j < len(lines) && !strings.HasPrefix(lines[j], "@@") {
		return h, 0, "unexpected content after a hunk"
	}
	h.Lines = append([]string(nil), lines[i:j]...)
	return h, j, ""
}

// One returns the patch for hunk i alone: the file header plus that hunk, every
// line newline-terminated. It returns "" when i is out of range.
func (p *Patch) One(i int) string {
	if p == nil || i < 0 || i >= len(p.Hunks) {
		return ""
	}
	var sb strings.Builder
	for _, l := range p.Header {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	for _, l := range p.Hunks[i].Lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// Lines returns the patch for part of hunk i: the changed lines at indexes
// lo..hi (inclusive) of Hunks[i].Lines, where index 0 is the `@@` line. reverse
// says the patch will be applied with --reverse, which decides what happens to
// the changed lines left out: the side being applied to must still match, so
// forward an unselected `-` becomes context and an unselected `+` is dropped,
// and in reverse it is the other way round. The `@@` counts are recomputed.
func (p *Patch) Lines(i, lo, hi int, reverse bool) (string, error) {
	if err := p.checkHunk(i); err != nil {
		return "", err
	}
	h := p.Hunks[i]
	if lo < 1 || hi >= len(h.Lines) || lo > hi {
		return "", fmt.Errorf("lines %d-%d are out of range (the hunk has %d)", lo, hi, len(h.Lines)-1)
	}

	// A kept line, with whether a "no newline" marker followed it.
	type line struct {
		text   string
		marker string
	}
	var body []line
	changed, kept := false, false
	for j := 1; j < len(h.Lines); j++ {
		l := h.Lines[j]
		var op byte = ' '
		if l != "" {
			op = l[0]
		}
		switch op {
		case '\\': // belongs to the line before it, and goes where that line goes
			if kept {
				body[len(body)-1].marker = l
			}
			continue
		case '+', '-':
			switch {
			case j >= lo && j <= hi:
				changed = true
			case (op == '+') == reverse:
				l = " " + l[1:]
			default:
				kept = false
				continue
			}
		}
		kept = true
		body = append(body, line{text: l})
	}
	if !changed {
		return "", ErrNoLinesSelected
	}

	// A line without a newline must be the last one on each side it is on.
	// Otherwise git would glue the following line onto it.
	var out []string
	oldN, newN := 0, 0
	oldAfter, newAfter := make([]bool, len(body)), make([]bool, len(body))
	for j := len(body) - 1; j >= 0; j-- {
		oldAfter[j], newAfter[j] = oldN > 0, newN > 0
		if !strings.HasPrefix(body[j].text, "+") {
			oldN++
		}
		if !strings.HasPrefix(body[j].text, "-") {
			newN++
		}
	}
	for j, l := range body {
		switch {
		case l.marker == "":
			out = append(out, l.text)
		case strings.HasPrefix(l.text, "-") && oldAfter[j],
			strings.HasPrefix(l.text, "+") && newAfter[j]:
			out = append(out, l.text) // the line gains a newline
		case !strings.HasPrefix(l.text, "-") && !strings.HasPrefix(l.text, "+") && newAfter[j]:
			// context that gains a newline on the new side only
			text := strings.TrimPrefix(l.text, " ")
			out = append(out, "-"+text, l.marker, "+"+text)
		default:
			out = append(out, l.text, l.marker)
		}
	}

	var sb strings.Builder
	for _, l := range p.Header {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	section := h.Lines[0][len(hunkHeaderRe.FindString(h.Lines[0])):]
	fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@%s\n", h.OldStart, oldN, h.NewStart, newN, section)
	for _, l := range out {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	return sb.String(), nil
}

// checkHunk refuses a patch or hunk index that no hunk action can use.
func (p *Patch) checkHunk(i int) error {
	switch {
	case p == nil:
		return errors.New("no diff loaded")
	case !p.Plain:
		return fmt.Errorf("hunk actions are not available for this change (%s); use the whole-file keys", p.Reason)
	case i < 0 || i >= len(p.Hunks):
		return fmt.Errorf("hunk %d is out of range (the diff has %d)", i+1, len(p.Hunks))
	}
	return nil
}

// StageHunk stages hunk i of a work-tree diff (`apply --cached`). `apply
// --cached` only looks at the index, so a hunk the user has since edited away
// in the work tree would still go in. A side-effect-free `apply --reverse
// --check` first requires the hunk to still be present in the work tree.
func (r Runner) StageHunk(ctx context.Context, p *Patch, i int) error {
	if err := p.checkHunk(i); err != nil {
		return err
	}
	if err := r.apply(ctx, p.One(i), "--reverse", "--check"); err != nil {
		return err
	}
	return r.apply(ctx, p.One(i), "--cached")
}

// UnstageHunk removes hunk i of a staged diff from the index, keeping the work
// tree (`apply --cached --reverse`).
func (r Runner) UnstageHunk(ctx context.Context, p *Patch, i int) error {
	if err := p.checkHunk(i); err != nil {
		return err
	}
	return r.apply(ctx, p.One(i), "--cached", "--reverse")
}

// DiscardHunk reverts hunk i of a work-tree diff in the work tree
// (`apply --reverse`). The caller must confirm first.
func (r Runner) DiscardHunk(ctx context.Context, p *Patch, i int) error {
	if err := p.checkHunk(i); err != nil {
		return err
	}
	return r.apply(ctx, p.One(i), "--reverse")
}

// StageLines is StageHunk for lines lo..hi of hunk i (see Patch.Lines). The
// precheck uses the reverse form of the selection, the one that matches the
// work tree.
func (r Runner) StageLines(ctx context.Context, p *Patch, i, lo, hi int) error {
	check, err := p.Lines(i, lo, hi, true)
	if err != nil {
		return err
	}
	patch, err := p.Lines(i, lo, hi, false)
	if err != nil {
		return err
	}
	if err := r.apply(ctx, check, "--reverse", "--check"); err != nil {
		return err
	}
	return r.apply(ctx, patch, "--cached")
}

// UnstageLines is UnstageHunk for lines lo..hi of hunk i.
func (r Runner) UnstageLines(ctx context.Context, p *Patch, i, lo, hi int) error {
	patch, err := p.Lines(i, lo, hi, true)
	if err != nil {
		return err
	}
	return r.apply(ctx, patch, "--cached", "--reverse")
}

// DiscardLines is DiscardHunk for lines lo..hi of hunk i. The caller must
// confirm first.
func (r Runner) DiscardLines(ctx context.Context, p *Patch, i, lo, hi int) error {
	patch, err := p.Lines(i, lo, hi, true)
	if err != nil {
		return err
	}
	return r.apply(ctx, patch, "--reverse")
}

// apply feeds a patch cut from git's own diff back to `git apply`. It is
// atomic: if the file changed since the diff was read the patch is rejected and
// the index and work tree stay as they were. It never uses --3way, --recount or
// fuzz.
func (r Runner) apply(ctx context.Context, patch string, mode ...string) error {
	args := append([]string{"apply"}, mode...)
	args = append(args, "--whitespace=nowarn", "-")
	if _, err := r.Run(ctx, []byte(patch), args...); err != nil {
		if ctx.Err() != nil {
			return err
		}
		return fmt.Errorf("%w: %w", ErrHunkRejected, err)
	}
	return nil
}
