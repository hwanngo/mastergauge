package kitlint

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// definition is a Markdown file that starts with YAML frontmatter: a skill or an agent. The YAML is read
// line by line, for the few keys these checks need.
type definition struct {
	folder string
	front  []string
	body   []string
	name   string
	// rawDescription is the YAML value as written, description the same without its quotes.
	rawDescription, description string
}

var (
	frontRule    = regexp.MustCompile(`^---\s*$`)
	specName     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	opensWithUse = regexp.MustCompile(`(?i)^use `)
	standardsDoc = regexp.MustCompile(`standards/[A-Za-z0-9/_-]+\.md`)
	driftMarker  = regexp.MustCompile(`\b(TODO|FIXME|XXX)\b`)
)

const (
	maxName        = 64
	minDescription = 40
	maxDescription = 1024
)

// readDefinition parses file, or reports why it cannot and returns nil.
func readDefinition(kit fs.FS, file, name string, r *report) (*definition, error) {
	lines, err := readLines(kit, file)
	if err != nil {
		return nil, err
	}
	if lines[0] != "---" {
		r.fail(name, "missing opening '---' frontmatter")

		return nil, nil //nolint:nilnil // reported, nothing to check
	}

	d := &definition{folder: path.Dir(file)}
	rules := 0
	for _, line := range lines {
		switch {
		case frontRule.MatchString(line):
			rules++
		case rules == 1:
			d.front = append(d.front, line)
		default:
			d.body = append(d.body, line)
		}
	}
	const opensAndCloses = 2
	if rules < opensAndCloses {
		r.fail(name, "frontmatter not closed")

		return nil, nil //nolint:nilnil // reported, nothing to check
	}
	d.name, _ = d.key("name")
	d.rawDescription, _ = d.key("description")
	d.description = unquote(d.rawDescription)

	return d, nil
}

// key returns the value of a top-level key, and whether the key is there.
func (d *definition) key(name string) (value string, found bool) {
	for _, line := range d.front {
		if rest, ok := strings.CutPrefix(line, name+":"); ok {
			return strings.TrimSpace(rest), true
		}
	}

	return "", false
}

// unquote removes the pair of quotes around a YAML value. `"…\"` has none: its last quote is escaped, so
// the value never ends.
func unquote(value string) string {
	const pair = 2
	if len(value) < pair || value[0] != value[len(value)-1] {
		return value
	}
	switch value[0] {
	case '"':
		if strings.HasSuffix(value, `\"`) {
			return value
		}
	case '\'':
	default:
		return value
	}

	return value[1 : len(value)-1]
}

// checkIdentity checks the name against file, the name the definition is found by on disk.
func (d *definition) checkIdentity(file, kind, place string, seen map[string]bool, r *report) {
	if d.name == "" {
		r.fail(file, "frontmatter has no 'name:'")

		return
	}
	if d.name != file {
		r.fail(file, "name '%s' != %s '%s'", d.name, place, file)
	}
	if seen[d.name] {
		r.fail(file, "duplicate %s name '%s'", kind, d.name)
	}
	seen[d.name] = true
	if !specName.MatchString(d.name) {
		r.fail(file, "name '%s' not spec-valid (lowercase/digits/single-hyphen)", d.name)
	}
	if n := utf8.RuneCountInString(d.name); n > maxName {
		r.fail(file, "name too long (%d chars; max %d)", n, maxName)
	}
}

// checkDescription checks the text an agent matches on when it decides whether to use the definition.
func (d *definition) checkDescription(file string, r *report) {
	length := utf8.RuneCountInString(d.description)
	switch {
	case d.rawDescription == "":
		r.fail(file, "frontmatter has no 'description:'")
	case length == 0:
		r.fail(file, "'description:' is present but empty")
	case length < minDescription:
		r.fail(file, "description too short (%d chars; need >=%d)", length, minDescription)
	case length > maxDescription:
		r.fail(file, "description too long (%d chars; max %d)", length, maxDescription)
	}
	// Unquoted, YAML reads either as a nested key: the text is cut short or the file does not load.
	if d.rawDescription == d.description && (strings.Contains(d.description, ": ") || strings.HasSuffix(d.description, ":")) {
		r.fail(file, "unquoted 'description:' contains ': ' or ends with ':' (invalid YAML plain scalar) — wrap the value in double quotes")
	}
	if length > 0 && !opensWithUse.MatchString(d.description) {
		r.fail(file, "description should open with 'Use …' (trigger phrasing, not a summary)")
	}
}

func (d *definition) checkPointers(kit fs.FS, file, kind string, r *report) {
	for _, pointer := range pointers(d.body) {
		if !resolves(kit, d.folder, pointer) {
			r.fail(file, "pointer '%s' resolves from neither the %s directory nor the repo root (a path leaving the repo is refused, not resolved)", pointer, kind)
		}
	}
}
