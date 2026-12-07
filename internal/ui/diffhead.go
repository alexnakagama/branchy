package ui

import (
	"strconv"
	"strings"

	"github.com/alexnakagama/branchy/internal/git"
)

// The header of one file in a diff: the lines git prints before the hunks,
// collapsed into a single bar.

// fileHead is what the bar says about a file.
type fileHead struct {
	file           git.ChangedFile
	added, deleted int
	// note says what the collapsed lines would otherwise hide: a mode change,
	// a symlink, a submodule or an executable.
	note string
	// partial is set when the display cap cut the file off, so the counts are
	// only a lower bound.
	partial bool
}

// nameEnd is the tab git puts after a `---` or `+++` name that holds a space,
// as sanitizeBlock expands it.
const nameEnd = "    "

// headerPrefixes are the lines that can follow `diff --git`.
var headerPrefixes = []string{
	"index ", "old mode ", "new mode ", "new file mode ", "deleted file mode ",
	"similarity index ", "dissimilarity index ", "rename from ", "rename to ",
	"copy from ", "copy to ", "--- ", "+++ ", "Binary files ",
}

// fileHeader reads the header starting at the `diff --git` line i, maps all of
// it to the row bar and returns the index of the first line after it.
func (r *diffRenderer) fileHeader(i, bar int) (h fileHead, next int) {
	f := &h.file
	f.Status = "M"
	names := strings.TrimPrefix(r.src[i], "diff --git ")
	var oldName, newName, oldMode string
	r.rowOf[i] = bar
	for i++; i < len(r.src) && hasPrefix(r.src[i], headerPrefixes...); i++ {
		r.rowOf[i] = bar
		l := r.src[i]
		value := func(prefix string) (string, bool) { return strings.CutPrefix(l, prefix) }
		if v, ok := value("new file mode "); ok {
			f.Status, h.note = "A", modeNote(v)
		} else if v, ok := value("deleted file mode "); ok {
			f.Status, h.note = "D", modeNote(v)
		} else if v, ok := value("old mode "); ok {
			oldMode = v
		} else if v, ok := value("new mode "); ok {
			h.note = modeChange(oldMode, v)
		} else if v, ok := value("rename from "); ok {
			f.Status, f.OldPath = "R", diffPath(v, "")
		} else if v, ok := value("rename to "); ok {
			f.Path = diffPath(v, "")
		} else if v, ok := value("copy from "); ok {
			f.Status, f.OldPath = "C", diffPath(v, "")
		} else if v, ok := value("copy to "); ok {
			f.Path = diffPath(v, "")
		} else if v, ok := value("--- "); ok {
			oldName = diffPath(strings.TrimSuffix(v, nameEnd), "a/")
		} else if v, ok := value("+++ "); ok {
			newName = diffPath(strings.TrimSuffix(v, nameEnd), "b/")
		} else if v, ok := value("index "); ok {
			if _, mode, ok := strings.Cut(v, " "); ok && h.note == "" && mode != "100755" {
				h.note = modeNote(mode)
			}
		} else if strings.HasPrefix(l, "Binary files ") {
			f.Binary = true
		}
	}
	switch {
	case f.Path != "": // a rename or copy
	case newName != "" && newName != "/dev/null":
		f.Path = newName
	case oldName != "" && oldName != "/dev/null":
		f.Path = oldName
	default: // binary, empty or mode-only: only `diff --git` names it
		f.Path = gitLinePath(names)
	}
	return h, i
}

// modeNote names the file modes worth pointing out.
func modeNote(mode string) string {
	switch mode {
	case "100755":
		return "executable"
	case "120000":
		return "symlink"
	case "160000":
		return "submodule"
	}
	return ""
}

// modeChange says what a change of mode means, briefly enough for a narrow bar.
func modeChange(from, to string) string {
	switch {
	case from == "100644" && to == "100755":
		return "now executable"
	case from == "100755" && to == "100644":
		return "not executable"
	}
	return "mode " + from + "→" + to
}

// diffPath reads a path as git prints it in a header, C-quoted when it holds
// unusual bytes. Unquoting can bring back control characters, so it sanitizes
// again.
func diffPath(s, prefix string) string {
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			s = u
		}
	}
	return sanitize(strings.TrimPrefix(s, prefix))
}

// gitLinePath takes the path out of "a/P b/P", the rest of a `diff --git`
// line for a file that was not renamed.
func gitLinePath(s string) string {
	if strings.HasPrefix(s, `"`) {
		if q, err := strconv.QuotedPrefix(s); err == nil {
			return diffPath(q, "a/")
		}
	}
	if n := (len(s) - len("a/ b/")) / 2; n > 0 && len(s) == 2*n+len("a/ b/") && s[2+n:2+n+3] == " b/" {
		return sanitize(s[2 : 2+n])
	}
	return sanitize(s)
}

// parseHunkHeader reads "@@ -a[,b] +c[,d] @@". Combined diffs ("@@@") and
// anything else are not hunk headers.
func parseHunkHeader(l string) (oldN, oldLen, newN, newLen int, ok bool) {
	rest, found := strings.CutPrefix(l, "@@ -")
	if !found {
		return
	}
	ranges, _, found := strings.Cut(rest, " @@")
	if !found {
		return
	}
	o, n, found := strings.Cut(ranges, " +")
	if !found {
		return
	}
	oldN, oldLen, ok = parseRange(o)
	if !ok {
		return
	}
	newN, newLen, ok = parseRange(n)
	return
}

// parseRange reads "start[,count]"; at most nine digits each, so sums cannot
// overflow.
func parseRange(s string) (start, count int, ok bool) {
	num := func(s string) (int, bool) {
		if s == "" || len(s) > 9 {
			return 0, false
		}
		n, err := strconv.ParseUint(s, 10, 32)
		return int(n), err == nil
	}
	a, b, hasCount := strings.Cut(s, ",")
	start, ok = num(a)
	count = 1
	if ok && hasCount {
		count, ok = num(b)
	}
	return
}

// headerBar is "M  path  note  +12 −3 ────". In a narrow pane the paths are
// cut from the front; the note comes before the counts so that it survives.
func (r *diffRenderer) headerBar(h fileHead) string {
	h.file.Added, h.file.Deleted = h.added, h.deleted
	tail := ""
	if h.note != "" {
		tail += "  " + styleYellow.Render(sanitize(h.note))
	}
	if h.file.Binary || h.added+h.deleted > 0 {
		tail += "  " + fileCounts(h.file)
		if h.partial {
			tail += styleDim.Render("…")
		}
	}
	if r.width <= 0 {
		return statusStyled(h.file.Status) + "  " + styleBold.Render(fileLabel(h.file)) + tail
	}
	room := max(r.width-3-displayWidth(tail), 8)
	bar := statusStyled(h.file.Status) + "  " + styleBold.Render(barLabel(h.file, room)) + tail
	if n := r.width - displayWidth(bar) - 1; n > 0 {
		bar += " " + styleGutter.Render(strings.Repeat("─", n))
	}
	return r.cut(bar)
}

// barLabel fits the path, or both paths of a rename or copy, in room cells.
// Each side of a rename is cut on its own, so both file names stay readable.
func barLabel(f git.ChangedFile, room int) string {
	if f.OldPath == "" {
		return fitPath(sanitize(f.Path), room)
	}
	const arrow = " → "
	from, to := sanitize(f.OldPath), sanitize(f.Path)
	room = max(room-displayWidth(arrow), 2)
	// A short side leaves its spare cells to the other.
	fromW := max(room/2, room-displayWidth(to))
	fromW = min(fromW, displayWidth(from))
	return fitPath(from, fromW) + arrow + fitPath(to, room-fromW)
}
