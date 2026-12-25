package adopt

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// baseSkills are installed whatever the stack.
var baseSkills = []string{
	"mastergauge", "ci-cd-standards", "code-quality-standards", "git-workflow-standards",
	"security-standards", "testing-strategy-standards",
}

// skillRule asks for a skill when a file with a matching name exists and, if content is set, says so.
type skillRule struct {
	skill, name, content string
}

const (
	pythonManifest = `pyproject\.toml|requirements.*\.txt|setup\.py|uv\.lock`
	jvmManifest    = `pom\.xml|build\.gradle(\.kts)?|libs\.versions\.toml`
	nodeManifest   = `package\.json`
	frontends      = `react|next|nuxt|svelte|vue|astro|@angular/core|solid-js`
)

// pythonDependency matches the package itself. `-` counts as part of a name, so `django-stubs` alone is
// not a Django project.
func pythonDependency(name string) string { return `(^|[^A-Za-z-])` + name + `([^A-Za-z-]|$)` }

func nodeDependency(names string) string { return `"(` + names + `)"\s*:` }

var skillRules = []skillRule{
	{"python", pythonManifest, ""},
	{"fastapi", pythonManifest, pythonDependency(`[Ff]ast[Aa][Pp][Ii]`)},
	{"litestar", pythonManifest, pythonDependency(`[Ll]itestar`)},
	{"django", pythonManifest, pythonDependency(`[Dd]jango`)},
	{"typescript", nodeManifest, ""},
	{"react", nodeManifest, nodeDependency("react")},
	{"next", nodeManifest, nodeDependency("next")},
	{"nuxt", nodeManifest, nodeDependency("nuxt")},
	{"svelte", nodeManifest, nodeDependency("svelte")},
	{"vue", nodeManifest, nodeDependency("vue")},
	{"astro", nodeManifest, nodeDependency("astro")},
	{"react-native", nodeManifest, nodeDependency("react-native")},
	{"angular", nodeManifest, nodeDependency("@angular/core")},
	{"solid", nodeManifest, nodeDependency("solid-js")},
	{"node-backend", nodeManifest, nodeDependency(`express|fastify|@nestjs/core|hono|koa`)},
	{"accessibility", nodeManifest, nodeDependency(frontends)},
	{"go", `go\.mod`, ""},
	{"gin", `go\.mod`, `gin-gonic/gin`},
	{"rust", `Cargo\.toml`, ""},
	{"axum", `Cargo\.toml`, `^axum[\s.=]`},
	{"java-kotlin", jvmManifest, ""},
	{"spring-boot", jvmManifest, `org\.springframework\.boot`},
	{"jetpack-compose", jvmManifest, `androidx\.compose`},
	{"csharp", `.*\.csproj`, ""},
	{"aspnet-core", `.*\.csproj`, `Microsoft\.NET\.Sdk\.Web`},
	{"swift", `Package\.swift|project\.pbxproj`, ""},
	{"swiftui", `project\.pbxproj`, ""},
	{"php", `composer\.json`, ""},
	{"laravel", `composer\.json`, `"laravel/framework"`},
	{"ruby", `Gemfile`, ""},
	{"rails", `Gemfile`, `gem ['"]rails['"]`},
	{"elixir", `mix\.exs`, ""},
	{"phoenix", `mix\.exs`, `:phoenix,`},
	{"flutter", `pubspec\.yaml`, ""},
	{"zig", `build\.zig`, ""},
	{"solidity", `.*\.sol`, ""},
	{"shell", `.*\.sh`, ""},
	{"docker", `Dockerfile.*|(docker-)?compose.*\.ya?ml`, ""},
	{"terraform", `.*\.tf`, ""},
	{"kubernetes", `Chart\.yaml|kustomization\.ya?ml`, ""},
	{"monorepo", `turbo\.json|nx\.json|pnpm-workspace\.yaml`, ""},
	{"database", `schema\.prisma|alembic\.ini|.*\.sql`, ""},
	{"grpc", `.*\.proto`, ""},
	{"graphql", `.*\.(graphql|gql)`, ""},
	{"data-engineering", `dbt_project\.yml`, ""},
}

// skills installs the named skills and, with WithSkills, the base set and what the repo's own files ask
// for. Not all of them: Claude Code gives the skill listing a small share of the context and cuts the
// descriptions short past it, so the ones that matter would stop triggering.
func (in *installer) skills() error {
	names := slices.Clone(in.Skills)
	if in.WithSkills {
		names = append(append(names, baseSkills...), in.detectSkills()...)
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		if err := in.skill(name); err != nil {
			return err
		}
	}

	return nil
}

// The kit's standards/ paths do not exist in the repo, as in AGENTS.md. A link is relative to the
// installed SKILL.md, three levels down; everything else is a path the agent opens from the repo's root.
// The last pattern's leading class keeps names such as `golang-standards/project-layout` out of it.
var (
	skillLinks = regexp.MustCompile(`\]\(\.\./\.\./standards/`)
	skillPaths = regexp.MustCompile(`\.\./\.\./standards/`)
	bareSkill  = regexp.MustCompile(`(?m)(^|[^A-Za-z0-9./_-])standards/`)
)

func (in *installer) skill(name string) error {
	text, err := os.ReadFile(in.source("skills", name, "SKILL.md"))
	if err != nil {
		return err
	}
	text = skillLinks.ReplaceAll(text, []byte("](../../../"+in.standards()))
	text = skillPaths.ReplaceAll(text, []byte(in.standards()))
	text = bareSkill.ReplaceAll(text, []byte("${1}"+in.standards()))
	file := ".claude/skills/" + name + "/SKILL.md"

	return in.write(file, text, regular, "place  "+file)
}

func (in *installer) detectSkills() []string {
	files := in.repoTree()
	var found []string
	for _, rule := range skillRules {
		name := regexp.MustCompile(`^(` + rule.name + `)$`)
		content := regexp.MustCompile(`(?m)` + rule.content)
		if slices.ContainsFunc(files, func(file string) bool {
			if !name.MatchString(filepath.Base(file)) {
				return false
			}
			if rule.content == "" {
				return true
			}
			text, err := os.ReadFile(file)

			return err == nil && content.Match(text)
		}) {
			found = append(found, rule.skill+"-standards")
		}
	}

	return found
}

// notTheRepos are folders whose files say nothing about the repo's own stack. .claude is one because the
// hooks installed there would make every repo look like a shell project.
var notTheRepos = []string{"node_modules", ".git", ".claude", vendoredKit, "vendor", ".venv"}

// repoTree lists the repo's files, at most four levels down. What cannot be read is left out.
func (in *installer) repoTree() []string {
	const maxDepth = 4
	root, err := filepath.EvalSymlinks(in.repo)
	if err != nil {
		return nil
	}
	var files []string
	walk := func(name string, entry fs.DirEntry, err error) error {
		if name == root {
			return err
		}
		if err != nil {
			return nil //nolint:nilerr // an unreadable folder says nothing about the stack
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		depth := strings.Count(rel, string(filepath.Separator)) + 1
		if entry.Type().IsRegular() {
			files = append(files, name)
		}
		if entry.IsDir() && (depth == maxDepth || slices.Contains(notTheRepos, entry.Name())) {
			return fs.SkipDir
		}

		return nil
	}
	if err := filepath.WalkDir(root, walk); err != nil {
		return nil
	}

	return files
}
