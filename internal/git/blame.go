package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrBinaryBlame is returned for a file that has no lines to blame.
var ErrBinaryBlame = errors.New("binary file; no blame")

// BlameLine is one line of a file and the commit that last changed it. The text
// fields are untrusted.
type BlameLine struct {
	Hash, Author, Summary string
	// OrigPath and OrigLine locate the line in the commit Hash.
	OrigPath string
	// PrevHash and PrevPath are the version of the file before Hash, both ""
	// when there is none.
	PrevHash, PrevPath string
	Text               string // without the line ending
	Date               time.Time
	OrigLine           int
	Line               int // 1-based, in the blamed revision
	// Boundary marks a commit blame could not look past, such as the root.
	Boundary bool
}

// Blame annotates each line of path as of rev. blame does not understand
// --end-of-options, so a rev that looks like a flag is refused. textconv
// filters are disabled.
func (r Runner) Blame(ctx context.Context, rev, path string) ([]BlameLine, error) {
	if rev == "" || path == "" {
		return nil, errors.New("blame: empty revision or path")
	}
	if strings.HasPrefix(rev, "-") {
		return nil, fmt.Errorf("blame: invalid revision %q", rev)
	}
	res, err := r.Run(ctx, nil, "-c", "core.quotePath=false", "blame", "--porcelain", "--no-textconv",
		"--encoding=UTF-8", rev, "--", path)
	if err != nil {
		return nil, err
	}
	return parseBlame(res.Stdout)
}

// parseBlame parses `blame --porcelain`. Each line has a "<hash> <orig>
// <final> [<count>]" line, then headers, then the content after a tab. git
// sends a commit's headers only the first time, so they are cached by hash.
func parseBlame(out string) ([]BlameLine, error) {
	if out == "" {
		return nil, nil
	}
	rows, ok := strings.CutSuffix(out, "\n")
	if !ok {
		return nil, errors.New("parse blame: truncated output")
	}
	commits := map[string]*BlameLine{}
	var (
		lines []BlameLine
		cur   *BlameLine // the commit of the line being read, nil between lines
		orig  int
		final int
		// prev is the "previous" header, which precedes its "filename".
		prevHash, prevPath string
	)
	for row := range strings.SplitSeq(rows, "\n") {
		if cur == nil {
			f := strings.Fields(row)
			if len(f) < 3 || !isFullHash(f[0]) {
				return nil, fmt.Errorf("parse blame: bad line header %q", row)
			}
			var err1, err2 error
			orig, err1 = strconv.Atoi(f[1])
			final, err2 = strconv.Atoi(f[2])
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("parse blame: bad line numbers %q", row)
			}
			if cur = commits[f[0]]; cur == nil {
				cur = &BlameLine{Hash: f[0]}
				commits[f[0]] = cur
			}
			continue
		}
		if text, ok := strings.CutPrefix(row, "\t"); ok {
			if cur.OrigPath == "" {
				return nil, fmt.Errorf("parse blame: no filename for %s", cur.Hash)
			}
			if strings.ContainsRune(text, 0) {
				return nil, ErrBinaryBlame
			}
			l := *cur
			l.OrigLine, l.Line, l.Text = orig, final, strings.TrimSuffix(text, "\r")
			lines = append(lines, l)
			cur = nil
			continue
		}
		key, val, _ := strings.Cut(row, " ")
		switch key {
		case "author":
			cur.Author = val
		case "author-time":
			ts, err := strconv.ParseInt(val, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("parse blame: bad date %q", val)
			}
			cur.Date = time.Unix(ts, 0)
		case "summary":
			cur.Summary = val
		case "boundary":
			cur.Boundary = true
		case "previous":
			hash, name, _ := strings.Cut(val, " ")
			name, err := unquoteName(name)
			if err != nil || !isFullHash(hash) || name == "" {
				return nil, fmt.Errorf("parse blame: bad previous %q", val)
			}
			prevHash, prevPath = hash, name
		case "filename":
			// Repeated, with its "previous", when one commit holds lines from
			// several files.
			name, err := unquoteName(val)
			if err != nil {
				return nil, fmt.Errorf("parse blame: bad filename %q", val)
			}
			cur.OrigPath = name
			cur.PrevHash, cur.PrevPath = prevHash, prevPath
			prevHash, prevPath = "", ""
		}
	}
	if cur != nil {
		return nil, errors.New("parse blame: truncated output")
	}
	return lines, nil
}

// unquoteName reads a file name from blame's output. Odd names are C-quoted,
// which Go's syntax covers.
func unquoteName(s string) (string, error) {
	if !strings.HasPrefix(s, `"`) {
		return s, nil
	}
	return strconv.Unquote(s)
}
