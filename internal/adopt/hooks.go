package adopt

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	hooksDir    = ".claude/hooks"
	settings    = ".claude/settings.json"
	guardBinary = "mastergauge-hook"
)

// hooks installs the Claude Code agent hooks, the files they load, and the settings that wire them.
func (in *installer) hooks() error {
	if !in.WithHooks {
		return nil
	}
	// Without the files of lib/ a hook that loads one degrades silently.
	for _, dir := range []string{"", "lib/"} {
		names, err := filepath.Glob(in.source("hooks", dir+"*.sh"))
		if err != nil {
			return err
		}
		for _, name := range names {
			if err := in.hook(dir + filepath.Base(name)); err != nil {
				return err
			}
		}
	}
	if err := in.guards(); err != nil {
		return err
	}
	// Never replaced, Force or not: the user's own settings live there.
	if in.has(settings) {
		in.say("note   merge templates/claude-settings.json into %s", settings)

		return nil
	}

	return in.place("templates/claude-settings.json", settings)
}

func (in *installer) hook(name string) error {
	file := hooksDir + "/" + name
	if err := in.place("hooks/"+name, file); err != nil || in.DryRun {
		return err
	}
	// A hook that was already there may have lost its executable bit, so this covers skipped ones too.
	info, err := os.Stat(in.path(file))
	if err != nil || !info.Mode().IsRegular() {
		return nil //nolint:nilerr // nothing was placed: ready() has said why
	}
	const execute = 0o111

	return os.Chmod(in.path(file), info.Mode().Perm()|execute)
}

// guards puts the Go guards beside the bash ones, which then hand over to them: built from the kit's
// source where Go is installed, else the prebuilt binary of the npm package. With neither, the bash
// guards do the work themselves. Replaced on every run, so a new pin never keeps an old binary.
func (in *installer) guards() error {
	const (
		dir  = hooksDir + "/bin"
		file = dir + "/" + guardBinary
	)
	prebuilt := filepath.Join(in.Prebuilt, guardBinary+"-"+runtime.GOOS+"-"+runtime.GOARCH)
	_, goErr := exec.LookPath("go")
	build := goErr == nil && isDir(in.source("cmd", guardBinary))

	from := "prebuilt"
	if build {
		from = "built from the kit's source"
	} else if versionOf(prebuilt) != in.version {
		in.say("note   using the bash guards (install Go and re-run for the stricter Go ones)")

		return nil
	}
	if in.DryRun {
		in.say("would  %s (%s)", file, from)

		return nil
	}
	if ready, err := in.ready(file); err != nil || !ready {
		return err
	}
	// Written as a new file: a guard may be running from the old one.
	if err := os.Remove(in.path(file)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if build {
		if err := in.build(in.path(file)); err != nil {
			in.say("note   the Go guards did not build, using the bash ones (see: cd %s && go build ./cmd/%s)", in.kitRel, guardBinary)

			return nil //nolint:nilerr // the bash guards work without it
		}
	} else if err := copyExecutable(prebuilt, in.path(file)); err != nil {
		return err
	}
	// The folder ignores itself: a binary runs on one platform only, so it must not reach a teammate
	// through git.
	if err := save(in.path(dir+"/.gitignore"), []byte("*\n"), regular); err != nil {
		return err
	}
	in.say("place  %s (%s)", file, from)

	return nil
}

// versionOf returns what the binary says it is, or nothing when it does not run on this machine.
func versionOf(binary string) string {
	out, err := exec.Command(binary, "--version").Output()
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(out))
}

func (in *installer) build(out string) error {
	//nolint:gosec // the kit's own source and version, built into the repo being set up
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false",
		"-ldflags", "-s -w -X main.version="+in.version, "-o", out, "./cmd/"+guardBinary)
	cmd.Dir = in.Kit
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")

	return cmd.Run()
}

func copyExecutable(from, to string) error {
	content, err := os.ReadFile(from)
	if err != nil {
		return fmt.Errorf("read the prebuilt guard: %w", err)
	}

	return save(to, content, executable)
}
