package formattouched

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// project is the project around a folder.
type project struct{ folder string }

func physicalDir(path string) (string, error) {
	folder, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}

	return filepath.Abs(folder)
}

// nearest returns the closest folder at or above p's that holds name, or nothing. In a monorepo the
// nearest package wins. It does not look outside the git repo.
func (p project) nearest(name string) string {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = p.folder
	out, _ := cmd.Output() // outside a repo the search goes up to the top
	top := strings.TrimSpace(string(out))

	for folder := p.folder; folder != filepath.Dir(folder); folder = filepath.Dir(folder) {
		if _, err := os.Stat(filepath.Join(folder, name)); err == nil { //nolint:gosec // only asks whether it exists
			return folder
		}
		if folder == top {
			break
		}
	}

	return ""
}

// hasEnvironment reports whether uv's environment is there already: the project's, a workspace's, or the
// one UV_PROJECT_ENVIRONMENT names. `uv run` creates a missing one, whatever its flags, and a hook that
// only wants to look must not leave files behind.
func (p project) hasEnvironment() bool {
	const usual = ".venv"
	name := os.Getenv("UV_PROJECT_ENVIRONMENT")
	if info, err := os.Stat(name); err == nil && info.IsDir() { //nolint:gosec // only asks whether it exists
		return true
	}
	if name == "" {
		name = usual
	}

	return p.nearest(name) != ""
}
