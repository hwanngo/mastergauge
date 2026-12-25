// Command mastergauge runs the kit's own checks. The hooks have a binary of their own,
// mastergauge-hook, so that nothing added here can slow down or break a guard.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/hwanngo/mastergauge/internal/adopt"
	"github.com/hwanngo/mastergauge/internal/evals"
	"github.com/hwanngo/mastergauge/internal/kitlint"
	"github.com/hwanngo/mastergauge/internal/kitsync"
	"github.com/hwanngo/mastergauge/internal/linkcheck"
)

// version is stamped by the build. An unstamped build says so rather than claiming a release.
var version = "dev"

const usage = `usage: mastergauge <command>

  init                 apply the kit to a repo; files that exist are kept
      --target DIR           the repo (default: the current directory)
      --kit DIR              the kit (default: the one vendored in the repo)
      --force                replace files that exist
      --dry-run              print what would be written, write nothing
      --with-hooks           also install the Claude Code agent hooks
      --with-skills          also install the skills matching the repo's stack
      --skill NAME           also install this skill (repeatable)
  check-links [dir]    check the Markdown links of a repo (default: the current directory)
  check-sync           check a repo against the kit it adopted
      --target DIR           the repo (default: the current directory)
      --kit DIR              the kit (default: the one vendored in the repo)
      --print-diverge FILE   print the entry that declares FILE as intentionally different
  --version

For the kit's own repo, from its top folder:

  check-skills [name]  check skills/ against the Agent Skills spec and the kit's template
  check-agents         check agents/
  check-standards [doc]
                       check standards/ against the document template
  check-skill-quality  warn about descriptions that choose badly
  check-evals          check the eval cases under evals/cases/
  skill-catalog        print skills/CATALOG.md
  score-eval KEY FINDINGS [--meta FILE]
                       score an agent's findings against an answer key
`

// Exit codes: the check found something wrong, or it could not run at all.
const (
	exitFindings = 1
	exitUnusable = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)

		return exitUnusable
	}

	var (
		ok  = true
		err error
	)
	switch command, rest := args[0], args[1:]; command {
	case "--version":
		fmt.Fprintln(stdout, version)
	case "-h", "--help":
		fmt.Fprint(stdout, usage)
	case "init":
		err = initRepo(rest, stdout)
	case "check-links":
		ok, err = checkLinks(rest, stdout)
	case "check-sync":
		ok, err = checkSync(rest, stdout)
	case "check-skills", "check-agents", "check-standards", "check-skill-quality", "check-evals", "skill-catalog":
		ok, err = checkKit(command, rest, stdout)
	case "score-eval":
		ok, err = scoreEval(rest, stdout)
	default:
		err = fmt.Errorf("unknown command %q, see mastergauge --help", command)
	}

	switch {
	case err != nil:
		fmt.Fprintln(stderr, "mastergauge:", err)

		return exitUnusable
	case !ok:
		return exitFindings
	default:
		return 0
	}
}

func initRepo(args []string, w io.Writer) error {
	// The npm package's command sets this: the kit a repo vendors has no binaries, the package does.
	opts := adopt.Options{Prebuilt: os.Getenv("MASTERGAUGE_PREBUILT")}
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // the error is returned, and the usage is above
	flags.StringVar(&opts.Target, "target", "", "")
	flags.StringVar(&opts.Kit, "kit", "", "")
	flags.BoolVar(&opts.Force, "force", false, "")
	flags.BoolVar(&opts.DryRun, "dry-run", false, "")
	flags.BoolVar(&opts.WithHooks, "with-hooks", false, "")
	flags.BoolVar(&opts.WithSkills, "with-skills", false, "")
	flags.Func("skill", "", func(name string) error {
		opts.Skills = append(opts.Skills, name)

		return nil
	})
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("init: %w", err)
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("init: unexpected argument %q", flags.Arg(0))
	}
	if opts.Target == "" {
		dir, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("init: %w", err)
		}
		opts.Target = dir
	}

	return adopt.Run(&opts, w)
}

func checkLinks(args []string, w io.Writer) (bool, error) {
	switch len(args) {
	case 0:
		return linkcheck.Run(".", w)
	case 1:
		return linkcheck.Run(args[0], w)
	default:
		return false, fmt.Errorf("check-links takes one directory, got %d", len(args))
	}
}

func checkSync(args []string, w io.Writer) (bool, error) {
	flags := flag.NewFlagSet("check-sync", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // the error is returned, and the usage is above
	target := flags.String("target", ".", "")
	kit := flags.String("kit", "", "")
	file := flags.String("print-diverge", "", "")
	if err := flags.Parse(args); err != nil {
		return false, fmt.Errorf("check-sync: %w", err)
	}
	if flags.NArg() > 0 {
		return false, fmt.Errorf("check-sync: unexpected argument %q", flags.Arg(0))
	}

	checker, err := kitsync.New(*kit, *target, w)
	if err != nil {
		return false, err
	}
	if *file != "" {
		return true, checker.PrintDivergence(*file)
	}

	return checker.Run()
}

// checkKit runs one of the checks of the kit's own files, on the current directory.
func checkKit(command string, args []string, w io.Writer) (bool, error) {
	kit, only := os.DirFS("."), ""
	maxArgs := 0
	if command == "check-skills" || command == "check-standards" {
		maxArgs = 1
	}
	if len(args) > maxArgs {
		return false, fmt.Errorf("%s: unexpected argument %q", command, args[maxArgs])
	}
	if len(args) > 0 {
		only = args[0]
	}

	switch command {
	case "check-skills":
		return kitlint.Skills(kit, only, w)
	case "check-agents":
		return kitlint.Agents(kit, w)
	case "check-standards":
		return kitlint.Standards(kit, only, w)
	case "check-skill-quality":
		return kitlint.SkillQuality(kit, w)
	case "check-evals":
		return evals.Check(kit, w)
	default:
		return true, kitlint.Catalog(kit, w)
	}
}

func scoreEval(args []string, w io.Writer) (bool, error) {
	const usage = "usage: mastergauge score-eval <answer-key> <findings> [--meta <meta.txt>]"
	var files []string
	meta := ""
	for i := 0; i < len(args); i++ {
		if args[i] != "--meta" {
			files = append(files, args[i])

			continue
		}
		if i++; i == len(args) {
			return false, errors.New("score-eval: --meta needs a value")
		}
		meta = args[i]
	}
	const wanted = 2
	if len(files) != wanted {
		return false, errors.New(usage)
	}

	return evals.Score(files[0], files[1], meta, w)
}
