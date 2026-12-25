package kitlint

import (
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

var listItem = regexp.MustCompile(`^\s+-\s*\S`)

// Agents checks every subagent definition in agents/. README.md is the folder's index and the one file
// there that is not a definition.
func Agents(kit fs.FS, w io.Writer) (bool, error) {
	r := &report{w: w}
	files, err := fs.Glob(kit, "agents/*.md")
	if err != nil {
		return false, err
	}
	files = slices.DeleteFunc(files, func(file string) bool { return file == "agents/README.md" })
	if len(files) == 0 {
		r.say("No agent definitions found under agents/ — nothing to check.")

		return false, nil
	}

	seen := map[string]bool{}
	for _, file := range files {
		name := strings.TrimSuffix(path.Base(file), ".md")
		d, err := readDefinition(kit, file, name, r)
		if err != nil {
			return false, err
		}
		if d == nil {
			continue
		}
		// Claude Code finds an agent by its name and people find it by its file, so when the two differ
		// the file everyone edits is not the agent that runs.
		d.checkIdentity(name, "agent", "filename", seen, r)
		d.checkDescription(name, r)
		d.checkOptions(name, r)
		d.checkAgentBody(name, r)
		d.checkPointers(kit, name, "agent", r)
	}
	if r.failed {
		r.say("Agent validation failed.")

		return false, nil
	}
	r.say("Validated %d agents.", len(files))

	return true, nil
}

// checkOptions checks the two optional keys. Left out, each inherits from the caller. The model names are
// not checked against a list, which would reject a model newer than the list.
func (d *definition) checkOptions(file string, r *report) {
	if tools, found := d.key("tools"); found && tools == "" && !d.hasToolList() {
		r.fail(file, "'tools:' is present but empty (an agent with no tools can do nothing) — omit the key to inherit every tool")
	}
	model, found := d.key("model")
	switch {
	case found && model == "":
		r.fail(file, "'model:' is present but empty — omit the key to inherit the caller's model")
	case len(strings.Fields(model)) > 1:
		r.fail(file, "'model:' must be a single token (got '%s')", model)
	}
}

// hasToolList reports whether tools is written as a YAML list on the lines below the key.
func (d *definition) hasToolList() bool {
	i := slices.IndexFunc(d.front, func(line string) bool { return strings.HasPrefix(line, "tools:") })

	return i+1 < len(d.front) && listItem.MatchString(d.front[i+1])
}

func (d *definition) checkAgentBody(file string, r *report) {
	if strings.TrimSpace(strings.Join(d.body, "")) == "" {
		r.fail(file, "has no system prompt body (frontmatter only)")
	}
	if !anyMatch(d.body, standardsDoc) {
		r.fail(file, "body references no standards/*.md doc (an agent that routes nowhere restates instead)")
	}
	if anyMatch(d.body, driftMarker) {
		r.fail(file, "body contains TODO/FIXME/XXX")
	}
}
