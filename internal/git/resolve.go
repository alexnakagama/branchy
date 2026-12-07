package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Conflict resolution, one file at a time (ADR 0012).

// Side is one side of a conflict, in git's words: what they mean depends on the
// operation (in a rebase "ours" is the base being rebased onto).
type Side int

// The two sides. The zero value is neither, so it can't be taken by accident.
const (
	SideOurs Side = iota + 1
	SideTheirs
)

var (
	// ErrNotUnmerged is returned when a path has no conflict left.
	ErrNotUnmerged = errors.New("no longer conflicted; refresh")
	// ErrUnsupportedConflict is returned for symlink and submodule conflicts.
	ErrUnsupportedConflict = errors.New("symlink or submodule conflict: resolve it with git")
)

// parseUnmergedStages parses `ls-files -u -z` and reports whether our side
// (stage 2) and their side (stage 3) of path exist. Records of other paths,
// which a directory pathspec also matches, are ignored. It returns
// ErrNotUnmerged when path has no unmerged stage at all.
func parseUnmergedStages(out, path string) (ours, theirs bool, err error) {
	if out != "" && !strings.HasSuffix(out, "\x00") {
		return false, false, errors.New("parse ls-files: truncated output")
	}
	var recs []string
	if out != "" {
		recs = strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	}
	found := false
	for _, rec := range recs {
		// "<mode> <object> <stage>\t<path>"
		meta, name, ok := strings.Cut(rec, "\t")
		f := strings.Split(meta, " ")
		if !ok || name == "" || len(f) != 3 || !hashRe.MatchString(f[1]) {
			return false, false, fmt.Errorf("parse ls-files: malformed record %q", rec)
		}
		if name != path {
			continue
		}
		switch f[0] {
		case "100644", "100755":
		case "120000", "160000":
			return false, false, ErrUnsupportedConflict
		default:
			return false, false, fmt.Errorf("parse ls-files: unexpected mode %q", f[0])
		}
		switch f[2] {
		case "1":
		case "2":
			ours = true
		case "3":
			theirs = true
		default:
			return false, false, fmt.Errorf("parse ls-files: unexpected stage %q", f[2])
		}
		found = true
	}
	if !found {
		return false, false, ErrNotUnmerged
	}
	return ours, theirs, nil
}

// workPath returns the absolute path of a file named by git and what is there
// now (nil when nothing is). It refuses paths that leave the work tree and
// paths below a symlink or a file: git deletes those to write the path, and an
// editor would follow the link.
func (r Runner) workPath(path string) (string, fs.FileInfo, error) {
	local := filepath.FromSlash(path)
	if !filepath.IsLocal(local) {
		return "", nil, fmt.Errorf("%q is not a path inside the work tree", path)
	}
	root, err := filepath.Abs(r.Dir)
	if err != nil {
		return "", nil, err
	}
	parts := strings.Split(filepath.Clean(local), string(filepath.Separator))
	cur := root
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return filepath.Join(root, local), nil, nil
		}
		if err != nil {
			return "", nil, err
		}
		if i == len(parts)-1 {
			return cur, info, nil
		}
		if !info.IsDir() {
			return "", nil, fmt.Errorf("%q is below something that is not a directory", path)
		}
	}
	return "", nil, fmt.Errorf("%q is not a file path", path)
}

// Resolve settles the conflict in path by taking one side whole and staging it;
// a side that has no version of the file removes it. The work-tree file is
// overwritten, so the caller must confirm first. A path that is no longer
// unmerged is refused, since checkout would overwrite the user's resolution.
func (r Runner) Resolve(ctx context.Context, path string, s Side) error {
	var flag string
	switch s {
	case SideOurs:
		flag = "--ours"
	case SideTheirs:
		flag = "--theirs"
	default:
		return fmt.Errorf("resolve: invalid side %d", s)
	}
	_, info, err := r.workPath(path)
	if err != nil {
		return err
	}
	res, err := r.Run(ctx, nil, "ls-files", "-u", "-z", "--", path)
	if err != nil {
		return err
	}
	ours, theirs, err := parseUnmergedStages(res.Stdout, path)
	if err != nil {
		return err
	}
	// Checked after the stages: a submodule's path is always a directory.
	if info != nil && info.IsDir() {
		// git would remove the directory and everything in it.
		return fmt.Errorf("%q is now a directory: move it away first", path)
	}
	if s == SideOurs && !ours || s == SideTheirs && !theirs {
		_, err = r.Run(ctx, nil, "rm", "--quiet", "--", path)
		return err
	}
	if _, err := r.Run(ctx, nil, "checkout", flag, "--", path); err != nil {
		return err
	}
	_, err = r.Run(ctx, nil, "add", "--", path)
	return err
}

// EditorCmd builds the command that opens path in the user's git editor. It is
// not started: the caller runs it with the terminal attached. ctx bounds only
// the lookup of the editor, not the editing session.
func (r Runner) EditorCmd(ctx context.Context, path string) (*exec.Cmd, error) {
	abs, info, err := r.workPath(path)
	if err != nil {
		return nil, err
	}
	switch {
	case info == nil:
		return nil, fmt.Errorf("%q is not in the work tree", path)
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("%q is not a regular file", path)
	}
	editor, err := r.editor(ctx)
	if err != nil {
		return nil, err
	}
	// As git runs it: the editor is a shell snippet, the path an argument that
	// the shell never parses.
	cmd := exec.Command("sh", "-c", editor+` "$@"`, editor, abs)
	cmd.Dir = r.Dir
	cmd.Env = anchoredEnv(os.Environ())
	return cmd, nil
}
