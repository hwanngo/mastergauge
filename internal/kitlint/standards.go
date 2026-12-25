package kitlint

import (
	"errors"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	doneClosing    = regexp.MustCompile(`^## Definition of done\s*$`)
	numberNoPeriod = regexp.MustCompile(`^## [0-9]+ `)
	headingWithDot = regexp.MustCompile(`^#{1,6} .*[^.]\.$`)
	leakedTag      = regexp.MustCompile(`^\s*</?[A-Za-z][A-Za-z0-9_:-]*>\s*$`)
)

const (
	standardsFolder = "standards"
	checklist       = "self-audit.md"
	indexFile       = "README.md"
)

// Standards checks every document under standards/, or only the named one, against the kit's document
// template. It also lists the documents no skill leads to, which is not a failure: the router skill does.
func Standards(kit fs.FS, only string, w io.Writer) (bool, error) {
	r := &report{w: w}
	docs, err := standardsDocs(kit)
	if err != nil {
		return false, err
	}
	if only != "" {
		docs = []string{path.Join(standardsFolder, only)}
		if !isFile(kit, docs[0]) {
			r.say("No such standards doc: %s", docs[0])

			return false, nil
		}
	}
	if len(docs) == 0 {
		r.say("FAIL: standards/: no markdown docs found under standards/ — a gate that examines nothing cannot pass")

		return false, nil
	}
	covered, err := standardsInSkills(kit)
	if err != nil {
		return false, err
	}

	var orphans []string
	exempt, proseLines := 0, 0
	for _, doc := range docs {
		lines, err := readLines(kit, doc)
		if err != nil {
			return false, err
		}
		name := strings.TrimPrefix(doc, standardsFolder+"/")
		isIndex := path.Base(doc) == indexFile
		// An index and a scoring checklist have no list of gates to close with.
		if isIndex || name == checklist {
			exempt++
		} else if !anyMatch(lines, doneClosing) {
			r.fail(name, "missing a bare '## Definition of done' section")
		}
		proseLines += checkStandard(name, lines, r)
		if !isIndex && !covered[doc] {
			orphans = append(orphans, name)
		}
	}

	// Said on success and on failure: if a change makes this read less, the number shows it.
	r.say("Examined %d markdown doc(s) under standards/ (%d exempt from the 'Definition of done' rule).", len(docs), exempt)
	r.say("Scanned %d prose line(s) (fenced code stripped) for leaked generation scaffolding.", proseLines)
	if proseLines == 0 {
		r.fail("standards/", "every examined line was inside a code fence — the leaked-scaffolding rule scanned no prose")
	}
	if len(orphans) > 0 {
		r.say("note: docs with no dedicated skill (reachable via the mastergauge router):")
		for _, name := range orphans {
			r.say("  - %s", name)
		}
	}
	if r.failed {
		r.say("Standards validation failed.")

		return false, nil
	}
	r.say("Validated %d standards docs.", len(docs))

	return true, nil
}

// checkStandard applies the rules every document follows and returns how many lines of prose it read.
func checkStandard(name string, lines []string, r *report) int {
	if !strings.HasPrefix(lines[0], "# ") {
		r.fail(name, "first line is not an H1 title")
	}
	if anyMatch(lines, numberNoPeriod) {
		r.fail(name, "numbered heading without a period (use '## N. Title')")
	}
	if anyMatch(lines, headingWithDot) {
		r.fail(name, "a heading ends in a period (drop it)")
	}
	if hasUntaggedFence(lines) {
		r.fail(name, "has an untagged code fence (add a language)")
	}
	prose := proseOf(lines)
	if i := slices.IndexFunc(prose, func(l numberedLine) bool { return leakedTag.MatchString(l.text) }); i >= 0 {
		r.fail(name, "leaked generation scaffolding at line %d: %s (a bare tag line outside any code fence is never standards prose)",
			prose[i].number, prose[i].text)
	}

	return len(prose)
}

func standardsDocs(kit fs.FS) ([]string, error) {
	var docs []string
	err := fs.WalkDir(kit, standardsFolder, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() && strings.HasSuffix(name, ".md") {
			docs = append(docs, name)
		}

		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	slices.Sort(docs)

	return docs, err
}

func standardsInSkills(kit fs.FS) (map[string]bool, error) {
	files, err := fs.Glob(kit, skillFiles)
	if err != nil {
		return nil, err
	}
	docs := map[string]bool{}
	for _, file := range files {
		text, err := fs.ReadFile(kit, file)
		if err != nil {
			return nil, err
		}
		for _, doc := range standardsDoc.FindAllString(string(text), -1) {
			docs[doc] = true
		}
	}

	return docs, nil
}
