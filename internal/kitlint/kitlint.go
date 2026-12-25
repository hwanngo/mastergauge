// Package kitlint audits the files the kit is made of: skills, agent definitions and standards. Every
// check reads the kit through an fs.FS rooted at its top folder and writes what it finds to a writer. It
// returns false when something is wrong, and also when it found nothing to examine: a check that read
// nothing has proved nothing.
package kitlint

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// report collects the findings of one run.
type report struct {
	w      io.Writer
	failed bool
}

func (r *report) fail(name, format string, args ...any) {
	r.failed = true
	r.say("FAIL: "+name+": "+format, args...)
}

func (r *report) say(format string, args ...any) { fmt.Fprintf(r.w, format+"\n", args...) }

func isFile(kit fs.FS, name string) bool {
	info, err := fs.Stat(kit, name)

	return err == nil && info.Mode().IsRegular()
}

func readLines(kit fs.FS, name string) ([]string, error) {
	text, err := fs.ReadFile(kit, name)

	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n"), err
}

func anyMatch(lines []string, pattern *regexp.Regexp) bool {
	return slices.ContainsFunc(lines, pattern.MatchString)
}

var bareFence = regexp.MustCompile("^\\s*```\\s*$")

// hasUntaggedFence reports a code block that does not name its language.
func hasUntaggedFence(lines []string) bool {
	open := false
	for _, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}
		open = !open
		if open && bareFence.MatchString(line) {
			return true
		}
	}

	return false
}

type numberedLine struct {
	number int
	text   string
}

// proseOf returns the lines outside code blocks. A block closes only on the kind of marker that opened
// it, so a ~~~ line shown inside a ``` block does not close that block.
func proseOf(lines []string) []numberedLine {
	var prose []numberedLine
	fence := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		marker := ""
		for _, m := range []string{"```", "~~~"} {
			if strings.HasPrefix(trimmed, m) {
				marker = m
			}
		}
		switch {
		case marker != "" && fence == "":
			fence = marker
		case marker != "" && fence == marker:
			fence = ""
		case marker == "" && fence == "":
			prose = append(prose, numberedLine{i + 1, line})
		}
	}

	return prose
}

var (
	webAddress = regexp.MustCompile(`https?://\S+`)
	linkLabel  = regexp.MustCompile(`\[[^\]]*\]\(`)
	notInPath  = regexp.MustCompile(`[^A-Za-z0-9_.,{}*?/~-]+`)
)

// pointers returns the .md files the prose refers to, sorted. Web addresses and link labels are not
// references, and a path with glob or brace characters ('standards/*.md') is a pattern. A bare name in a
// sentence ('recorded in CHANGELOG.md') does count: nothing in the text tells it from a real pointer.
func pointers(lines []string) []string {
	var found []string
	for _, line := range proseOf(lines) {
		text := webAddress.ReplaceAllString(line.text, " ")
		text = linkLabel.ReplaceAllString(text, " (")
		for _, token := range notInPath.Split(text, -1) {
			token = strings.TrimRight(token, ".,")
			if strings.HasSuffix(token, ".md") && !strings.ContainsAny(token, "*?{},") {
				found = append(found, token)
			}
		}
	}
	slices.Sort(found)

	return slices.Compact(found)
}

// resolves reports whether pointer names a file of the kit, seen from folder or from the kit's root. A
// path that leaves the kit names none, since a file the kit does not own must not decide the verdict.
func resolves(kit fs.FS, folder, pointer string) bool {
	return isFile(kit, path.Join(folder, pointer)) || (!path.IsAbs(pointer) && isFile(kit, path.Clean(pointer)))
}
