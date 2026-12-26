package adopt

import (
	"bytes"
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func (in *installer) stackFiles() error {
	for _, stack := range []struct {
		name      string
		manifests []string
		setUp     func(dirs []string) error
	}{
		{"python", []string{"pyproject.toml", "uv.lock"}, in.python},
		{"node", []string{"package.json"}, in.node},
		{"go", []string{"go.mod"}, in.golang},
		{"rust", []string{"Cargo.toml"}, in.rust},
		{"docker", []string{"Dockerfile*"}, in.docker},
	} {
		dirs := in.projects(stack.manifests...)
		if len(dirs) == 0 {
			continue
		}
		in.stacks = append(in.stacks, stack.name)
		if err := stack.setUp(dirs); err != nil {
			return err
		}
	}
	const shown = 10
	if files := in.ungated(); len(files) > 0 {
		in.say("note   no gate runs %s: add its commands to justfile and .github/workflows/ci.yml",
			strings.Join(files[:min(len(files), shown)], ", "))
	}

	return nil
}

var ungatedList = regexp.MustCompile(`(?m)^ungated := "(.*)"$`)

// ungated lists the files of stacks that `just ci` fails on, having no recipe for them. The justfile
// holds the list, so one the team edited is respected, and a justfile of their own without the list says
// nothing.
func (in *installer) ungated() []string {
	text, err := os.ReadFile(in.path("justfile"))
	if err != nil {
		text, _ = os.ReadFile(in.source("templates/justfile")) // no list then
	}
	list := ungatedList.FindSubmatch(text)
	if list == nil {
		return nil
	}
	patterns := strings.Fields(string(list[1]))
	if len(in.projects("pyproject.toml")) > 0 {
		patterns = slices.DeleteFunc(patterns, func(p string) bool { return p == "requirements.txt" || p == "setup.py" })
	}
	files := in.tree(func(entry fs.DirEntry) bool { return entry.Name() == "docs" || notProject(entry) })
	files = slices.DeleteFunc(files, func(file string) bool { return !matches(file, patterns) })
	slices.Sort(files)

	return files
}

func (in *installer) rust(dirs []string) error {
	in.wire("rust", dirs)

	return nil
}

func (in *installer) python(dirs []string) error {
	for _, dir := range dirs {
		pm, lock := in.manager("pyproject.toml", dir)
		// uv looks no higher than the project.
		if err := in.pin("templates/python-version", dir+".python-version", lock); err != nil {
			return err
		}
		in.say("note   merge templates/pyproject-snippet.toml into %spyproject.toml", dir)
		in.keeps(pm, lock, "uv")
		if pm != "" && pm != "uv" {
			in.say("note   %spyproject.toml: the gates need ruff, pytest and pyright among its %s dependencies", dir, pm)
		}
	}
	in.wire("python", dirs)

	return nil
}

func (in *installer) node(dirs []string) error {
	if err := in.place("templates/biome.json", "biome.json"); err != nil {
		return err
	}
	first := ""
	for _, dir := range dirs {
		if _, lock := in.manager("package.json", dir); lock != "" {
			first = lock

			break
		}
	}
	if err := in.pin("templates/nvmrc", ".nvmrc", first); err != nil {
		return err
	}
	for _, dir := range dirs {
		file := dir + "package.json"
		manifest, _ := os.ReadFile(in.path(file)) // unreadable: everything is missing
		pm, lock := in.manager("package.json", dir)
		in.keeps(pm, lock, "pnpm")
		if !bytes.Contains(manifest, []byte(`"@biomejs/biome"`)) {
			in.say("note   %s: the lint gate needs Biome: %s @biomejs/biome", file, cmp.Or(addDev[pm], addDev["pnpm"]))
		}
		var missing []string
		for _, script := range []string{"typecheck", "test", "build"} {
			if !regexp.MustCompile(`"` + script + `"\s*:`).Match(manifest) {
				missing = append(missing, script)
			}
		}
		if len(missing) > 0 {
			in.say("note   %s: the gates need these scripts: %s", file, strings.Join(missing, " "))
		}
	}
	in.wire("node", dirs)

	return nil
}

func (in *installer) golang(dirs []string) error {
	if err := in.place("templates/golangci.yml", ".golangci.yml"); err != nil {
		return err
	}
	in.wire("go", dirs)

	return nil
}

func (in *installer) docker(dirs []string) error {
	if err := in.place("templates/dockerignore", ".dockerignore"); err != nil {
		return err
	}
	for _, dir := range dirs {
		if dir != "" && !in.has(dir+".dockerignore") {
			in.say("note   copy .dockerignore to %s if that folder is a build context", dir)
		}
	}

	return nil
}

// wire says which folders the CI job of a stack outside the repo's root has to run in.
func (in *installer) wire(job string, dirs []string) {
	const workflow = ".github/workflows/ci.yml"
	if len(dirs) == 1 && dirs[0] == "" {
		return
	}
	names := make([]string, len(dirs))
	for i, dir := range dirs {
		names[i] = cmp.Or(strings.TrimSuffix(dir, "/"), ".")
	}
	list := "dir: [" + strings.Join(names, ", ") + "]"
	if text, err := os.ReadFile(in.path(workflow)); err == nil && bytes.Contains(text, []byte(list)) {
		return
	}
	in.say("note   set %s for the %s job in %s, and its folders in .github/dependabot.yml", list, job, workflow)
}

// notProjects are folders of installed, generated and test data. Hidden folders are left out as well.
var notProjects = []string{"node_modules", "vendor", "testdata", "fixtures", "dist", "build"}

func notProject(entry fs.DirEntry) bool {
	return strings.HasPrefix(entry.Name(), ".") || slices.Contains(notProjects, entry.Name())
}

func matches(file string, patterns []string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		ok, _ := filepath.Match(pattern, filepath.Base(file))

		return ok
	})
}

// projects lists the folders holding a file that matches one of the patterns: empty for the repo's root,
// else ending in a slash. A manifest covers those below it, as a workspace does, except the ones ownProject
// names. templates/justfile looks for them the same way.
func (in *installer) projects(patterns ...string) []string {
	var dirs []string
	for _, file := range in.tree(notProject) {
		if !matches(file, patterns) {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(file)) + "/"
		if dir == "./" {
			dir = ""
		}
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	var found []string
	top := ""
	for _, dir := range slices.Compact(dirs) {
		switch {
		case len(found) == 0 || !strings.HasPrefix(dir, top):
			top = dir
		case !in.ownProject(patterns[0], dir):
			continue
		}
		found = append(found, dir)
	}

	return found
}

// lockfile is a file that shows which package manager a project uses.
type lockfile struct{ name, manager string }

// lockfiles has them by manifest, the kit's own choice first. The justfile tells them apart the same way.
var lockfiles = map[string][]lockfile{
	"pyproject.toml": {
		{"uv.lock", "uv"}, {"poetry.lock", "poetry"}, {"pdm.lock", "pdm"}, {"Pipfile.lock", "pipenv"}, {"requirements.txt", "pip"},
	},
	"package.json": {
		{"pnpm-lock.yaml", "pnpm"}, {"package-lock.json", "npm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"},
	},
	"Cargo.toml": {{"Cargo.lock", "cargo"}},
}

var addDev = map[string]string{
	"pnpm": "pnpm add -D -E", "npm": "npm install -D -E", "yarn": "yarn add -D -E", "bun": "bun add -d -E",
}

// manager returns the package manager a project uses and the file that shows it, or nothing.
func (in *installer) manager(manifest, dir string) (string, string) {
	for _, lock := range lockfiles[manifest] {
		if exists(in.path(dir + lock.name)) {
			return lock.manager, dir + lock.name
		}
	}

	return "", ""
}

// keeps says what an existing project on another manager has to do, and what a new one gets.
func (in *installer) keeps(pm, lock, standard string) {
	if pm == "" || pm == standard {
		return
	}
	in.say("note   %s: this project keeps %s, and the justfile runs on it; put it in place of %s in CI, Dependabot and pre-commit too. Why a new project gets %s, and how to move: standards/practices/dependencies.md §1",
		lock, pm, standard, standard)
}

// ownProject reports whether a manifest below another is a project of its own: it has a lockfile, or it
// is a Go module with code in it. One without code only pins tools.
func (in *installer) ownProject(manifest, dir string) bool {
	if manifest != "go.mod" {
		pm, _ := in.manager(manifest, dir)

		return pm != "" && pm != "pip" // requirements.txt is no lockfile
	}
	hasCode := false
	walk := func(name string, _ fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // what cannot be read shows no code
		}
		if strings.HasSuffix(name, ".go") {
			hasCode = true

			return fs.SkipAll
		}

		return nil
	}
	_ = filepath.WalkDir(in.path(dir), walk) // walk returns no error

	return hasCode
}

// tree lists the repo's files, links included, at most four levels down, leaving out the folders skip
// names and what cannot be read.
func (in *installer) tree(skip func(fs.DirEntry) bool) []string {
	const maxDepth = 4
	root, err := filepath.EvalSymlinks(in.repo)
	if err != nil {
		return nil
	}
	var files []string
	walk := func(name string, entry fs.DirEntry, err error) error {
		if name == root {
			return err
		}
		if err != nil {
			return nil //nolint:nilerr // an unreadable folder says nothing about the stack
		}
		rel, err := filepath.Rel(root, name)
		switch {
		case err != nil:
			return err
		case !entry.IsDir():
			files = append(files, rel)
		case strings.Count(rel, string(filepath.Separator))+1 == maxDepth || skip(entry):
			return fs.SkipDir
		}

		return nil
	}
	if err := filepath.WalkDir(root, walk); err != nil {
		return nil
	}

	return files
}
