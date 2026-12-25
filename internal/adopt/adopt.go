// Package adopt applies the kit to a repo: the agent instruction files, the templates its stack asks
// for, and the .mastergauge.toml marker. Running it again is safe, since a file that is already there
// is left alone unless Force is set. scripts/init.sh does the same for machines without this binary, and
// tests/gates/init-go.test.sh holds the two together.
package adopt

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const vendoredKit = ".mastergauge"

// Options says what to install and where.
type Options struct {
	// Kit is the kit's folder. Empty means the one the repo vendors at .mastergauge.
	Kit string
	// Target is the repo, as the caller wrote it: the report repeats it.
	Target string
	// Prebuilt is the folder holding the npm package's binaries. Empty means the kit's own.
	Prebuilt string
	Skills   []string
	// Force replaces files that exist. A symlink is replaced too, never its target.
	Force      bool
	DryRun     bool
	WithHooks  bool
	WithSkills bool
}

type installer struct {
	Options
	repo    string // Target, absolute
	kitRel  string // where the kit is, seen from the repo
	version string
	stacks  []string
	w       io.Writer
}

// Run applies the kit and reports each file to w.
func Run(opts *Options, w io.Writer) error {
	in, err := newInstaller(*opts, w)
	if err != nil {
		return err
	}

	fmt.Fprintf(w, "mastergauge v%s → %s\n", in.version, in.Target)
	if in.DryRun {
		fmt.Fprintln(w, "(dry run — no files written)")
	}
	steps := []func() error{
		in.agentFiles, in.repoFiles, in.stackFiles, in.hooks, in.skills, in.marker,
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	in.nextSteps()

	return nil
}

func newInstaller(opts Options, w io.Writer) (*installer, error) { //nolint:gocritic // a copy, whose empty fields are filled in here
	repo, err := filepath.Abs(opts.Target)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", opts.Target, err)
	}
	if !isDir(repo) {
		return nil, fmt.Errorf("no such directory: %s", opts.Target)
	}
	if opts.Kit == "" {
		opts.Kit = filepath.Join(repo, vendoredKit)
	}
	if opts.Kit, err = filepath.Abs(opts.Kit); err != nil {
		return nil, fmt.Errorf("resolve the kit: %w", err)
	}
	version, err := os.ReadFile(filepath.Join(opts.Kit, "VERSION"))
	if err != nil || !isDir(filepath.Join(opts.Kit, "templates")) {
		return nil, fmt.Errorf("no mastergauge kit at %s: pass --kit", opts.Kit)
	}
	if opts.Prebuilt == "" {
		opts.Prebuilt = filepath.Join(opts.Kit, "prebuilt")
	}

	in := &installer{Options: opts, repo: repo, version: strings.TrimSpace(string(version)), w: w}
	for _, skill := range opts.Skills {
		if skill != filepath.Base(skill) || !exists(in.source("skills", skill, "SKILL.md")) {
			return nil, fmt.Errorf("unknown skill: '%s' (see skills/CATALOG.md)", skill)
		}
	}
	in.kitRel = vendoredKit
	if rel, err := filepath.Rel(repo, opts.Kit); err == nil && rel != "." && filepath.IsLocal(rel) {
		in.kitRel = filepath.ToSlash(rel)
	}

	return in, nil
}

// kitPaths finds the kit's standards/ paths in AGENTS.md. They are true in the kit; in the repo that
// adopts it the docs live inside the vendored kit. All three contexts are rewritten: link targets, link
// texts, and the code spans of the routing table, from which an agent picks the standard to open.
var kitPaths = regexp.MustCompile("(\\]\\(|\\[|`)standards/")

func (in *installer) agentFiles() error {
	const file = "AGENTS.md"
	text, err := os.ReadFile(in.source(file))
	if err != nil {
		return err
	}
	content := kitPaths.ReplaceAllString(string(text), "${1}"+in.standards())
	placed := fmt.Sprintf("%s (standards link targets, texts and code spans → %s/standards/)", file, in.kitRel)
	if err := in.write(file, []byte(content), regular, "place  "+placed); err != nil {
		return err
	}
	for _, p := range pointers {
		if err := in.write(p.file, []byte(p.content), regular, "gen    "+p.file); err != nil {
			return err
		}
	}

	return nil
}

// standards is the replacement text for the kit's standards/ folder, safe in a regexp template.
func (in *installer) standards() string {
	return strings.ReplaceAll(in.kitRel, "$", "$$") + "/standards/"
}

func (in *installer) repoFiles() error {
	const owners = ".github/CODEOWNERS"
	if err := in.placeAll([][2]string{
		{".editorconfig", ".editorconfig"},
		{".gitattributes", ".gitattributes"},
	}); err != nil {
		return err
	}
	if err := in.gitignore(); err != nil {
		return err
	}
	if err := in.placeAll([][2]string{
		{"templates/pre-commit-config.yaml", ".pre-commit-config.yaml"},
		{"templates/justfile", "justfile"},
		{"templates/dependabot.yml", ".github/dependabot.yml"},
	}); err != nil {
		return err
	}
	// GitHub reads .github/ first, so a placeholder there would switch off a CODEOWNERS kept elsewhere.
	if in.has("CODEOWNERS") || in.has("docs/CODEOWNERS") {
		in.say("skip   %s (this repo keeps one elsewhere)", owners)
	} else if err := in.place("templates/github/CODEOWNERS", owners); err != nil {
		return err
	}

	return in.placeAll([][2]string{
		{"templates/github/pull_request_template.md", ".github/PULL_REQUEST_TEMPLATE.md"},
		{"templates/SECURITY.md", "SECURITY.md"},
		{"templates/github/ISSUE_TEMPLATE/bug_report.yml", ".github/ISSUE_TEMPLATE/bug_report.yml"},
		{"templates/github/ISSUE_TEMPLATE/feature_request.yml", ".github/ISSUE_TEMPLATE/feature_request.yml"},
		{"templates/github/ISSUE_TEMPLATE/config.yml", ".github/ISSUE_TEMPLATE/config.yml"},
		{"templates/github/workflows/ci.yml", ".github/workflows/ci.yml"},
	})
}

// gitignore places the kit's .gitignore. One that exists is the team's own, so not even Force replaces it.
func (in *installer) gitignore() error {
	const file = ".gitignore"
	if !in.has(file) {
		return in.place("templates/gitignore", file)
	}
	in.say("skip   %s (exists)", file)
	// Asked without the developer's global ignore file, which protects nobody else.
	cmd := exec.Command("git", "-C", in.repo, "-c", "core.excludesFile=/dev/null", "check-ignore", "-q", "--no-index", ".env") //nolint:gosec // the repo is an argument, not a command
	var exit *exec.ExitError
	if errors.As(cmd.Run(), &exit) && exit.ExitCode() == 1 {
		in.say("note   %s does not cover .env: merge templates/gitignore into it", file)
	}

	return nil
}

// nodeNotes says what the Node gates need and package.json does not have.
func (in *installer) nodeNotes() {
	manifest, _ := os.ReadFile(in.path("package.json")) // unreadable: everything is missing
	if !bytes.Contains(manifest, []byte(`"@biomejs/biome"`)) {
		in.say("note   the lint gate needs Biome: pnpm add -D -E @biomejs/biome")
	}
	var missing []string
	for _, script := range []string{"typecheck", "test", "build"} {
		if !regexp.MustCompile(`"` + script + `"\s*:`).Match(manifest) {
			missing = append(missing, script)
		}
	}
	if len(missing) > 0 {
		in.say("note   the gates need these scripts in package.json: %s", strings.Join(missing, " "))
	}
}

func (in *installer) stackFiles() error {
	if in.reaches("pyproject.toml") || in.reaches("uv.lock") {
		in.stacks = append(in.stacks, "python")
		if err := in.place("templates/python-version", ".python-version"); err != nil {
			return err
		}
		in.say("note   merge templates/pyproject-snippet.toml into pyproject.toml")
	}
	if in.reaches("package.json") {
		in.stacks = append(in.stacks, "node")
		if err := in.placeAll([][2]string{{"templates/biome.json", "biome.json"}, {"templates/nvmrc", ".nvmrc"}}); err != nil {
			return err
		}
		in.nodeNotes()
	}
	if in.reaches("go.mod") {
		in.stacks = append(in.stacks, "go")
		if err := in.place("templates/golangci.yml", ".golangci.yml"); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(in.repo)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(entries, func(e os.DirEntry) bool { return strings.HasPrefix(e.Name(), "Dockerfile") }) {
		in.stacks = append(in.stacks, "docker")

		return in.place("templates/dockerignore", ".dockerignore")
	}

	return nil
}

const markerFile = ".mastergauge.toml"

var pinnedVersion = regexp.MustCompile(`(?m)^version[ \t]*=.*`)

func (in *installer) marker() error {
	if in.DryRun {
		in.say("would  %s", markerFile)

		return nil
	}

	info, err := os.Lstat(in.path(markerFile))
	if err == nil && info.Mode().IsRegular() {
		return in.repin()
	}
	stacks := make([]string, len(in.stacks))
	for i, stack := range in.stacks {
		stacks[i] = `"` + stack + `"`
	}
	content := fmt.Sprintf(markerTemplate, in.version, strings.Join(stacks, ","), in.kitRel)
	if ready, err := in.ready(markerFile); err != nil || !ready {
		return err
	}
	if err := save(in.path(markerFile), []byte(content), regular); err != nil {
		return err
	}
	in.say("place  %s", markerFile)

	return nil
}

// repin refreshes only the version, Force or not: level, waivers and diverge are reviewed statements a
// person wrote, not something the kit placed.
func (in *installer) repin() error {
	text, err := os.ReadFile(in.path(markerFile))
	if err != nil {
		return err
	}
	line := fmt.Sprintf("version = %q", in.version)
	updated := pinnedVersion.ReplaceAllLiteral(text, []byte(line))
	if !pinnedVersion.Match(text) {
		updated = append([]byte(line+"\n"), text...)
	}
	if err := save(in.path(markerFile), updated, regular); err != nil {
		return err
	}
	in.say("update %s (version → %s; level/waivers preserved)", markerFile, in.version)

	return nil
}

func (in *installer) nextSteps() {
	stacks := strings.Join(in.stacks, " ")
	if stacks == "" {
		stacks = "(none detected — pass the templates you need manually)"
	}
	fmt.Fprintf(in.w, nextStepsTemplate, stacks, in.kitRel)
	if in.WithHooks {
		fmt.Fprintln(in.w, "  5. Review .claude/settings.json + .claude/hooks/ (agent hooks run shell on your machine).")
	}
}

// Permissions of a new file, before the umask.
const (
	regular    = 0o666
	executable = 0o777
)

func (in *installer) placeAll(files [][2]string) error {
	for _, f := range files {
		if err := in.place(f[0], f[1]); err != nil {
			return err
		}
	}

	return nil
}

// place copies the kit's source to file.
func (in *installer) place(source, file string) error {
	info, err := os.Stat(in.source(source))
	if err != nil {
		return err
	}
	content, err := os.ReadFile(in.source(source))
	if err != nil {
		return err
	}

	return in.write(file, content, info.Mode().Perm(), "place  "+file)
}

// write puts content in file unless something is there already, and reports it with done.
func (in *installer) write(file string, content []byte, perm os.FileMode, done string) error {
	switch {
	case in.has(file) && !in.Force:
		in.say("skip   %s (exists)", file)

		return nil
	case in.DryRun:
		in.say("would  %s", file)

		return nil
	}
	if ready, err := in.ready(file); err != nil || !ready {
		return err
	}
	if err := save(in.path(file), content, perm); err != nil {
		return err
	}
	in.say("%s", done)

	return nil
}

// ready makes file safe to write, or says why it is skipped. A symlink is replaced, never written
// through: `CLAUDE.md -> AGENTS.md` is a common layout, and following it would put the pointer in
// AGENTS.md. A folder that links out of the repo is left alone.
func (in *installer) ready(file string) (bool, error) {
	name := in.path(file)
	folder := filepath.Dir(name)
	for !isDir(folder) {
		folder = filepath.Dir(folder)
	}
	root, err := filepath.EvalSymlinks(in.repo)
	if err != nil {
		return false, err
	}
	if folder, err = filepath.EvalSymlinks(folder); err != nil {
		return false, err
	}
	rel, err := filepath.Rel(root, folder)
	if err != nil {
		return false, err
	}
	if !filepath.IsLocal(rel) {
		in.say("skip   %s (its folder links outside the repo)", file)

		return false, nil
	}

	info, err := os.Lstat(name)
	switch {
	case err == nil && info.IsDir():
		in.say("skip   %s (a folder has that name)", file)

		return false, nil
	case err == nil && info.Mode()&os.ModeSymlink != 0:
		if err := os.Remove(name); err != nil {
			return false, err
		}
	}

	return true, os.MkdirAll(filepath.Dir(name), executable) //nolint:gosec // a repo folder: the umask decides
}

func (in *installer) say(format string, args ...any) { fmt.Fprintf(in.w, "  "+format+"\n", args...) }

func (in *installer) path(file string) string {
	return filepath.Join(in.repo, filepath.FromSlash(file))
}

func (in *installer) source(parts ...string) string {
	return filepath.Join(in.Kit, filepath.FromSlash(strings.Join(parts, "/")))
}

// has reports whether anything is at file, a dangling symlink included.
func (in *installer) has(file string) bool {
	_, err := os.Lstat(in.path(file))

	return err == nil
}

// reaches is has without the dangling symlinks.
func (in *installer) reaches(file string) bool { return exists(in.path(file)) }

// save writes a file of the repo. Who may read it is up to the umask, as for any file in a checkout.
func save(name string, content []byte, perm os.FileMode) error {
	return os.WriteFile(name, content, perm) //nolint:gosec // name is inside the repo, which ready() checked
}

func exists(name string) bool {
	_, err := os.Stat(name)

	return err == nil
}

func isDir(name string) bool {
	info, err := os.Stat(name)

	return err == nil && info.IsDir()
}
