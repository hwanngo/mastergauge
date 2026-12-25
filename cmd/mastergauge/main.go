// Command mastergauge runs the kit's own checks. The hooks have a binary of their own,
// mastergauge-hook, so that nothing added here can slow down or break a guard.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/hwanngo/mastergauge/internal/linkcheck"
)

// version is stamped by the build. An unstamped build says so rather than claiming a release.
var version = "dev"

const usage = `usage: mastergauge check-links [dir]   check the Markdown links of a repo (default: the current directory)
       mastergauge --version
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
	switch {
	case len(args) == 1 && args[0] == "--version":
		fmt.Fprintln(stdout, version)

		return 0
	case len(args) >= 1 && len(args) <= 2 && args[0] == "check-links":
		root := "."
		if len(args) == 2 {
			root = args[1]
		}
		ok, err := linkcheck.Run(root, stdout)
		if err != nil {
			fmt.Fprintln(stderr, "check-links:", err)

			return exitUnusable
		}
		if !ok {
			return exitFindings
		}

		return 0
	default:
		fmt.Fprint(stderr, usage)

		return exitUnusable
	}
}
