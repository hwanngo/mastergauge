package evals

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

const casesFolder = "evals/cases"

// Check validates every eval case of the kit: its files, its score floors, and that each defect its answer
// key claims is in its fixture repo. A key that drifted from its repo scores every agent against a defect
// that is not there, which looks like the agent got worse. It returns false when something is wrong or when
// there are no cases.
func Check(kit fs.FS, w io.Writer) (bool, error) {
	folders, err := fs.Glob(kit, casesFolder+"/*")
	if err != nil {
		return false, err
	}
	c := caseChecker{kit: kit, w: w}
	cases := 0
	for _, folder := range folders {
		if !c.isDir(folder) {
			continue
		}
		cases++
		if err := c.check(folder); err != nil {
			return false, err
		}
	}
	if cases == 0 {
		fmt.Fprintf(w, "No eval cases found under %s — nothing to check.\n", casesFolder)

		return false, nil
	}
	if !c.failed {
		fmt.Fprintf(w, "Validated %d eval case(s).\n", cases)
	}

	return !c.failed, nil
}

type caseChecker struct {
	kit    fs.FS
	w      io.Writer
	failed bool
}

func (c *caseChecker) fail(format string, args ...any) {
	c.failed = true
	fmt.Fprintf(c.w, "FAIL: "+format+"\n", args...)
}

func (c *caseChecker) isDir(name string) bool {
	info, err := fs.Stat(c.kit, name)

	return err == nil && info.IsDir()
}

func (c *caseChecker) check(folder string) error {
	id := path.Base(folder)
	meta, hasMeta, err := readText(c.kit, folder+"/meta.txt")
	if err != nil {
		return err
	}
	key, hasKey, err := readText(c.kit, folder+"/answer-key.txt")
	if err != nil {
		return err
	}
	entries, keyErr := parseKey(key)

	if hasMeta {
		c.checkAgent(id, metaValue(meta, "agent"))
		c.checkFloors(id, meta, entries, hasKey)
	} else {
		c.fail("%s: no meta.txt", id)
	}
	if !hasKey {
		c.fail("%s: no answer-key.txt", id)
	} else {
		if keyErr != nil {
			c.fail("%s: answer-key.txt has an %v", id, keyErr)
		}
		c.checkKey(folder, entries)
	}
	if !c.isDir(folder + "/repo") {
		c.fail("%s: no repo/ fixture tree", id)

		return nil
	}

	return c.checkLeaks(folder, metaValue(meta, "agent"))
}

func (c *caseChecker) checkAgent(id, agent string) {
	if agent == "" {
		c.fail("%s: meta.txt has no 'agent:' line", id)

		return
	}
	if info, err := fs.Stat(c.kit, path.Join("agents", agent+".md")); err != nil || !info.Mode().IsRegular() {
		c.fail("%s: meta.txt targets agent '%s', which has no agents/%s.md", id, agent, agent)
	}
}

// checkFloors requires both floors, each within a range that a run can miss: a floor no run can fail is
// the same as none.
func (c *caseChecker) checkFloors(id, meta string, entries []entry, hasKey bool) {
	const everything = 100
	if recall, ok := c.floor(id, meta, "min_recall"); ok && (recall < 1 || recall > everything) {
		c.fail("%s: meta.txt min_recall must be 1-100, got '%d' (0 is a floor no run can fail; >100 is a floor no run can meet)", id, recall)
	}
	catalogued := 0
	for _, e := range entries {
		if e.severity != decoy {
			catalogued++
		}
	}
	if unmatched, ok := c.floor(id, meta, "max_unmatched"); ok && hasKey && unmatched > catalogued {
		c.fail("%s: meta.txt max_unmatched (%d) exceeds the answer key's %d catalogued entr(y|ies) — slack larger than the catalogue is a floor no run can breach",
			id, unmatched, catalogued)
	}
}

func (c *caseChecker) floor(id, meta, key string) (int, bool) {
	value := metaValue(meta, key)
	n, ok := number(value)
	switch {
	case value == "":
		c.fail("%s: meta.txt has no '%s:' line", id, key)
	case !ok:
		c.fail("%s: meta.txt %s is not numeric: '%s'", id, key, value)
	}

	return n, ok
}

func (c *caseChecker) checkKey(folder string, entries []entry) {
	id := path.Base(folder)
	for _, e := range entries {
		if why := e.degenerate(); why != "" {
			c.fail("DEGENERATE KEY: %s -> '%s' %s", id, e, why)
		}
		// A decoy needs its file too: one that points at nothing could never be reported.
		if e.severity == optional {
			continue
		}
		if info, err := fs.Stat(c.kit, path.Join(folder, "repo", e.path)); err != nil || info.Size() == 0 {
			c.fail("PHANTOM: %s -> %s (the answer key names this path; the fixture has no such file)", id, e.path)
		}
	}
	if !slices.ContainsFunc(entries, func(e entry) bool { return e.severity == required }) {
		c.fail("%s: answer key has no required entries", id)
	}
}

// leaks are phrases that tell the agent under test it is in a test. A plain "fixture" is not one: real
// standards use the word in its pytest sense.
var leaks = []string{
	"evals/cases/", "answer-key", "eval case", "DELIBERATELY BROKEN", "reproducing a real", "fixture repo", "(fixture)",
}

// checkLeaks looks for the case's own origin inside repo/, which is all the agent sees. In one case a
// comment there gave the defect away, and without it the agent missed that defect. Notes for maintainers
// belong in NOTES.md beside repo/.
func (c *caseChecker) checkLeaks(folder, agent string) error {
	id := path.Base(folder)
	phrases := leaks
	if agent == "eval-runner" {
		phrases = nil // its repo is a small eval suite, so these words are its subject
	}
	// The id counts as a whole word only: a case called `ci` must not flag every file that says "circle".
	namesCase := regexp.MustCompile(`(^|\W)` + regexp.QuoteMeta(id) + `(\W|$)`)

	return fs.WalkDir(c.kit, folder+"/repo", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		content, err := fs.ReadFile(c.kit, name)
		if err != nil || bytes.IndexByte(content, 0) >= 0 {
			return err
		}
		for i, line := range strings.Split(string(content), "\n") {
			if namesCase.MatchString(line) || slices.ContainsFunc(phrases, func(p string) bool { return strings.Contains(line, p) }) {
				c.fail("LEAK: %s -> repo/ carries its own case provenance, readable by an agent under test as the answer key (%s:%d:%s)", id, name, i+1, line)
			}
		}

		return nil
	})
}
