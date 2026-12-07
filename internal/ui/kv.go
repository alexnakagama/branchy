package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Structured headers of the detail pane: aligned key/value rows.

// piece is one styled run of a value. The text is untrusted: kvBlock sanitizes
// it.
type piece struct {
	text  string
	style lipgloss.Style
}

type kvRow struct {
	key string
	val []piece
	// path cuts a value that is too long from the front, keeping the end that
	// tells paths apart.
	path bool
}

// kv is a row with a plain value.
func kv(key, value string) kvRow { return kvRow{key: key, val: []piece{{text: value}}} }

// kvBlock draws rows with dim keys and aligned values, each cut to width cells
// (width <= 0 cuts nothing). It returns one string per row.
func kvBlock(rows []kvRow, width int) []string {
	keyW := 0
	for _, r := range rows {
		keyW = max(keyW, displayWidth(r.key))
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		line := styleDim.Render(padTo(r.key, keyW)) + "  "
		if r.path && len(r.val) == 1 {
			p := sanitize(r.val[0].text)
			if width > 0 {
				p = fitPath(p, max(width-keyW-2, 1))
			}
			line += p
		} else {
			vals := make([]string, len(r.val))
			for j, p := range r.val {
				vals[j] = p.style.Render(sanitize(p.text))
			}
			line += strings.Join(vals, " ")
		}
		if width > 0 {
			line = fit(line, width)
		}
		out[i] = line
	}
	return out
}

// refLabels colors the decorations of a commit (git.CommitInfo.Refs) by kind.
func refLabels(refs []string) []piece {
	out := make([]piece, 0, len(refs))
	for _, ref := range refs {
		if branch, ok := strings.CutPrefix(ref, "HEAD -> "); ok {
			out = append(out, piece{"HEAD → " + strings.TrimPrefix(branch, "refs/heads/"), styleRefHead})
			continue
		}
		if tag, ok := strings.CutPrefix(ref, "tag: "); ok {
			out = append(out, piece{"tag " + strings.TrimPrefix(tag, "refs/tags/"), styleYellow})
			continue
		}
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			out = append(out, piece{name, styleGreen})
		} else if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
			out = append(out, piece{name, styleRed})
		} else {
			out = append(out, piece{ref, styleCyan})
		}
	}
	// Labels are separated by a dot so that names never run together.
	for i := 0; i < len(out)-1; i++ {
		out[i].text += " ·"
	}
	return out
}
