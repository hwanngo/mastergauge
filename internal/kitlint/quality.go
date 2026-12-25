package kitlint

import (
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

var (
	boilerplate = regexp.MustCompile(`^use when working with this skill`)
	vagueVerb   = regexp.MustCompile(`^use when (working with|handling|handle|managing|manage|processing|process)`)
)

// SkillQuality warns about descriptions that are valid but choose badly: a vague verb, or an opening that
// other skills share. Whether a warning matters is a judgement, so warnings do not fail the run.
func SkillQuality(kit fs.FS, w io.Writer) (bool, error) {
	r := &report{w: w}
	files, err := fs.Glob(kit, skillFiles)
	if err != nil {
		return false, err
	}
	if len(files) == 0 {
		r.say("quality-gate: no %s found — nothing was examined, so this is not a pass", skillFiles)

		return false, nil
	}

	descriptions := make([]string, len(files))
	uses := map[string]int{}
	for i, file := range files {
		lines, err := readLines(kit, file)
		if err != nil {
			return false, err
		}
		descriptions[i] = strings.ToLower(unquote(frontValue(lines, "description")))
		uses[openingOf(descriptions[i])]++
	}

	warnings := 0
	for i, file := range files {
		description, name := descriptions[i], path.Base(path.Dir(file))
		if description == "" {
			continue
		}
		warn := func(format string, args ...any) {
			warnings++
			r.say("WARN: "+name+": "+format, args...)
		}
		if boilerplate.MatchString(description) {
			warn("generic boilerplate opening")
		}
		if vagueVerb.MatchString(description) {
			warn("vague main verb (work with / handle / manage / process) — name concrete triggers")
		}
		if opening := openingOf(description); uses[opening] > 1 {
			warn("first-5-word opening duplicated across skills: %q", opening)
		}
	}
	r.say("quality-gate (advisory — warnings never fail the build): examined %d skill(s), %d warning(s)", len(files), warnings)

	return true, nil
}

func openingOf(description string) string {
	const words = 5
	fields := strings.Fields(description)

	return strings.Join(fields[:min(words, len(fields))], " ")
}

// frontValue returns the value of the first frontmatter line with key, at any depth.
func frontValue(lines []string, key string) string {
	rules := 0
	for _, line := range lines {
		if frontRule.MatchString(line) {
			rules++

			continue
		}
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), key+":"); ok && rules == 1 {
			return strings.TrimSpace(rest)
		}
	}

	return ""
}
