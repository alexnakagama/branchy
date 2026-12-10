package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// FileCommit is a commit that touched a file, with the file's name in it.
type FileCommit struct {
	Commit
	// Path is the file's path as of this commit.
	Path string
	// OldPath is the path before this commit renamed or copied it, else "".
	OldPath string
	// Status is git's status letter, "" when git listed no file for the commit
	// (a merge).
	Status string
}

// fileLogFormat starts each commit with %x1e, which tells it apart from a
// name-status record. Fields are NUL-terminated as in commitFormat.
const fileLogFormat = "--format=%x1e%H%x00%h%x00%an%x00%at%x00%s%x00"

// FileLog lists up to limit commits of HEAD that touched path, newest first,
// following renames. A path no commit touched, or a repository with no commits,
// gives none.
func (r Runner) FileLog(ctx context.Context, path string, limit int) ([]FileCommit, error) {
	if path == "" {
		return nil, errors.New("file log: empty path")
	}
	if limit <= 0 {
		limit = 500
	}
	// An unborn HEAD is an error to `log HEAD`.
	born, err := r.HasCommits(ctx)
	if err != nil || !born {
		return nil, err
	}
	res, err := r.Run(ctx, nil, "log", "--follow", "-M", "--name-status", "-z", "--no-relative",
		"--no-color", "--no-show-signature", "--encoding=UTF-8", fileLogFormat,
		"-n", strconv.Itoa(limit), "--end-of-options", "HEAD", "--", path)
	if err != nil {
		return nil, err
	}
	commits, err := parseFileLog(res.Stdout)
	if err != nil {
		return nil, err
	}
	// Newest commits with no file record have the name that was asked for.
	for i := 0; i < len(commits) && commits[i].Path == ""; i++ {
		commits[i].Path = path
	}
	return commits, nil
}

// parseFileLog parses `log --name-status -z` with fileLogFormat. A commit with
// no name-status record takes the path the file had before the newer commit
// listed above it, or "" when there is none.
func parseFileLog(out string) ([]FileCommit, error) {
	if out == "" {
		return nil, nil
	}
	parts := strings.Split(out, "\x00")
	if parts[len(parts)-1] != "" {
		return nil, errors.New("parse file log: truncated output")
	}
	parts = parts[:len(parts)-1]
	var commits []FileCommit
	older := "" // the file's path in commits older than the last one read
	for i := 0; i < len(parts); {
		hash, ok := strings.CutPrefix(parts[i], "\x1e")
		if !ok || i+commitFields > len(parts) {
			return nil, errors.New("parse file log: malformed commit")
		}
		f := parts[i : i+commitFields]
		i += commitFields
		ts, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse file log: bad date %q", f[3])
		}
		c := FileCommit{
			Commit: Commit{Hash: hash, Short: f[1], Author: f[2], Date: time.Unix(ts, 0), Subject: f[4]},
			Path:   older,
		}
		// The format's own terminator leaves an empty field, and the first
		// record follows a newline.
		end := i
		for end < len(parts) && !strings.HasPrefix(parts[end], "\x1e") {
			if st := strings.TrimPrefix(parts[end], "\n"); st != "" {
				n := 2 // status, path
				if st[0] == 'R' || st[0] == 'C' {
					n = 3 // status, old path, new path
				}
				if end+n > len(parts) {
					return nil, errors.New("parse file log: truncated record")
				}
				rec := append([]string{st}, parts[end+1:end+n]...)
				files, err := parseNameStatus(strings.Join(rec, "\x00") + "\x00")
				if err != nil {
					return nil, fmt.Errorf("parse file log: %w", err)
				}
				c.Status, c.Path, c.OldPath = files[0].Status, files[0].Path, files[0].OldPath
				end += n
				continue
			}
			end++
		}
		i = end
		older = c.Path
		if c.OldPath != "" {
			older = c.OldPath
		}
		commits = append(commits, c)
	}
	return commits, nil
}

// firstParentFlags make `show` describe a merge against its first parent and a
// root commit against nothing, whatever log.showRoot says. --diff-merges would
// say it more plainly but needs git 2.31.
var firstParentFlags = []string{"show", "-m", "--first-parent", "--root", "--format=", "--no-show-signature"}

// FileDiffAt returns what commit c changed in its file, against the first
// parent. The format is pinned as in FileDiff.
func (r Runner) FileDiffAt(ctx context.Context, c FileCommit) (string, error) {
	if !hashRe.MatchString(c.Hash) {
		return "", fmt.Errorf("file diff: invalid commit hash %q", c.Hash)
	}
	if c.Path == "" {
		return "", errors.New("file diff: empty path")
	}
	args := append(slices.Clone(firstParentFlags), "--patch", "-U3")
	args = append(args, compareFlags...)
	args = append(args, "--end-of-options", c.Hash, "--")
	// Both names are needed for git to see the rename.
	if c.OldPath != "" {
		args = append(args, c.OldPath)
	}
	res, err := r.Run(ctx, nil, append(args, c.Path)...)
	return res.Stdout, err
}

// CommitFiles lists the files a commit changed against its first parent,
// without line counts. `diff-tree` is not used: it ignores --first-parent.
func (r Runner) CommitFiles(ctx context.Context, hash string) ([]ChangedFile, error) {
	if !hashRe.MatchString(hash) {
		return nil, fmt.Errorf("commit files: invalid commit hash %q", hash)
	}
	args := append(slices.Clone(firstParentFlags), "--name-status", "-z", "-M", "--no-relative")
	res, err := r.Run(ctx, nil, append(args, "--end-of-options", hash, "--")...)
	if err != nil {
		return nil, err
	}
	return parseNameStatus(res.Stdout)
}
