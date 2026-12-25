package adopt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// PublicKit is where the kit is vendored from when the caller names no other place.
const PublicKit = "https://github.com/hwanngo/mastergauge.git"

// Source says which kit to vendor.
type Source struct {
	URL string
	// Ref is what to pin. Empty means Release for a new submodule, and the pin it has for an old one.
	Ref string
	// Release is the tag of the caller's own version.
	Release string
	// AllowUnpinned takes the default branch when the ref does not exist.
	AllowUnpinned bool
}

// Adopt vendors the kit in the git repo around dir as a submodule pinned to a commit, then applies it.
// Either all of the submodule is there afterwards or none of it. opts.Target and opts.Kit are filled in.
// scripts/bootstrap.sh does the same for a clone of the kit, and tests/gates/adopt-go.test.sh holds the
// two together.
func Adopt(dir string, src Source, opts *Options, w io.Writer) error {
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("run this inside the git repo that should follow the standards: %w", err)
	}
	if exists(filepath.Join(top, "skills", "mastergauge", "SKILL.md")) && isDir(filepath.Join(top, "templates")) {
		return errors.New("this repo is the mastergauge kit itself")
	}
	v := vendor{Source: src, repo: top, w: w, dryRun: opts.DryRun}
	v.kit = filepath.Join(top, vendoredKit)
	if _, err := git(top, "submodule", "status", "--", vendoredKit); err == nil {
		err = v.repin()
		if err != nil {
			return err
		}
	} else if _, err := os.Lstat(v.kit); err == nil {
		return fmt.Errorf("%s exists but is not a git submodule: remove it first", vendoredKit)
	} else if err := v.add(); err != nil {
		return err
	}
	if v.dryRun && !isDir(filepath.Join(v.kit, "templates")) {
		v.say("dry run: nothing was written, and without the kit there is no list of the files it would write")

		return nil
	}
	opts.Target, opts.Kit = top, v.kit

	return Run(opts, w)
}

type vendor struct {
	Source
	repo, kit string
	dryRun    bool
	w         io.Writer
}

func (v *vendor) say(format string, args ...any) {
	fmt.Fprintf(v.w, "mastergauge: "+format+"\n", args...)
}

// repin works on a repo that has the submodule: it moves the pin when a ref was asked for.
func (v *vendor) repin() error {
	// A plain clone of an adopted repo registers the submodule without checking it out.
	if !exists(filepath.Join(v.kit, "VERSION")) {
		if v.dryRun {
			v.say("would check out the %s submodule", vendoredKit)

			return nil
		}
		if _, err := git(v.repo, "submodule", "update", "--init", "--", vendoredKit); err != nil {
			return err
		}
	}
	if v.Ref == "" {
		v.say("%s is already a submodule, keeping its pin (--ref moves it)", vendoredKit)

		return nil
	}
	if v.dryRun {
		v.say("would pin %s to %s", vendoredKit, v.Ref)

		return nil
	}
	// Offline, a ref that is already here still works.
	_, fetchErr := git(v.kit, "fetch", "--tags", "--quiet")
	commit := v.commit(v.Ref)
	if commit == "" {
		return errors.Join(fmt.Errorf("the vendored kit has no ref '%s': the pin was not changed", v.Ref), fetchErr)
	}

	return v.pin(commit)
}

// commit returns the commit ref names, or nothing. A branch means the remote's, since the local one is
// wherever the first clone left it.
func (v *vendor) commit(ref string) string {
	for _, name := range []string{"refs/remotes/origin/" + ref, ref} {
		if commit, err := git(v.kit, "rev-parse", "--verify", "--quiet", "--end-of-options", name+"^{commit}"); err == nil {
			return commit
		}
	}

	return ""
}

func (v *vendor) pin(commit string) error {
	if _, err := git(v.kit, "checkout", "--quiet", "--detach", commit); err != nil {
		return err
	}
	if _, err := git(v.repo, "add", vendoredKit); err != nil {
		return err
	}
	v.say("%s is pinned to %s", vendoredKit, commit)

	return nil
}

func (v *vendor) add() error {
	ref := v.Ref
	if ref == "" {
		ref = v.Release
	}
	if v.dryRun {
		v.say("would vendor %s @ %s in %s", v.URL, ref, vendoredKit)

		return nil
	}
	v.say("vendoring %s @ %s in %s", v.URL, ref, vendoredKit)
	if _, err := git(v.repo, "submodule", "add", "--", v.URL, vendoredKit); err != nil {
		return err // git has cleaned up, and what it refused to replace is not ours to remove
	}
	commit := v.commit(ref)
	if commit == "" && v.AllowUnpinned {
		v.say("there is no ref '%s', taking the default branch (--allow-unpinned)", ref)
		commit = v.commit("HEAD")
	}
	if commit == "" {
		err := v.noSuchRef(ref)
		v.rollback()

		return err
	}
	if err := v.pin(commit); err != nil {
		v.rollback()

		return err
	}

	return nil
}

// noSuchRef explains the failure with refs that do exist, asked of the clone before it is removed.
func (v *vendor) noSuchRef(ref string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s has no ref '%s'. Nothing was written.", v.URL, ref)
	if v.Ref == "" {
		b.WriteString("\n  It is the default, the tag of this version of mastergauge.")
	}
	if tags, err := git(v.kit, "tag", "--list"); err == nil && tags == "" {
		b.WriteString("\n  That repo has no tags at all.")
	} else if err == nil {
		fmt.Fprintf(&b, "\n  Its tags: %s", strings.ReplaceAll(tags, "\n", " "))
	}
	b.WriteString("\n  Run it again with one of:")
	if head, err := git(v.kit, "rev-parse", "--short", "HEAD"); err == nil {
		fmt.Fprintf(&b, "\n    --ref %s   the newest commit of the default branch", head)
	}
	b.WriteString("\n    --allow-unpinned   whatever the default branch holds")

	return errors.New(b.String())
}

// rollback removes what `git submodule add` left, so that a second run starts clean. Each step may have
// nothing to do, so none is checked.
func (v *vendor) rollback() {
	_, _ = git(v.repo, "rm", "-f", "--ignore-unmatch", vendoredKit)
	// --git-path, because in a linked worktree .git is a file and the submodule's repo is elsewhere.
	if store, err := git(v.repo, "rev-parse", "--path-format=absolute", "--git-path", "modules/"+vendoredKit); err == nil {
		_ = os.RemoveAll(store)
	}
	list := filepath.Join(v.repo, ".gitmodules")
	if info, err := os.Stat(list); err == nil && info.Size() == 0 {
		_, _ = git(v.repo, "rm", "-f", "--ignore-unmatch", ".gitmodules")
		_ = os.Remove(list)
	}
}

// git runs git in dir and returns what it printed, or an error that carries what it complained about.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var failed *exec.ExitError
		if errors.As(err, &failed) && len(failed.Stderr) > 0 {
			err = errors.New(strings.TrimSpace(string(failed.Stderr)))
		}

		return "", fmt.Errorf("git %s: %w", args[0], err)
	}

	return strings.TrimSpace(string(out)), nil
}
