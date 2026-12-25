// Package evals checks the eval cases under evals/cases/ and scores an agent's findings against a case's
// answer key. Neither calls a model.
package evals

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
)

type severity string

const (
	// required entries are the defects an agent must report.
	required severity = "required"
	// optional ones it may report or not: true, but a matter of taste.
	optional severity = "optional"
	// a decoy looks like a defect and is not, so reporting it is wrong.
	decoy severity = "decoy"
)

// entry is one line of an answer key: severity|path|substring. A finding matches when it contains both
// the path and the substring.
type entry struct {
	severity  severity
	path      string
	substring string
}

func (e entry) String() string { return string(e.severity) + "|" + e.path + "|" + e.substring }

func (e entry) matches(finding string) bool {
	return strings.Contains(finding, e.path) && strings.Contains(finding, e.substring)
}

// degenerate says why the entry measures nothing, or returns nothing. Such an entry matches every finding
// that names the file, so the score could not fall below it.
func (e entry) degenerate() string {
	switch {
	case e.substring == "":
		return "has an empty substring, so it matches every findings line that names the path and its recall can never fail"
	case strings.Contains(e.path, e.substring):
		return "has a substring contained in its own path, so any line naming the file satisfies it unconditionally — it measures nothing"
	default:
		return ""
	}
}

// parseKey reads an answer key. Blank lines, indented lines and # comments are skipped; a severity it does
// not know is an error, since dropping the entry would raise the score. The entries it could read are
// returned with the error.
func parseKey(text string) ([]entry, error) {
	const fields = 3
	var (
		entries  []entry
		problems []error
	)
	for line := range strings.Lines(text) {
		parts := append(strings.SplitN(strings.TrimSuffix(line, "\n"), "|", fields), "", "")
		e := entry{severity(parts[0]), parts[1], parts[2]}
		switch {
		case parts[0] == "" || strings.ContainsAny(parts[0][:1], "# \t\r\v\f"):
		case e.severity != required && e.severity != optional && e.severity != decoy:
			problems = append(problems, fmt.Errorf("unknown severity '%s' (want required, optional or decoy)", e.severity))
		default:
			entries = append(entries, e)
		}
	}

	return entries, errors.Join(problems...)
}

// metaValue returns the value of a `key: value` line, or nothing.
func metaValue(meta, key string) string {
	for line := range strings.Lines(meta) {
		if rest, ok := strings.CutPrefix(line, key+":"); ok {
			value, _, _ := strings.Cut(strings.TrimLeft(strings.TrimSuffix(rest, "\n"), " "), ":")

			return value
		}
	}

	return ""
}

var digits = regexp.MustCompile(`^[0-9]+$`)

func number(value string) (int, bool) {
	n, err := strconv.Atoi(value)

	return n, err == nil && digits.MatchString(value)
}

func readText(files fs.FS, name string) (text string, found bool, err error) {
	content, err := fs.ReadFile(files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}

	return string(content), err == nil, err
}
