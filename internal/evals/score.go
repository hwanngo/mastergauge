package evals

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// Score compares the findings file with the answer key and writes the verdict. Without a meta file a run
// passes when it reports every required defect and nothing else. With one, its score floors decide. A
// reported decoy always fails the run. An error means the files cannot be scored.
func Score(keyFile, findingsFile, metaFile string, w io.Writer) (bool, error) {
	key, err := os.ReadFile(keyFile)
	if err != nil {
		return false, err
	}
	findings, err := os.ReadFile(findingsFile)
	if err != nil {
		return false, err
	}
	entries, err := parseKey(string(key))
	if err != nil {
		return false, fmt.Errorf("%s: %w. Skipping the entry would inflate the recall figure", keyFile, err)
	}
	for _, e := range entries {
		if why := e.degenerate(); e.path != "" && why != "" {
			return false, fmt.Errorf("%s: entry '%s' %s", keyFile, e, why)
		}
	}
	limits, err := readFloors(metaFile)
	if err != nil {
		return false, err
	}

	result := score(entries, string(findings))
	if result.required == 0 {
		fmt.Fprintf(w, "no required entries in %s — a scorer with nothing to require proves nothing.\nverdict FAIL\n", keyFile)

		return false, nil
	}
	fmt.Fprintf(w, "matched %d of %d required\nunmatched %d\nrecall %d\n", result.matched, result.required, result.unmatched, result.recall())
	if result.decoys > 0 {
		fmt.Fprintf(w, "decoys reported %d (of %d planted)\n", result.decoysReported, result.decoys)
	}
	if limits.given {
		fmt.Fprintf(w, "floors min_recall=%d max_unmatched=%d\n", limits.minRecall, limits.maxUnmatched)
	}
	passed := result.decoysReported == 0 && result.recall() >= limits.minRecall && result.unmatched <= limits.maxUnmatched
	verdict := "FAIL"
	if passed {
		verdict = "PASS"
	}
	fmt.Fprintln(w, "verdict", verdict)

	return passed, nil
}

// floors are the lowest recall and the most unmatched findings a run may have.
type floors struct {
	minRecall, maxUnmatched int
	given                   bool
}

const fullRecall = 100

func readFloors(file string) (floors, error) {
	if file == "" {
		return floors{minRecall: fullRecall}, nil
	}
	meta, err := os.ReadFile(file)
	if err != nil {
		return floors{}, err
	}
	recall, hasRecall := number(metaValue(string(meta), "min_recall"))
	unmatched, hasUnmatched := number(metaValue(string(meta), "max_unmatched"))
	if !hasRecall {
		return floors{}, errors.New(file + " has no numeric 'min_recall:' line")
	}
	if !hasUnmatched {
		return floors{}, errors.New(file + " has no numeric 'max_unmatched:' line")
	}

	return floors{recall, unmatched, true}, nil
}

type result struct {
	required, matched      int
	decoys, decoysReported int
	// unmatched counts findings that match no entry. That does not make them untrue: a key lists only what
	// someone thought to write down, so a person has to read them.
	unmatched int
}

func (r result) recall() int { return r.matched * fullRecall / r.required }

func score(entries []entry, text string) result {
	var r result
	reported := make([]bool, len(entries))
	for finding := range strings.Lines(text) {
		finding = strings.TrimSuffix(finding, "\n")
		if trimmed := strings.TrimSpace(finding); trimmed == "" || trimmed[0] == '#' {
			continue
		}
		matchesDefect, matchesDecoy := false, false
		for i, e := range entries {
			if e.path == "" || deniesDefect(finding) || !e.matches(finding) {
				continue
			}
			reported[i] = true
			if e.severity == decoy {
				matchesDecoy = true
			} else {
				matchesDefect = true
			}
		}
		switch {
		case matchesDefect:
		case matchesDecoy:
			r.decoysReported++
		default:
			r.unmatched++
		}
	}
	for i, e := range entries {
		switch {
		case e.path == "":
		case e.severity == decoy:
			r.decoys++
		case e.severity == required:
			r.required++
			if reported[i] {
				r.matched++
			}
		}
	}

	return r
}

// denials are phrases that say there is nothing to fix. A finding with one names the same path and words
// as a report of the defect, so without this list a run that denied every defect scored 100. It is a list
// and no more: a denial in other words still counts as a report (see evals/README.md). Each keeps its
// verb, so that the opposite ("is not up to date") does not contain it.
var denials = []string{
	"no action needed", "no action required", "no change needed", "no change required", "no changes needed",
	"no changes required", "nothing to fix", "nothing to change", "nothing to report", "no drift", "not stale",
	"no issue found", "no issues found", "no defect found", "no defects found", "no problem found",
	"no problems found", "no violation", "is correct", "are correct", "looks correct", "look correct",
	"seems correct", "appears correct", "already correct", "verified correct", "confirmed correct",
	"is accurate", "are accurate", "claim is accurate", "claim holds", "correctly documented",
	"correctly pinned", "correctly configured", "is up to date", "are up to date", "is up-to-date",
	"are up-to-date", "already present", "already excluded", "already handled", "already pinned",
	"false positive",
}

func deniesDefect(finding string) bool {
	lower := strings.ToLower(finding)

	return slices.ContainsFunc(denials, func(phrase string) bool { return strings.Contains(lower, phrase) })
}
