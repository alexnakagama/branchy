package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// Worktree support (ADR 0011).

// Worktree is one work tree of the repository.
type Worktree struct {
	// Path is the absolute path as git prints it; it is what RemoveWorktree
	// takes.
	Path string
	// Head is the full commit hash, all zeros on an unborn branch, "" for bare.
	Head string
	// Branch is the checked-out branch name, "" when detached or bare.
	Branch   string
	Main     bool
	Detached bool
	Bare     bool
	Locked   bool
	// Prunable means the directory is gone and `worktree prune` would drop it.
	Prunable bool
	// Current is the work tree the Runner runs in.
	Current bool
}

// parseWorktrees parses `worktree list --porcelain`: blank-line separated
// records of "label[ value]" lines, the first of them the main worktree. -z
// would need git 2.36, so a path with a newline can't be read: a record whose
// path line is not followed by HEAD or bare is skipped and reported, together
// with the records that did parse. Unknown labels are ignored.
func parseWorktrees(out string) ([]Worktree, error) {
	var (
		list []Worktree
		bad  []string
		n    int // record number; 0 is the main worktree
	)
	for _, rec := range strings.Split(out, "\n\n") {
		rec = strings.Trim(rec, "\n")
		if rec == "" {
			continue
		}
		lines := strings.Split(rec, "\n")
		w, ok := parseWorktree(lines)
		if ok {
			w.Main = n == 0
			list = append(list, w)
		} else {
			bad = append(bad, fmt.Sprintf("%q", strings.TrimPrefix(lines[0], "worktree ")))
		}
		n++
	}
	if len(bad) > 0 {
		return list, fmt.Errorf("parse worktrees: skipped unreadable entry %s", strings.Join(bad, ", "))
	}
	return list, nil
}

// parseWorktree parses one record; ok is false when it can't be trusted.
func parseWorktree(lines []string) (w Worktree, ok bool) {
	path, found := strings.CutPrefix(lines[0], "worktree ")
	if !found || path == "" || len(lines) < 2 {
		return w, false
	}
	w.Path = path
	switch label, value, _ := strings.Cut(lines[1], " "); {
	case label == "bare" && value == "":
		w.Bare = true
	case label == "HEAD" && hashRe.MatchString(value):
		w.Head = value
	default:
		return w, false
	}
	for _, l := range lines[2:] {
		label, value, _ := strings.Cut(l, " ")
		switch label {
		case "worktree", "HEAD":
			return w, false
		case "branch":
			name, found := strings.CutPrefix(value, "refs/heads/")
			if !found || name == "" {
				return w, false
			}
			w.Branch = name
		case "detached":
			w.Detached = true
		case "bare":
			w.Bare = true
		case "locked":
			w.Locked = true
		case "prunable":
			w.Prunable = true
		}
	}
	return w, true
}

// ListWorktrees returns the repository's work trees, the main one first. When
// some entry can't be parsed it returns the others along with the error.
func (r Runner) ListWorktrees(ctx context.Context) ([]Worktree, error) {
	res, err := r.Run(ctx, nil, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	common, err := r.commonDir(ctx)
	if err != nil {
		return nil, err
	}
	reg, err := registeredWorktrees(common)
	if err != nil {
		return nil, err
	}
	parsed, parseErr := parseWorktrees(res.Stdout)
	list, checkErr := checkRegistered(parsed, reg)

	current := false
	for i := range list {
		list[i].Current = sameDir(list[i].Path, r.Dir)
		current = current || list[i].Current
	}
	// With --separate-git-dir (and in submodules) git lists the main worktree
	// by its git directory, which never matches the work tree.
	if !current && len(list) > 0 && list[0].Main {
		if own, err := r.gitPath(ctx, "--git-dir"); err == nil && sameDir(own, common) {
			list[0].Current = true
		}
	}
	return list, errors.Join(parseErr, checkErr)
}

// registration is what git itself records about a linked worktree.
type registration struct {
	path   string
	locked bool
}

// registeredWorktrees reads <common>/worktrees/*: one directory per linked
// worktree, whose "gitdir" file names <path>/.git and whose "locked" file
// marks a lock. Unlike the list output it is unambiguous for any path.
func registeredWorktrees(common string) ([]registration, error) {
	// git computes relative links from the real directory, which matters when
	// .git is a symlink.
	admin := filepath.Join(realPath(common), "worktrees")
	entries, err := os.ReadDir(admin)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read worktrees: %w", err)
	}
	var reg []registration
	for _, e := range entries {
		dir := filepath.Join(admin, e.Name())
		data, err := os.ReadFile(filepath.Join(dir, "gitdir"))
		if err != nil {
			continue // not a worktree; git skips it too
		}
		link := strings.TrimRight(string(data), "\r\n")
		if !filepath.IsAbs(link) {
			link = filepath.Join(dir, link) // worktree.useRelativePaths
		}
		_, lockErr := os.Lstat(filepath.Join(dir, "locked"))
		reg = append(reg, registration{
			path:   strings.TrimSuffix(filepath.Clean(link), string(filepath.Separator)+".git"),
			locked: lockErr == nil,
		})
	}
	return reg, nil
}

// checkRegistered drops linked entries git has no registration for, or lists
// twice: only a path crafted with newlines produces those. It also fills in
// Locked and Prunable, which git older than 2.31 does not print.
func checkRegistered(list []Worktree, reg []registration) ([]Worktree, error) {
	locked := make(map[string]bool, len(reg))
	for _, g := range reg {
		locked[g.path] = g.locked
	}
	count := map[string]int{}
	for _, w := range list {
		count[filepath.Clean(w.Path)]++
	}
	var out []Worktree
	var bad []string
	for _, w := range list {
		path := filepath.Clean(w.Path)
		lock, known := locked[path]
		if count[path] > 1 || (!w.Main && !known) {
			bad = append(bad, fmt.Sprintf("%q", w.Path))
			continue
		}
		if !w.Main {
			w.Locked = w.Locked || lock
			if _, err := os.Lstat(filepath.Join(w.Path, ".git")); !w.Locked && errors.Is(err, fs.ErrNotExist) {
				w.Prunable = true
			}
		}
		out = append(out, w)
	}
	if len(bad) > 0 {
		return out, fmt.Errorf("worktrees: skipped unreliable entry %s", strings.Join(bad, ", "))
	}
	return out, nil
}

// sameDir reports whether two paths name the same directory.
func sameDir(a, b string) bool {
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	if aerr == nil && berr == nil {
		return os.SameFile(ai, bi)
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// ResolveWorktreePath checks a user-supplied path for a new worktree and
// returns it absolute; a relative path is taken from root. Anything that
// already exists, including a dangling symlink, is refused.
func ResolveWorktreePath(root, path string) (string, error) {
	switch {
	case path == "":
		return "", errors.New("path is empty")
	case strings.IndexFunc(path, unicode.IsControl) >= 0:
		return "", errors.New("path must not contain control characters")
	case path == "~" || strings.HasPrefix(path, "~/"):
		return "", errors.New("~ is not expanded: use a full or relative path")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path = filepath.Clean(path)
	switch _, err := os.Lstat(path); {
	case err == nil:
		return "", errors.New("path already exists")
	case !errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("can't use that path: %w", err)
	}
	return path, nil
}

// AddWorktree creates a worktree at path with b checked out. For a remote
// branch it creates a local branch that tracks it, like SwitchTrack. git
// refuses a branch that is already checked out somewhere.
func (r Runner) AddWorktree(ctx context.Context, path string, b Branch) error {
	abs, err := ResolveWorktreePath(r.Dir, path)
	if err != nil {
		return err
	}
	if b.IsRemote() {
		if !strings.HasPrefix(b.Ref, "refs/remotes/") {
			return fmt.Errorf("not a remote branch ref: %q", b.Ref)
		}
		if err := r.ValidateBranchName(ctx, b.Short); err != nil {
			return err
		}
		_, err = r.Run(ctx, nil, "worktree", "add", "--track", "-b", b.Short, "--", abs, b.Ref)
		return err
	}
	if err := r.validateExisting(ctx, b.Name); err != nil {
		return err
	}
	// Without this check git would guess a remote branch, or detach at a tag,
	// when the local branch has been deleted meanwhile.
	if _, err := r.resolveCommit(ctx, "refs/heads/"+b.Name); err != nil {
		return fmt.Errorf("branch %s no longer exists; refresh", b.Name)
	}
	_, err = r.Run(ctx, nil, "worktree", "add", "--", abs, b.Name)
	return err
}

// RemoveWorktree deletes a linked worktree's directory. want is the
// ListWorktrees entry the user confirmed; the removal is refused if what it
// has checked out changed since. It never forces: anything that could be lost,
// apart from ignored files, refuses the removal. The caller must confirm first.
func (r Runner) RemoveWorktree(ctx context.Context, want Worktree) error {
	// An unreadable entry doesn't block removing another: the target must be a
	// record that parsed and that git has registered.
	list, listErr := r.ListWorktrees(ctx)
	var target *Worktree
	for i := range list {
		if list[i].Path == want.Path {
			target = &list[i]
		}
	}
	switch {
	case target == nil && listErr != nil:
		return listErr
	case target == nil:
		return errors.New("not a worktree of this repository; refresh")
	case target.Main:
		return errors.New("the main worktree can't be removed")
	case target.Current:
		return errors.New("branchy is running in this worktree")
	case target.Bare:
		return errors.New("a bare repository can't be removed")
	case target.Locked:
		return errors.New("the worktree is locked; unlock it with git first")
	case target.Head != want.Head || target.Branch != want.Branch || target.Detached != want.Detached:
		// The confirm said what would survive; that is no longer true.
		return fmt.Errorf("the worktree %w", ErrPreviewStale)
	}
	path := target.Path
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return errors.New("the directory is gone; prune instead")
	} else if err != nil {
		return err
	}
	if err := r.checkNothingInside(ctx, path); err != nil {
		return err
	}
	if err := r.checkRemovable(ctx, path); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "worktree", "remove", "--", path)
	return err
}

// checkNothingInside refuses a directory that holds another worktree: an
// ignored directory can hide one from the status check. It reads git's
// registry, so a path the list can't express is still seen.
func (r Runner) checkNothingInside(ctx context.Context, path string) error {
	common, err := r.commonDir(ctx)
	if err != nil {
		return err
	}
	reg, err := registeredWorktrees(common)
	if err != nil {
		return err
	}
	others := []string{r.Dir, common}
	for _, g := range reg {
		others = append(others, g.path)
	}
	dir := realPath(path)
	for _, o := range others {
		if isInside(realPath(o), dir) {
			return fmt.Errorf("another worktree or the repository is inside it: %s", o)
		}
	}
	return nil
}

// realPath resolves symlinks, falling back to the cleaned path.
func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return filepath.Clean(p)
}

// checkRemovable refuses a worktree directory that holds work: an operation in
// progress, modified or untracked files, or files git was told not to check.
func (r Runner) checkRemovable(ctx context.Context, path string) error {
	other := Runner{Dir: path}
	// git status runs filters named in the repository's config, so first make
	// sure the directory still belongs to this repository.
	ours, err := r.commonDir(ctx)
	if err != nil {
		return err
	}
	theirs, err := other.commonDir(ctx)
	if err != nil {
		return err
	}
	if !sameDir(ours, theirs) {
		return errors.New("the directory no longer belongs to this repository")
	}
	op, err := other.InProgress(ctx)
	if err != nil {
		return err
	}
	if op != OpNone {
		return fmt.Errorf("a %s is in progress there; finish or abort it first", op)
	}
	bisect, err := other.gitPath(ctx, "--git-path", "BISECT_LOG")
	if err != nil {
		return err
	}
	if _, err := os.Lstat(bisect); err == nil {
		return errors.New("a bisect is in progress there; reset it first")
	}
	// Explicit flags: with status.showUntrackedFiles=no git's own check would
	// delete untracked files without a word.
	st, err := other.Status(ctx)
	if err != nil {
		return err
	}
	if len(st.Files) > 0 {
		return fmt.Errorf("it has %d modified or untracked files; commit or remove them first", len(st.Files))
	}
	return other.checkIndexFlags(ctx)
}

// checkIndexFlags refuses when edits could be hidden from status: git reports
// no change to an assume-unchanged or skip-worktree file, and removes it.
func (r Runner) checkIndexFlags(ctx context.Context) error {
	res, err := r.Run(ctx, nil, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	files, err := parseIndexFlags(res.Stdout)
	if err != nil {
		return err
	}
	for _, f := range files {
		if !f.assumeUnchanged {
			// A sparse checkout's skipped files are not on disk: nothing to lose.
			if _, err := os.Lstat(filepath.Join(r.Dir, f.path)); errors.Is(err, fs.ErrNotExist) {
				continue
			}
		}
		return fmt.Errorf("%s is marked assume-unchanged or skip-worktree, so edits to it can't be seen; clear the flag first", f.path)
	}
	return nil
}

// flaggedFile is an index entry that status does not look at.
type flaggedFile struct {
	path            string
	assumeUnchanged bool
}

// parseIndexFlags parses `ls-files -v -z`: "<tag> <path>" records, where a
// lowercase tag means assume-unchanged and S or s means skip-worktree. Only
// flagged entries are returned.
func parseIndexFlags(out string) ([]flaggedFile, error) {
	var files []flaggedFile
	for _, rec := range strings.Split(out, "\x00") {
		if rec == "" {
			continue
		}
		if len(rec) < 3 || rec[1] != ' ' {
			return nil, fmt.Errorf("parse ls-files: malformed entry %q", rec)
		}
		assume := unicode.IsLower(rune(rec[0]))
		if assume || rec[0] == 'S' {
			files = append(files, flaggedFile{path: rec[2:], assumeUnchanged: assume})
		}
	}
	return files, nil
}

// commonDir is the absolute path of the repository's shared .git directory.
func (r Runner) commonDir(ctx context.Context) (string, error) {
	return r.gitPath(ctx, "--git-common-dir")
}

// gitPath runs a rev-parse option that prints one path and makes it absolute.
func (r Runner) gitPath(ctx context.Context, args ...string) (string, error) {
	res, err := r.Run(ctx, nil, append([]string{"rev-parse"}, args...)...)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSuffix(res.Stdout, "\n")
	if dir == "" {
		return "", errors.New("can't locate the git directory")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(r.Dir, dir)
	}
	return dir, nil
}

// isInside reports whether path is below dir.
func isInside(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// PruneWorktrees forgets worktrees whose directories are gone. want are the
// paths the user confirmed; it is refused if the set changed since. The caller
// must confirm first.
func (r Runner) PruneWorktrees(ctx context.Context, want []string) error {
	list, err := r.ListWorktrees(ctx)
	if err != nil {
		// git prunes every missing worktree, including one the list couldn't
		// show and the user therefore never confirmed.
		return fmt.Errorf("prune with git instead: %w", err)
	}
	var gone []string
	for _, w := range list {
		if w.Prunable {
			gone = append(gone, w.Path)
		}
	}
	want = slices.Clone(want)
	slices.Sort(want)
	slices.Sort(gone)
	if !slices.Equal(want, gone) {
		return fmt.Errorf("the missing worktrees %w", ErrPreviewStale)
	}
	_, err = r.Run(ctx, nil, "worktree", "prune")
	return err
}
