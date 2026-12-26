package adopt

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

const (
	workflowFile     = ".github/workflows/ci.yml"
	workflowTemplate = "templates/github/workflows/ci.yml"
	writtenByInit    = "# Written by mastergauge init"
)

// workflow is the CI workflow of the repo, with only the jobs its projects need.
type workflow struct {
	isNew  bool // false: the repo has one, which stays as it is
	jobs   []ciJob
	hashes string // for the marker, until it is written there
}

type ciJob struct{ name, manager, folders string }

// templateJobs names the jobs of the CI template by package manager. The others are in ci-jobs/.
var templateJobs = map[string]string{"uv": "python", "pnpm": "node", "go": "go", "cargo": "rust"}

// ciJob adds a job for the projects in dirs, or one for each package manager when they use several.
// standard is the manager of a project that shows none; without a manifest there is no choice.
func (in *installer) ciJob(stack, manifest, standard string, dirs []string) {
	var managers []string
	byManager := map[string][]string{}
	for _, dir := range dirs {
		pm, _ := in.manager(manifest, dir)
		if pm == "" {
			pm = standard
		}
		if !slices.Contains(managers, pm) {
			managers = append(managers, pm)
		}
		byManager[pm] = append(byManager[pm], dir)
	}
	for _, pm := range managers {
		name := stack
		if len(managers) > 1 {
			name += "-" + pm
		}
		in.wire(name, byManager[pm])
		in.ci.jobs = append(in.ci.jobs, ciJob{name, pm, folders(byManager[pm])})
	}
}

// wire says which folders the CI job of a stack outside the repo's root has to run in.
func (in *installer) wire(job string, dirs []string) {
	var text string
	if !in.ci.isNew {
		content, _ := os.ReadFile(in.path(workflowFile)) // unreadable: it has no job
		text = "\n" + string(content)
	}
	if strings.Contains(text, "\n"+writtenByInit) && !strings.Contains(text, "\n  "+job+":") {
		in.say("note   %s has no %s job: delete the file and re-run init to have it written again", workflowFile, job)

		return
	}
	if len(dirs) == 1 && dirs[0] == "" {
		return
	}
	list := folders(dirs)
	if in.ci.isNew {
		in.say("note   set the folders of the %s job in .github/dependabot.yml: %s", job, list)
	} else if !strings.Contains(text, "dir: "+list) {
		in.say("note   set dir: %s for the %s job in %s, and its folders in .github/dependabot.yml", list, job, workflowFile)
	}
}

var plainName = regexp.MustCompile(`^[A-Za-z._][A-Za-z0-9 ._/-]*$`)

// folders returns dirs as a YAML list. A name that YAML could read as something else is quoted.
func folders(dirs []string) string {
	names := make([]string, len(dirs))
	for i, dir := range dirs {
		names[i] = strings.TrimSuffix(dir, "/")
		if names[i] == "" {
			names[i] = "."
		}
		if !plainName.MatchString(names[i]) {
			names[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(names[i]) + `"`
		}
	}

	return "[" + strings.Join(names, ", ") + "]"
}

func (in *installer) writeWorkflow() error {
	if len(in.ci.jobs) == 0 {
		return in.place(workflowTemplate, workflowFile) // no stack yet: every job, to choose from
	}
	if !in.ci.isNew {
		in.say("skip   %s (exists)", workflowFile)

		return nil
	}
	if in.DryRun {
		in.say("would  %s", workflowFile)

		return nil
	}
	if ready, err := in.ready(workflowFile); err != nil || !ready {
		return err
	}
	template, err := os.ReadFile(in.source(workflowTemplate))
	if err != nil {
		return err
	}
	text, err := in.workflowText(string(template))
	if err != nil {
		return err
	}
	if err := save(in.path(workflowFile), []byte(text), regular); err != nil {
		return err
	}
	in.say("write  %s (jobs: %s)", workflowFile, strings.Join(in.jobNames(), " "))
	// What check-sync will find once `pinact run` has put a commit SHA in place of every tag.
	pinned := actionRef.ReplaceAllString(text, "$1@SHA")
	in.ci.hashes = sum([]byte(pinned)) + " :: " + sum(template)

	return nil
}

func (in *installer) jobNames() []string {
	names := make([]string, len(in.ci.jobs))
	for i, job := range in.ci.jobs {
		names[i] = job.name
	}

	return names
}

var (
	actionRef = regexp.MustCompile(`(?m)(uses:[ \t]*[^@\s]+)@\S+([ \t]+#.*)?$`)
	needsLine = regexp.MustCompile(`(?m)^    needs: .*$`)
	dirLine   = regexp.MustCompile(`(?m)^        dir: \[\.\].*$`)
)

func (in *installer) workflowText(template string) (string, error) {
	start := strings.Index(template, "\nname:") + 1
	firstJob := strings.Index(template, "\n  python:\n") + 1
	last := strings.Index(template, "\n  # The ONE required") + 1
	if start == 0 || firstJob < start || last < firstJob {
		return "", fmt.Errorf("%s is not laid out as init expects", workflowTemplate)
	}
	names := strings.Join(in.jobNames(), ", ")
	var b strings.Builder
	fmt.Fprintf(&b, workflowHeader, writtenByInit, names)
	b.WriteString(template[start:firstJob])
	for _, job := range in.ci.jobs {
		text := templateJob(template, templateJobs[job.manager])
		if text == "" {
			content, err := os.ReadFile(in.source("templates", "github", "ci-jobs", job.manager+".yml"))
			if err != nil {
				return "", err
			}
			text = string(content)
		}
		_, body, _ := strings.Cut(strings.TrimRight(text, "\n"), "\n")
		body = dirLine.ReplaceAllLiteralString(body, "        dir: "+job.folders)
		fmt.Fprintf(&b, "  %s:\n%s\n\n", job.name, body)
	}
	b.WriteString(needsLine.ReplaceAllLiteralString(template[last:], "    needs: [mastergauge-sync, "+names+"]"))

	return b.String(), nil
}

// templateJob returns a job of the CI template, up to the next line indented as little as its name.
func templateJob(template, name string) string {
	start := strings.Index(template, "\n  "+name+":\n") + 1
	if name == "" || start == 0 {
		return ""
	}
	var job strings.Builder
	for i, line := range strings.SplitAfter(template[start:], "\n") {
		if i > 0 && len(line) > 2 && line[:2] == "  " && line[2] != ' ' {
			break
		}
		job.WriteString(line)
	}

	return job.String()
}

func sum(content []byte) string {
	hash := sha256.Sum256(content)

	return hex.EncodeToString(hash[:])
}
