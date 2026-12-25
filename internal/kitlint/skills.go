package kitlint

import (
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

const skillFiles = "skills/*/SKILL.md"

// router is the skill that leads to the others. It has no single standard, so the template's sections do
// not apply to it.
const router = "mastergauge"

var (
	metadataVersion = regexp.MustCompile(`^\s+version:\s*(.*?)\s*$`)
	fullStandard    = regexp.MustCompile(`Full standards?:`)
	doneSection     = regexp.MustCompile(`^## Done`)
	strayTag        = regexp.MustCompile(`^</?[a-z_]+>$`)
)

// Skills checks every skill, or only the named one, against the Agent Skills spec and the kit's template.
func Skills(kit fs.FS, only string, w io.Writer) (bool, error) {
	r := &report{w: w}
	files, err := fs.Glob(kit, skillFiles)
	if err != nil {
		return false, err
	}
	if only != "" {
		files = []string{path.Join("skills", only, "SKILL.md")}
		if !isFile(kit, files[0]) {
			r.say("No such skill: %s", files[0])

			return false, nil
		}
	}
	if len(files) == 0 {
		r.say("No skills found under skills/ — nothing to check.")

		return false, nil
	}

	folders, err := fs.Glob(kit, "skills/*")
	if err != nil {
		return false, err
	}
	for _, folder := range folders {
		if info, err := fs.Stat(kit, folder); err == nil && info.IsDir() && !isFile(kit, folder+"/SKILL.md") {
			r.fail(path.Base(folder), "no SKILL.md in this directory, so no agent can load it")
		}
	}

	version, _ := fs.ReadFile(kit, "VERSION") // without one there is nothing to compare with
	seen := map[string]bool{}
	for _, file := range files {
		name := path.Base(path.Dir(file))
		d, err := readDefinition(kit, file, name, r)
		if err != nil {
			return false, err
		}
		if d == nil {
			continue
		}
		d.checkIdentity(name, "skill", "directory", seen, r)
		d.checkDescription(name, r)
		d.checkMetadata(name, strings.TrimSpace(string(version)), r)
		if d.name != router {
			d.checkSections(name, r)
		}
		d.checkSkillBody(name, r)
		d.checkPointers(kit, name, "skill", r)
	}
	if r.failed {
		r.say("Skill validation failed.")

		return false, nil
	}
	r.say("Validated %d skills.", len(files))

	return true, nil
}

// checkMetadata: a skill copied out of the kit must still say which release it came from.
func (d *definition) checkMetadata(file, kitVersion string, r *report) {
	if _, found := d.key("license"); !found {
		r.fail(file, "frontmatter has no 'license:'")
	}
	i := slices.IndexFunc(d.front, metadataVersion.MatchString)
	if i < 0 {
		r.fail(file, "frontmatter has no 'metadata.version:'")

		return
	}
	version := metadataVersion.FindStringSubmatch(d.front[i])[1]
	if version != "" && kitVersion != "" && version != kitVersion {
		r.fail(file, "metadata.version '%s' != repo VERSION '%s'", version, kitVersion)
	}
}

func (d *definition) checkSections(file string, r *report) {
	if !anyMatch(d.body, fullStandard) {
		r.fail(file, "missing 'Full standard:' pointer to its standards/*.md doc")
	}
	if !anyMatch(d.body, doneSection) {
		r.fail(file, "missing the '## Done' closer")
	}
	first := "none"
	if i := slices.IndexFunc(d.body, func(line string) bool { return strings.HasPrefix(line, "## ") }); i >= 0 {
		first = strings.TrimSpace(d.body[i])
	}
	if first != "## Always" {
		r.fail(file, "first section must be '## Always' (got '%s')", first)
	}
}

func (d *definition) checkSkillBody(file string, r *report) {
	if hasUntaggedFence(d.body) {
		r.fail(file, "has an untagged code fence (add a language)")
	}
	if !anyMatch(d.body, standardsDoc) {
		r.fail(file, "body references no standards/*.md doc")
	}
	if i := slices.IndexFunc(d.body, strayTag.MatchString); i >= 0 {
		r.fail(file, "body contains a stray tag line '%s' (leaked scaffolding)", d.body[i])
	}
	if anyMatch(d.body, driftMarker) {
		r.fail(file, "body contains TODO/FIXME/XXX")
	}
}
