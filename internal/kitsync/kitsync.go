// Package kitsync checks whether a repo still matches the kit it adopted: the pinned version, the files
// init.sh copied, and the hooks its settings call.
//
// scripts/check-sync.sh does the same for repos whose CI has no Go, and the two must agree.
// tests/gates/check-sync.test.sh runs both on every row and compares their output.
package kitsync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	markerFile   = ".mastergauge.toml"
	settingsFile = ".claude/settings.json"
	guardLibrary = ".claude/hooks/lib/secret-paths.sh"
	guardBinary  = ".claude/hooks/bin/mastergauge-hook"
)

// managed pairs each file the kit ships with the place init.sh puts it, in report order.
var managed = []struct{ source, file string }{
	{"templates/biome.json", "biome.json"},
	{"templates/golangci.yml", ".golangci.yml"},
	{"templates/dockerignore", ".dockerignore"},
	{"templates/pre-commit-config.yaml", ".pre-commit-config.yaml"},
	{"templates/justfile", "justfile"},
	{"templates/dependabot.yml", ".github/dependabot.yml"},
	{"templates/github/workflows/ci.yml", ".github/workflows/ci.yml"},
	{"templates/claude-settings.json", settingsFile},
	{".editorconfig", ".editorconfig"},
	{".gitattributes", ".gitattributes"},
	{"hooks/guard-bash.sh", ".claude/hooks/guard-bash.sh"},
	{"hooks/block-secrets.sh", ".claude/hooks/block-secrets.sh"},
	{"hooks/format-touched.sh", ".claude/hooks/format-touched.sh"},
	{"hooks/audit-touched.sh", ".claude/hooks/audit-touched.sh"},
	{"hooks/nudge-ci.sh", ".claude/hooks/nudge-ci.sh"},
	{"hooks/mastergauge-context.sh", ".claude/hooks/mastergauge-context.sh"},
	{"hooks/lib/secret-paths.sh", guardLibrary},
}

func sourceOf(file string) (source string, isManaged bool) {
	for _, pair := range managed {
		if pair.file == file {
			return pair.source, true
		}
	}

	return "", false
}

// Checker compares one repo with one kit.
type Checker struct {
	kit, repo  string
	kitVersion string
	marker     marker
	hasMarker  bool
	// tracked holds the files git tracks when the kit checks itself, and is nil otherwise: a
	// developer's own git-ignored .claude/ must not make a local run disagree with CI.
	tracked map[string]bool
	w       io.Writer
	failed  bool
}

// New prepares a check of repo against kit. An empty kit means the one the repo vendors at
// .mastergauge, or the repo itself when it is the kit.
func New(kit, repo string, w io.Writer) (*Checker, error) {
	repo, err := physical(repo)
	if err != nil {
		return nil, err
	}
	if kit == "" {
		kit = filepath.Join(repo, ".mastergauge")
		if !isFile(filepath.Join(kit, "VERSION")) {
			kit = repo
		}
	}
	if kit, err = physical(kit); err != nil {
		return nil, err
	}
	version, err := os.ReadFile(filepath.Join(kit, "VERSION"))
	if err != nil || !isFile(filepath.Join(kit, "scripts", "init.sh")) {
		return nil, fmt.Errorf("no mastergauge kit at %s: pass --kit", kit)
	}

	c := &Checker{kit: kit, repo: repo, kitVersion: strings.TrimSpace(string(version)), w: w}
	text, err := os.ReadFile(c.path(markerFile))
	switch {
	case err == nil:
		c.marker, c.hasMarker = parseMarker(string(text)), true
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("read the marker: %w", err)
	}
	if kit == repo {
		c.tracked = trackedFiles(repo)
	}

	return c, nil
}

// PrintDivergence prints the line of the `diverge` list that would declare file as it is now. It writes nothing to
// the marker: declaring a difference again is something a person reviews.
func (c *Checker) PrintDivergence(file string) error {
	source, isManaged := sourceOf(file)
	if !isManaged {
		return fmt.Errorf("%s is not a managed file — nothing to declare", file)
	}
	entry, err := c.hashes(source, file)
	if err != nil {
		return fmt.Errorf("cannot hash %s: %w", file, err)
	}
	entry.reason = "TODO: state why this repo's copy intentionally differs from " + source
	if existing := c.marker.declared(file); existing != nil && existing.reason != "" {
		entry.reason = existing.reason
	}
	fmt.Fprintf(c.w, "  \"%s\",\n", entry)

	return nil
}

// Run reports every difference it finds. ok is false when there is one that nobody declared.
func (c *Checker) Run() (ok bool, err error) {
	if !c.hasMarker {
		return false, fmt.Errorf("no %s in %s — run scripts/init.sh first", markerFile, c.repo)
	}
	c.checkVersion()
	c.checkRouting()
	compared, err := c.checkFiles()
	if err != nil {
		return false, err
	}
	c.checkHooks()
	c.checkGuardBinary()
	for _, entry := range c.marker.divergence {
		if _, isManaged := sourceOf(entry.file); !isManaged {
			c.fail("  ! %s declared divergent but is not a managed file — remove the entry", entry.file)
		}
	}

	c.say("Checked %d managed file(s).", compared)
	if compared == 0 {
		c.fail("check-sync: no managed files found in %s — nothing was verified. Run scripts/init.sh.", c.repo)
	}

	return !c.failed, nil
}

func (c *Checker) checkVersion() {
	switch c.marker.version {
	case c.kitVersion:
		c.say("VERSION: up to date (%s).", c.kitVersion)
	case "":
		c.fail("VERSION: .mastergauge.toml has no version, kit is %s — re-run init.sh to add it.", c.kitVersion)
	default:
		c.fail("VERSION: repo pins %s, kit is %s — review CHANGELOG.md and re-run init.", c.marker.version, c.kitVersion)
	}
}

// checkRouting catches an AGENTS.md copied by hand: init.sh points its links at the vendored kit, and
// left as they are they send every agent to a standards/ that is not there.
func (c *Checker) checkRouting() {
	text, err := os.ReadFile(c.path("AGENTS.md"))
	if err != nil || isDir(c.path("standards")) || !bytes.Contains(text, []byte("](standards/")) {
		return
	}
	c.fail("AGENTS.md: links target standards/ but no standards/ exists here. To point them at the vendored kit:")
	c.say("    sed -i.bak 's#](standards/#](.mastergauge/standards/#g' AGENTS.md && rm AGENTS.md.bak")
}

func (c *Checker) checkFiles() (compared int, err error) {
	c.say("Drifted files (repo differs from kit):")
	drifted, declared := false, 0
	for _, pair := range managed {
		if !isFile(c.path(pair.file)) || !c.counts(pair.file) {
			continue
		}
		compared++
		entry := c.marker.declared(pair.file)
		same, err := sameContent(filepath.Join(c.kit, pair.source), c.path(pair.file))
		if err != nil {
			return compared, err
		}

		switch {
		case same && entry == nil:
			continue
		case same:
			c.fail("  ! %s declared divergent but now matches the kit — remove its diverge entry", pair.file)
		case entry == nil:
			c.fail("  ~ %s", pair.file)
		default:
			now, err := c.hashes(pair.source, pair.file)
			if err != nil {
				return compared, err
			}
			if now.hash == entry.hash && now.kitHash == entry.kitHash {
				c.say("  = %s (declared divergence: %s)", pair.file, entry.reason)
				declared++

				continue
			}
			if now.kitHash == entry.kitHash && c.asPinned(pair.file) == entry.hash {
				c.fail("  ! %s has actions on a tag, not pinned to a commit SHA — run: pinact run", pair.file)
				drifted = true

				continue
			}
			c.fail("  ! %s declared divergence but content changed since declaration — review and re-run: "+
				"scripts/check-sync.sh --print-diverge %s", pair.file, pair.file)
		}
		drifted = true
	}

	switch {
	case drifted:
	case declared > 0:
		c.say("  (none undeclared)")
	default:
		c.say("  (none)")
	}

	return compared, nil
}

var (
	wiredHook  = regexp.MustCompile(`\.claude/hooks/[A-Za-z0-9_./-]+\.sh`)
	guardEntry = regexp.MustCompile(`/(guard-bash|block-secrets)\.sh$`)
)

// checkHooks makes sure the hooks the settings call can run. checkFiles skips a file that is absent,
// which is wrong for a hook: a missing one lets everything through.
func (c *Checker) checkHooks() {
	settings, err := os.ReadFile(c.path(settingsFile))
	if err != nil || !c.counts(settingsFile) {
		return
	}
	hooks := wiredHook.FindAllString(string(settings), -1)
	slices.Sort(hooks)
	hooks = slices.Compact(hooks)
	for _, hook := range hooks {
		switch {
		case !isFile(c.path(hook)):
			c.fail("  ! %s is wired in %s but missing — re-run init.sh --with-hooks", hook, settingsFile)
		case !isExecutable(c.path(hook)):
			c.fail("  ! %s is wired in %s but not executable — chmod +x %s", hook, settingsFile, hook)
		}
	}
	if slices.ContainsFunc(hooks, guardEntry.MatchString) && !isFile(c.path(guardLibrary)) {
		c.fail("  ! %s is missing, so the guards that load it are off — re-run init.sh --with-hooks", guardLibrary)
	}
}

// checkGuardBinary reports a Go guard built from an older pin. Git ignores the binary, so moving the pin
// leaves the old one in place. One that does not run is not reported: the bash guards stand in for it.
func (c *Checker) checkGuardBinary() {
	if c.tracked != nil || !isExecutable(c.path(guardBinary)) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, c.path(guardBinary), "--version").Output() //nolint:gosec // the repo's own hook
	if built := strings.TrimSpace(string(out)); built != "" && built != c.kitVersion {
		c.fail("  ! %s was built from %s, kit is %s — re-run init.sh --with-hooks", guardBinary, built, c.kitVersion)
	}
}

// counts reports whether file is part of the check. See Checker.tracked.
func (c *Checker) counts(file string) bool {
	return c.tracked == nil || c.tracked[file]
}

// actionPin is the commit an action is pinned to, and its version comment. The hash of a workflow leaves
// them out, or every Dependabot bump would need a person to declare the file again. Another action, or a
// pin loosened to a tag, still changes the hash.
var actionPin = regexp.MustCompile(`(?m)(uses:[ \t]*[^@\s]+)@[0-9a-f]{40}([ \t]+#.*)?$`)

func (c *Checker) hashes(source, file string) (divergence, error) {
	entry := divergence{file: file}
	for _, side := range []struct {
		path string
		hash *string
	}{{c.path(file), &entry.hash}, {filepath.Join(c.kit, source), &entry.kitHash}} {
		text, err := os.ReadFile(side.path)
		if err != nil {
			return entry, err
		}
		if strings.HasPrefix(file, ".github/workflows/") {
			text = actionPin.ReplaceAll(text, []byte("$1@SHA"))
		}
		sum := sha256.Sum256(text)
		*side.hash = hex.EncodeToString(sum[:])
	}

	return entry, nil
}

var actionRef = regexp.MustCompile(`(?m)(uses:[ \t]*[^@\s]+)@\S+([ \t]+#.*)?$`)

// asPinned returns the hash a workflow will have once `pinact run` has pinned it. init declares the
// workflow it writes with this one, since an action still on a tag is something to fix, not to declare.
func (c *Checker) asPinned(file string) string {
	text, _ := os.ReadFile(c.path(file)) // hashes has just read it
	sum := sha256.Sum256(actionRef.ReplaceAll(text, []byte("$1@SHA")))

	return hex.EncodeToString(sum[:])
}

func (c *Checker) path(file string) string { return filepath.Join(c.repo, filepath.FromSlash(file)) }

func (c *Checker) say(format string, args ...any) { fmt.Fprintf(c.w, format+"\n", args...) }

func (c *Checker) fail(format string, args ...any) {
	c.failed = true
	c.say(format, args...)
}

// trackedFiles returns nil when git cannot answer.
func trackedFiles(repo string) map[string]bool {
	out, err := exec.Command("git", "-C", repo, "ls-files", "-z").Output()
	if err != nil {
		return nil
	}
	files := map[string]bool{}
	for file := range strings.SplitSeq(string(out), "\x00") {
		files[file] = true
	}

	return files
}

func sameContent(a, b string) (bool, error) {
	left, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	right, err := os.ReadFile(b)

	return bytes.Equal(left, right), err
}

// physical resolves symlinks, so that comparing two roots tells whether they are the same folder.
func physical(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", dir, err)
	}
	if !isDir(abs) {
		return "", fmt.Errorf("no such directory: %s", dir)
	}

	return filepath.EvalSymlinks(abs)
}

func isFile(name string) bool {
	info, err := os.Stat(name)

	return err == nil && info.Mode().IsRegular()
}

func isDir(name string) bool {
	info, err := os.Stat(name)

	return err == nil && info.IsDir()
}

func isExecutable(name string) bool {
	info, err := os.Stat(name)

	return err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0
}
