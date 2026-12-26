// Package formattouched formats the file an agent has just written, with the formatter the project itself
// uses. The project's own copy comes first: `uv add --dev ruff` and `pnpm add -D @biomejs/biome` put
// nothing on PATH. Every outcome but "already formatted" is reported, because a formatter that does
// nothing in silence looks the same as one that worked. See hooks/README.md.
package formattouched

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Report is what to tell: User about the setup, Agent about the file having changed.
type Report struct {
	User, Agent string
}

// Run formats path when its type has a formatter.
func Run(path, session string) Report {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Report{}
	}
	if slices.Contains(strings.Split(filepath.ToSlash(filepath.Dir(path)), "/"), ".mastergauge") {
		return Report{User: "mastergauge: " + path + " is inside the pinned .mastergauge submodule — NOT formatted (formatting it would dirty the pin)."}
	}
	find := finders[filepath.Ext(path)]
	if find == nil {
		return Report{}
	}
	folder, err := physicalDir(path)
	if err != nil {
		return Report{}
	}

	tool, missing := find(project{folder})
	if tool == nil {
		if missing.advice == "" || !firstTime(session, missing.language) {
			return Report{}
		}

		return Report{User: "mastergauge: " + fmt.Sprintf(missing.advice, path)}
	}

	return tool.apply(path)
}

// formatter is a tool the project has. Format and fix are separate runs because a failure means different
// things: a formatter that fails did not do its job, while a linter that fails has only found something
// it cannot fix, as it does in ordinary code.
type formatter struct {
	name        string
	command     []string
	format, fix []string
	after       []string // arguments that follow the file
}

// missing says how to install the formatter. The advice takes the path of the file.
type missing struct{ language, advice string }

func (f *formatter) apply(path string) Report {
	before, readErr := os.ReadFile(path)
	output, code := f.run(f.format, path)
	if f.fix != nil {
		_, _ = f.run(f.fix, path)
	}
	if code != 0 {
		return Report{User: fmt.Sprintf(
			"mastergauge: %s FAILED on %s (exit %d) — the file was NOT formatted. Run it yourself to see the full report.\n%s",
			f.name, path, code, firstLines(output))}
	}
	if after, err := os.ReadFile(path); readErr == nil && (err != nil || !bytes.Equal(before, after)) {
		return Report{Agent: fmt.Sprintf(
			"mastergauge: %s was reformatted on disk by %s after your edit. Re-read it before making further edits to it — your in-context copy is stale.",
			path, f.name)}
	}

	return Report{}
}

func (f *formatter) run(step []string, path string) (output string, code int) {
	args := slices.Concat(f.command[1:], step, []string{path}, f.after)
	out, err := exec.Command(f.command[0], args...).CombinedOutput() //nolint:gosec // the project's own formatter
	if err == nil {
		return string(out), 0
	}
	// The codes a shell gives to a signal and to a command that would not start.
	const signalled, notStarted = 128, 126
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return err.Error(), notStarted
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return string(out), signalled + int(status.Signal())
	}

	return string(out), exit.ExitCode()
}

// firstLines is enough of a report to name the cause without filling the transcript.
func firstLines(report string) string {
	const most = 4
	lines := slices.DeleteFunc(strings.Split(report, "\n"), func(line string) bool { return strings.TrimSpace(line) == "" })

	return strings.Join(lines[:min(most, len(lines))], "\n")
}

var finders = map[string]func(project) (*formatter, missing){
	".py": ruff,
	".ts": biome, ".tsx": biome, ".js": biome, ".jsx": biome, ".mjs": biome, ".cjs": biome, ".json": biome, ".jsonc": biome,
	".go": gofumpt,
}

func ruff(p project) (*formatter, missing) {
	root := p.nearest("pyproject.toml")
	if root == "" {
		root = p.nearest("uv.lock")
	}
	// ruff ignores its own excludes for a file named on the command line, and would rewrite generated and
	// vendored code that the project keeps out of formatting.
	f := &formatter{format: []string{"format"}, fix: []string{"check", "--fix"}, after: []string{"--force-exclude"}}
	own := filepath.Join(root, ".venv", "bin", "ruff")
	uv := []string{"uv", "run", "--quiet", "--no-sync", "--project", root, "ruff"}
	switch {
	case root != "" && runnable(own):
		f.name, f.command = own, []string{own}
	case root != "" && p.hasEnvironment() && works(uv):
		f.name, f.command = "uv run ruff", uv
	case runnable("ruff"):
		f.name, f.command = "ruff (on PATH)", []string{"ruff"}
	default:
		return nil, missing{"py", "no ruff available, so %s was NOT formatted. Install it the standard way: uv add --dev ruff, or uv sync if the project already lists it; on another package manager, the same with that one (hard rule 2 — ruff is the Python formatter/linter this repo's justfile and CI run)."}
	}

	return f, missing{}
}

func biome(p project) (*formatter, missing) {
	root := p.nearest("package.json")
	f := &formatter{format: []string{"format", "--write"}, fix: []string{"check", "--write"}}
	own := filepath.Join(root, "node_modules", ".bin", "biome")
	pnpm := []string{"pnpm", "--dir", root, "exec", "biome"}
	switch {
	case root != "" && runnable(own):
		f.name, f.command = own, []string{own}
	case root != "" && works(pnpm):
		f.name, f.command = "pnpm exec biome", pnpm
	case runnable("biome"):
		f.name, f.command = "biome (on PATH)", []string{"biome"}
	case root == "":
		return nil, missing{} // a stray JSON or JS file, not a Node project
	default:
		return nil, missing{"node", "no Biome available, so %s was NOT formatted. Install it the standard way: pnpm add -D @biomejs/biome, or the same with the package manager this project uses (hard rule 2 — Biome is the TS/JS formatter/linter this repo's justfile and CI run)."}
	}

	return f, missing{}
}

func gofumpt(project) (*formatter, missing) {
	if !runnable("gofumpt") {
		return nil, missing{"go", "gofumpt is not installed, so %s was NOT formatted. Install it with: go install mvdan.cc/gofumpt@latest (it is the Go formatter this repo's justfile and CI run)."}
	}

	return &formatter{name: "gofumpt", command: []string{"gofumpt"}, format: []string{"-w"}}, missing{}
}

func runnable(command string) bool {
	_, err := exec.LookPath(command)

	return err == nil
}

func works(command []string) bool {
	args := append(slices.Clone(command[1:]), "--version")

	return exec.Command(command[0], args...).Run() == nil //nolint:gosec // uv or pnpm, asked for the project's tool
}

// firstTime reports whether this session has not been told yet. A missing formatter is a setup problem, so
// it is said once per language, not on every edit.
func firstTime(session, language string) bool {
	if session == "" {
		session = "nosession"
	}
	name := "mastergauge-fmt." + strings.ReplaceAll(session, "/", "_") + "." + language
	flag := filepath.Join(os.TempDir(), name)
	if _, err := os.Stat(flag); err == nil {
		return false
	}
	const private = 0o600
	_ = os.WriteFile(flag, nil, private) // said again next time, when it cannot be written

	return true
}
