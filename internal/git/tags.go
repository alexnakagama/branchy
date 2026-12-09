package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Tag is one entry of refs/tags. Target is always the object the tag finally
// points at: the peeled object for an annotated tag, the tagged object itself
// for a lightweight one.
type Tag struct {
	Name   string // short name, e.g. "v1.0"
	Ref    string // full ref, e.g. "refs/tags/v1.0"
	Object string // what the ref points at (the tag object when annotated)
	Target string // the peeled object
	Short  string // abbreviated Target
	// Subject is the first line of the tag message (annotated) or of the
	// commit (lightweight). Tagger is empty for a lightweight tag.
	Subject   string
	Tagger    string
	Annotated bool
	IsCommit  bool // Target is a commit (not a tree or blob)
	Date      time.Time
}

const (
	tagFields = 9
	tagFormat = "%(refname)%00%(refname:strip=2)%00%(objectname)%00%(objecttype)%00" +
		"%(*objectname)%00%(*objecttype)%00%(creatordate:unix)%00%(subject)%00%(taggername)%00"
)

// ListTags lists tags, newest first.
func (r Runner) ListTags(ctx context.Context) ([]Tag, error) {
	res, err := r.Run(ctx, nil, "for-each-ref", "--format="+tagFormat, "--sort=-creatordate", "refs/tags")
	if err != nil {
		return nil, err
	}
	return parseTags(res.Stdout)
}

func parseTags(out string) ([]Tag, error) {
	recs, err := splitFields(out, tagFields, "tags")
	if err != nil {
		return nil, err
	}
	var tags []Tag
	for _, f := range recs {
		t := Tag{
			Ref: f[0], Name: f[1], Object: f[2],
			Annotated: f[3] == "tag",
			Subject:   f[7], Tagger: f[8],
		}
		kind := f[3]
		t.Target = t.Object
		if f[4] != "" {
			t.Annotated = true
			t.Target = f[4]
			kind = f[5]
		}
		t.IsCommit = kind == "commit"
		t.Short = t.Target
		if len(t.Short) > 7 {
			t.Short = t.Short[:7]
		}
		if f[6] != "" {
			ts, err := strconv.ParseInt(f[6], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("parse tags: bad date %q", f[6])
			}
			t.Date = time.Unix(ts, 0)
		}
		tags = append(tags, t)
	}
	return tags, nil
}

// ValidateTagName checks name with `git check-ref-format`. A name starting
// with '-' is refused outright so it can never be read as an option.
func (r Runner) ValidateTagName(ctx context.Context, name string) error {
	if name == "" {
		return errors.New("tag name is empty")
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("invalid tag name %q: can't start with '-'", name)
	}
	res, err := r.RunAllow(ctx, nil, []int{1}, "check-ref-format", "refs/tags/"+name)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("invalid tag name %q", name)
	}
	return nil
}

// CreateTag tags target. A non-empty message makes an annotated tag (the
// message goes in on stdin); an empty one makes a lightweight tag. It never
// moves an existing tag: an existing name is an error.
func (r Runner) CreateTag(ctx context.Context, name, target, message string) error {
	if err := r.ValidateTagName(ctx, name); err != nil {
		return err
	}
	if target == "" || strings.HasPrefix(target, "-") {
		return fmt.Errorf("tag %s: invalid target %q", name, target)
	}
	if strings.TrimSpace(message) == "" {
		_, err := r.Run(ctx, nil, "tag", "--end-of-options", name, target)
		return err
	}
	_, err := r.Run(ctx, []byte(message), "tag", "-a", "-F", "-", "--end-of-options", name, target)
	return err
}

// DeleteTag deletes a local tag. The caller must confirm first.
func (r Runner) DeleteTag(ctx context.Context, name string) error {
	if err := r.ValidateTagName(ctx, name); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "tag", "-d", "--end-of-options", name)
	return err
}

// LatestTag returns the nearest tag reachable from ref, or "" when there is
// none (git exits 128 then).
func (r Runner) LatestTag(ctx context.Context, ref string) (string, error) {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return "", fmt.Errorf("describe: invalid ref %q", ref)
	}
	res, err := r.RunAllow(ctx, nil, []int{128}, "describe", "--tags", "--abbrev=0", ref)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", nil
	}
	return strings.TrimSpace(res.Stdout), nil
}

// PushTag pushes the local tag name to remote and says what was sent. It
// never forces.
func (r Runner) PushTag(ctx context.Context, name, remote string) (string, error) {
	if err := r.ValidateTagName(ctx, name); err != nil {
		return "", err
	}
	if err := r.checkRemote(ctx, remote); err != nil {
		return "", err
	}
	ref := "refs/tags/" + name
	if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "--quiet", "--end-of-options", ref); err != nil {
		return "", fmt.Errorf("tag %s does not exist", name)
	}
	results, err := r.runPush(ctx, r.pushArgs(ctx, remote, ref+":"+ref))
	if err != nil {
		return "", err
	}
	return r.pushSummary(ctx, remote, results), nil
}

// PushAllTags pushes every local tag to remote. It never forces.
func (r Runner) PushAllTags(ctx context.Context, remote string) (string, error) {
	if err := r.checkRemote(ctx, remote); err != nil {
		return "", err
	}
	args := append(r.batchSSH(ctx), "push", "--porcelain", "--tags", "--end-of-options", remote)
	results, err := r.runPush(ctx, args)
	if err != nil {
		return "", err
	}
	return r.pushSummary(ctx, remote, results), nil
}

// DeleteRemoteTag deletes the tag name on remote. The caller must confirm.
func (r Runner) DeleteRemoteTag(ctx context.Context, name, remote string) error {
	if err := r.ValidateTagName(ctx, name); err != nil {
		return err
	}
	if err := r.checkRemote(ctx, remote); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, append(r.batchSSH(ctx),
		"push", "--quiet", "--delete", "--end-of-options", remote, "refs/tags/"+name)...)
	return err
}

// TagMessage returns the full message of an annotated tag.
func (r Runner) TagMessage(ctx context.Context, name string) (string, error) {
	if err := r.ValidateTagName(ctx, name); err != nil {
		return "", err
	}
	res, err := r.Run(ctx, nil, "for-each-ref", "--format=%(contents)", "refs/tags/"+name)
	return strings.TrimRight(res.Stdout, "\n"), err
}
