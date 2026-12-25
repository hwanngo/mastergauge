package guardbash

import (
	"slices"
	"strings"
)

// This file holds the two policies the kit cares most about — don't disable git hooks, and don't
// force-push without a lease — as four deny rules over ONE invocation. Port of
// hooks/guard-bash.sh:878-1115, decision for decision.
//
// The failure mode to read this file against is a SILENT ALLOW. A hole in a deny path does not
// turn a test red; it quietly lets a policy violation through, and the only thing that would
// have caught it is a row somebody thought to write. So each rule below is a transcription of
// the bash arm it replaces, in the bash's own order, and every place where the two differ is
// marked and justified rather than tidied away.
//
// Two differences are structural, both of them because Parse hands over a real AST:
//
//   - NO REDIRECTION HANDLING. The bash guard's scan had to step over `2>&1`, `>out.log` and
//     `git>out` while hunting for the git binary, because its tokenizer left them in argv.
//     Parse puts them on Invocation.Redirects instead, so they are never argv words and the git
//     binary is already the command word. TestWrapperOptionsConsumed pins the five shapes that
//     proves.
//   - NO SHELL KEYWORDS, MOSTLY. syntax.Walk unwraps `if`, `!`, `while`, `until`, `for`, `case`
//     and `time` into their own node types, so none of them can reach Args[0] — measured, not
//     assumed. `builtin` and `eval` are NOT shell grammar and do arrive as ordinary
//     command words, so the modifier set below is still needed for exactly those two. The
//     rest are kept in it anyway, costing nothing, so the set reads as the bash's own list.

// The deny reasons, copied verbatim from hooks/guard-bash.sh — the `$STD` interpolation included,
// which is the std argument here. A reason's job is to route the agent to the rule it just broke,
// so the standards path must be the resolved one (see internal/stdpath), never a literal
// `standards/…`: these hooks are byte-copied into adopting repos, where the docs live in a
// vendored submodule and a hard-coded path points into thin air.
//
// Byte-exactness is NOT test-gated — the differential harness asserts only the decision — so
// these were extracted from the bash file rather than retyped, and the extraction was diffed
// against the rendered Go strings.
const (
	envBypassReason = "mastergauge: don't disable git hooks via the environment (HUSKY=0/SKIP=…) — " +
		"fix the failing gate instead (%s/practices/collaboration.md)."
	hooksPathReason = "mastergauge: don't bypass git hooks by pointing core.hooksPath elsewhere — " +
		"fix the failing gate instead (%s/practices/collaboration.md)."
	noVerifyReason = "mastergauge: don't bypass git hooks with --no-verify — " +
		"fix the failing gate instead (%s/practices/collaboration.md)."
	shortNReason = "mastergauge: don't bypass git hooks with -n — " +
		"fix the failing gate instead (%s/practices/collaboration.md)."
	forceReason = "mastergauge: use 'git push --force-with-lease', " +
		"never a bare --force/-f or a +refspec (%s/practices/collaboration.md)."
)

// endOfOptions is git's own end-of-options marker. Everything after it is a pathspec, not a
// flag, no matter what it looks like — `git push -- --force` pushes a branch named `--force` and
// forces nothing.
const endOfOptions = "--"

// gitConfigKeyPrefix begins the environment spelling of `-c <key>=<value>`: GIT_CONFIG_COUNT
// plus GIT_CONFIG_KEY_n / GIT_CONFIG_VALUE_n set config from the environment, and pointing
// core.hooksPath somewhere from there is the same bypass as `-c core.hooksPath=`.
const gitConfigKeyPrefix = "GIT_CONFIG_KEY_"

// checkGit reports whether one invocation must be denied, and with what reason. std is where the
// standards docs live (see internal/stdpath).
//
// ONE invocation, deliberately: Task 10's Decide calls this once per invocation Parse returned
// and takes the first deny, so "the whole command" is not this function's problem. Precedence
// WITHIN the invocation is — and the one place it bites is the force-push rule, where a lease
// beats a force whichever came first.
//
// The order of the rules is the bash's order, because `deny` there exits the process: the first
// deny wins, and two of these rules can fire on the same command (`HUSKY=0 git commit -n`).
func checkGit(inv Invocation, std string) (string, bool) {
	args := inv.Args
	cursor, bypass := scanPrefix(args, scanAssigns(inv.Assigns))

	// A trailing path component counts: the shell resolves `/usr/bin/git` and `./bin/git` to the
	// same binary, so requiring the word to be exactly `git` was a two-character bypass. Still
	// deliberately narrow — an arbitrary unknown word is never accepted, so `echo git push
	// --force` (which pushes nothing) stays allowed, and `mygit`/`git-foo` do not match either.
	//
	// HasSuffix is exact parity with the bash's `*/git`, including the two spellings worth
	// stating: `//git` has an empty path segment and matches both (the glob's `*` matches the
	// empty string), while `git/` is a trailing slash and matches neither, so it allows.
	if cursor >= len(args) {
		return "", false
	}
	//
	// Case is ignored because the filesystem may ignore it: macOS runs `GIT` as git.
	if command := baseCommand(args[cursor].Text); command != "git" {
		return "", false
	}
	cursor++

	cursor, options := scanGitOptions(args, cursor)
	bypass.hooksPath = bypass.hooksPath || options.hooksPath

	// An argv word whose Text is empty occupies the subcommand slot, so `git "" push --force`
	// allows: the shell really does hand git an empty first argument, and git rejects it. Skipping
	// empty words would also deny `git $X push --force`, whose `$X` flattens to an empty Text.
	subcommand := ""
	if cursor < len(args) {
		subcommand = args[cursor].Text
		cursor++
	}
	if options.aliasName != "" && subcommand == options.aliasName {
		subcommand = options.aliasValue
	}
	argv := subcommandArgv(args, cursor, subcommand)

	switch subcommand {
	case "commit", "push", "merge", "pull", "rebase", "am", "cherry-pick", "revert":
		if bypass.env {
			return reason(envBypassReason, std), true
		}
		if bypass.hooksPath {
			return reason(hooksPathReason, std), true
		}
		for _, token := range argv {
			if isNoVerify(token) {
				return reason(noVerifyReason, std), true
			}
		}
	case "config":
		// `git config core.hooksPath <path>` PERSISTS the bypass in the repo's config —
		// strictly more durable than the `-c` form, and never examined while only
		// commit/push reached these rules.
		if setsHooksPath(argv) {
			return reason(hooksPathReason, std), true
		}
	}

	if subcommand == "commit" || subcommand == "am" {
		short, value := ShortCommit, ValueCommit
		if subcommand == "am" {
			short, value = ShortAm, ValueAm
		}
		for _, token := range argv {
			if ClusterHas(token, short, "n", value) {
				return reason(shortNReason, std), true
			}
		}
	}

	if (subcommand == "push" || subcommand == "send-pack") && isUnleasedForce(argv) {
		return reason(forceReason, std), true
	}

	return "", false
}

// reason renders one deny message with the resolved standards path. Spelled out rather than
// fmt.Sprintf because the messages carry a single `%s` and perfsprint rightly objects to a
// Sprintf that only concatenates.
func reason(template, std string) string {
	return strings.Replace(template, "%s", std, 1)
}

// gitBypass is the pair of hook-disable flags that can be set BEFORE the subcommand is known —
// from an assignment or from one of git's own options — and that only the commit/push/merge/pull/rebase arm
// of checkGit reads. Carried as one value because both halves are collected in three places
// (Assigns, the words in front of the binary, git's own options) and losing one of them in a
// signature is a silent allow.
type gitBypass struct {
	// env records one of the four env vars that disable git hooks.
	env bool
	// hooksPath records core.hooksPath being pointed somewhere, by any of its spellings.
	hooksPath bool
}

// scanAssigns collects the bypass flags from the invocation's true leading assignments.
//
// THE ENVIRONMENT BYPASS LIVES IN TWO PLACES. A true leading assignment is an Assign and never
// appears in argv; put a wrapper in front and the identical text becomes an ordinary argv WORD,
// because `env` is the program that sets it. hooks/guard-bash.sh denies both (measured), so both
// are scanned — and through the SAME matcher, which is why an Assign is re-spelled here as the
// token the bash saw instead of being matched on its Name and Value.
func scanAssigns(assigns []Assign) gitBypass {
	var bypass gitBypass
	for _, assign := range assigns {
		applyAssign(&bypass, assignToken(assign))
	}

	return bypass
}

// applyAssign records what one `NAME=value` word means for the bypass flags, and reports whether
// the word was an assignment at all — in which case the caller must step over it rather than read
// it as the command word.
//
// ONE function, called from both scanAssigns and scanPrefix, because the two paths must agree:
// the whole point of re-spelling an Assign as a token is that `HUSKY=0 git …` and
// `env HUSKY=0 git …` go through the same matcher, and a second copy of this dispatch is a place
// for the two to drift apart silently.
func applyAssign(bypass *gitBypass, token string) (isAssign bool) {
	switch kind, value := classifyAssign(token); kind {
	case assignEnvBypass:
		bypass.env = true
	case assignConfigKey:
		bypass.hooksPath = bypass.hooksPath || IsHooksPathKey(value)
	case assignConfigParameters:
		bypass.hooksPath = bypass.hooksPath ||
			strings.Contains(strings.ToLower(value), strings.ToLower(hooksPathKey))
	case assignOther:
	case notAssign:
		return false
	}

	return true
}

// scanPrefix walks the words in FRONT of the git binary and returns where it stopped, plus the
// bypass flags it collected on the way.
//
// Three kinds of word are consumed, and the fourth stops the scan. Leading ASSIGNMENTS are
// consumed because two of them are bypasses in their own right. A WRAPPER from the fixed set is
// consumed together with its own leading options — one standard option (`sudo -u deploy`,
// `env -i`, `timeout 60`, `nice -n 10`) used to leave a `-u`/`-i` where the git binary was
// expected and end the search short of it. A shell MODIFIER is consumed bare.
//
// EVERYTHING ELSE STOPS THE SCAN, and that is the load-bearing half: an arbitrary leading word
// is never skipped, so `echo git push --force` — which prints text and pushes nothing — is
// correctly left alone. An option is only consumed while a wrapper actually precedes it, for the
// same reason.
func scanPrefix(args []Word, bypass gitBypass) (int, gitBypass) {
	var (
		cursor    int
		inWrapper bool
		wrapper   wrapperOptions
	)

	for cursor < len(args) {
		token := args[cursor].Text

		if applyAssign(&bypass, token) {
			cursor++

			continue
		}

		if options, isWrapper := wrapperOf(token); isWrapper {
			inWrapper, wrapper = true, options
			cursor++

			continue
		}

		if isShellModifier(token) {
			inWrapper = false
			cursor++

			continue
		}

		if strings.HasPrefix(token, "-") {
			if !inWrapper {
				break
			}
			cursor++
			if wrapper.takesNext(token) && cursor < len(args) {
				cursor++
			}

			continue
		}

		// `timeout`'s DURATION is the one bare word any wrapper takes as an operand, and it is
		// consumed once, only for `timeout`. Any other bare word is the command word.
		if wrapper.duration && len(token) > 0 && isASCIIDigit(token[0]) {
			wrapper.duration = false
			cursor++

			continue
		}

		break
	}

	return cursor, bypass
}

// gitOptions is what git's own options, the ones before the subcommand, mean for the rules.
type gitOptions struct {
	// hooksPath records core.hooksPath being pointed somewhere.
	hooksPath bool
	// aliasName and aliasValue are an inline alias, which renames the subcommand:
	// `git -c alias.p=push p --force`.
	aliasName, aliasValue string
}

// config reads one `-c` argument.
func (o *gitOptions) config(setting string) {
	o.hooksPath = o.hooksPath || IsHooksPathKey(setting)
	section, rest, _ := strings.Cut(setting, ".")
	if name, value, isSet := strings.Cut(rest, "="); isSet && equalFoldASCII(section, "alias") {
		o.aliasName, o.aliasValue = name, value
	}
}

// scanGitOptions walks git's OWN options — the ones that sit between the binary and the
// subcommand — and returns where the subcommand starts, plus what they mean for the rules.
//
// Each spelling of the core.hooksPath bypass is read here: `-c core.hooksPath=X`, the attached
// `-ccore.hooksPath=X`, and `--config-env` (git >= 2.31) with its value attached or separate.
//
// The other options that take a separate word are listed only to consume it: leaving a directory
// in place stops the search at a path where the subcommand was expected.
func scanGitOptions(args []Word, cursor int) (int, gitOptions) {
	var options gitOptions

	for cursor < len(args) {
		option := args[cursor].Text
		if !strings.HasPrefix(option, "-") {
			break
		}
		cursor++

		next := ""
		if cursor < len(args) {
			next = args[cursor].Text
		}
		takesNext := false

		switch {
		case option == "-c":
			options.config(next)
			takesNext = true
		case strings.HasPrefix(option, "-c"):
			options.config(strings.TrimPrefix(option, "-c"))
		case option == "--config-env":
			options.hooksPath = options.hooksPath || IsHooksPathKey(next)
			takesNext = true
		case strings.HasPrefix(option, "--config-env="):
			options.hooksPath = options.hooksPath || IsHooksPathKey(strings.TrimPrefix(option, "--config-env="))
		case option == "-C", option == "--git-dir", option == "--work-tree",
			option == "--namespace", option == "--attr-source":
			takesNext = true
		}

		if takesNext && cursor < len(args) {
			cursor++
		}
	}

	return cursor, options
}

// subcommandArgv collects the subcommand's own words, dropping the ones git reads as DATA.
//
// Two things are dropped, and both of them were false positives of the rules below. Everything
// from a literal `--` onwards is a pathspec, except for `git config`, where it is still the key and
// the value. And a flag's VALUE is not a flag, even when that value is `--`:
// `git commit -m "-nope"` denied with "don't bypass git hooks with -n", which was a block on an
// ordinary commit plus a false statement about which flag caused it.
//
// Dropping a value cannot hide a real bypass, because the shell hands that word to git as data:
// `git push -o --force` sets a push-option string and force-pushes nothing, and
// `git commit -m --no-verify` commits with that message and runs every hook.
func subcommandArgv(args []Word, cursor int, subcommand string) []string {
	var argv []string
	for cursor < len(args) {
		token := args[cursor].Text
		if token == endOfOptions {
			if subcommand != "config" {
				break
			}
			cursor++

			continue
		}
		argv = append(argv, expandBraces(token)...)
		cursor++
		if TakesValue(subcommand, token) && cursor < len(args) {
			cursor++
		}
	}

	return argv
}

// expandBraces returns the words bash would expand token into, since braces are expanded before
// git sees argv: `--forc{e,e}` IS `--force --force`. Same scope as isSecretTarget — one group,
// comma required, no nesting.
//
// Word.Quoted is deliberately not consulted. It marks a word that is quoted ANYWHERE, so honouring
// it would let `--forc{e,e}""` through; the cost is a deny on a quoted literal such as
// `"--forc{e,e}"`, which git rejects as an unknown option anyway.
func expandBraces(token string) []string {
	group, pre, post, expands := braceGroup(token)
	if !expands {
		return []string{token}
	}

	var words []string
	for _, alternative := range strings.Split(group, ",") {
		// An empty expansion is no word at all to the shell.
		if word := pre + alternative + post; word != "" {
			words = append(words, word)
		}
	}

	return words
}

// isNoVerify reports whether token is a spelling of git's `--no-verify`, which skips the
// pre-commit, commit-msg, pre-push and pre-merge hooks.
//
// The prefix match is what catches git's own abbreviations — `--no-veri` and `--no-verif` are
// ambiguous-looking but unique, so parse-options accepts them and they really do skip hooks —
// and it is also what produced two false positives, each carved out here:
//
//   - `--no-verbose` is parse-options AUTO-NEGATION of `-v/--verbose` and has nothing to do with
//     hooks. `--no-verb` is the shortest prefix that belongs to it and not to `--no-verify`.
//   - `--no-verify-signatures` is a real option of `git merge`/`git pull` (the negation of
//     `--verify-signatures`), so a developer with merge.verifySignatures=true merging an
//     unsigned topic branch was blocked and told they had used `--no-verify`. The carve-out is
//     `--no-verify-` PLUS ANYTHING, including nothing: every such spelling is either that option
//     or a unique prefix of it, and none can reach git's own `--no-verify`, which is a SHORTER
//     string and therefore not prefixed by any of them.
func isNoVerify(token string) bool {
	switch {
	case strings.HasPrefix(token, "--no-verb"):
		return false
	case strings.HasPrefix(token, "--no-verify-"):
		return false
	default:
		return strings.HasPrefix(token, "--no-ver")
	}
}

// setsHooksPath reports whether a `git config` invocation SETS core.hooksPath.
//
// Only a set denies. `--get`/`--list` are reads, and `--unset` RE-ENABLES hooks, so denying
// either would block the fix rather than the bypass — which is why a read flag anywhere in argv
// clears the deny outright instead of being reasoned about positionally.
//
// A value is needed too, since `git config core.hooksPath` with nothing after it is a read as
// well. It can be the next word or attached with `=`.
func setsHooksPath(argv []string) bool {
	read, key, value := false, false, false
	for _, token := range argv {
		switch token {
		case "--get", "--get-all", "--get-regexp", "--get-urlmatch", "--get-color",
			"--get-colorbool", "--list", "-l", "--unset", "--unset-all", "--name-only",
			"--remove-section", "--rename-section", "--edit", "-e":
			read = true
		}

		switch {
		case key:
			// The first non-flag word after the key is its value. Tested only AFTER the key
			// was seen, so the key's own token cannot be read as its own value.
			if !strings.HasPrefix(token, "-") {
				value = true
			}
		case IsHooksPathKey(token):
			key = true
			if strings.Contains(token, "=") {
				value = true
			}
		}
	}

	return !read && key && value
}

// isUnleasedForce reports whether a `git push` argv forces without a lease.
//
// A LEASE BEATS A FORCE, AND NOT POSITIONALLY. Both flags are collected over the whole argv and
// only then compared, so `git push --force --force-with-lease origin main` is allowed whichever
// came first (measured on the live hook, both orders). A port that denied on the first `--force`
// it saw would break that; precedence across SEPARATE invocations is a different question, and
// the answer there is that a lease in one grants nothing to another.
//
// ONLY `--force-with-lease` grants the lease. git-push(1) documents `--force-if-includes` as an
// ancillary option TO `--force-with-lease`, and `--force` explicitly disables the lease checks —
// so `--force --force-if-includes` is a full unleased force push that the guard once read as
// leased. On its own `--force-if-includes` is a no-op and never sets force.
//
// `--no-force-with-lease` cancels a lease given before it, so that one is positional.
//
// `+refspec` is the third spelling of a force, and the one with no flag at all: `git push origin
// +main:main` overwrites the remote branch exactly as `--force` does.
func isUnleasedForce(argv []string) bool {
	force, lease := false, false
	for _, word := range argv {
		switch {
		case word == "--force-with-lease" || strings.HasPrefix(word, "--force-with-lease="):
			lease = true
		case word == "--no-force-with-lease":
			lease = false
		case word == "--force", strings.HasPrefix(word, "+"):
			force = true
		}
		if ClusterHas(word, ShortPush, "f", ValuePush) {
			force = true
		}
	}

	return force && !lease
}

// assignKind classifies one `NAME=value` word.
type assignKind int

const (
	// notAssign is a word with no `=` in it at all — a command word, a flag, an operand.
	notAssign assignKind = iota
	// assignOther is an assignment this guard has nothing to say about, and which is
	// therefore SKIPPED rather than treated as the command word.
	assignOther
	// assignEnvBypass is one of the four env vars that disable git hooks.
	assignEnvBypass
	// assignConfigKey is a GIT_CONFIG_KEY_n whose value may be core.hooksPath.
	assignConfigKey
	// assignConfigParameters is GIT_CONFIG_PARAMETERS, what `git -c` itself uses to hand
	// config to the commands it runs. Its value may name core.hooksPath anywhere.
	assignConfigParameters
)

// classifyAssign classifies one word and returns the value after its FIRST `=`, which is the
// bash's `${1#*=}`.
//
// Four env vars disable git hooks as surely as `--no-verify` does. `HUSKY=0` is matched EXACTLY
// — only that value disables husky, so `HUSKY=1` is an ordinary assignment — while the other
// three disable on any value, the empty one included (`SKIP=` denies on the live hook).
//
// An APPEND IS NOT A BYPASS, and this is where that falls out rather than being special-cased:
// `HUSKY+=0` is neither `HUSKY=0` nor a `HUSKY_SKIP_HOOKS=`-style prefix, so it classifies as
// assignOther and allows, which is what the live hook does (measured). The ONE exception is
// `GIT_CONFIG_KEY_0+=core.hooksPath`, which DENIES there — the bash pattern is
// `GIT_CONFIG_KEY_[0-9]*=*` and its `*` swallows the `+`. Matching whole tokens rather than a
// parsed Name and Value is what keeps both of those right at once.
func classifyAssign(token string) (assignKind, string) {
	equals := strings.IndexByte(token, '=')
	if equals < 0 {
		return notAssign, ""
	}
	value := token[equals+1:]

	switch {
	case token == "HUSKY=0",
		strings.HasPrefix(token, "HUSKY_SKIP_HOOKS="),
		strings.HasPrefix(token, "SKIP="),
		strings.HasPrefix(token, "PRE_COMMIT_ALLOW_NO_CONFIG="):
		return assignEnvBypass, value
	case equals > len(gitConfigKeyPrefix) &&
		strings.HasPrefix(token, gitConfigKeyPrefix) &&
		isASCIIDigit(token[len(gitConfigKeyPrefix)]):
		return assignConfigKey, value
	case strings.HasPrefix(token, "GIT_CONFIG_PARAMETERS="):
		return assignConfigParameters, value
	default:
		return assignOther, value
	}
}

// assignToken re-spells one leading assignment as the single word hooks/guard-bash.sh matched
// against, so Args and Assigns go through one matcher instead of two that can drift apart. The
// `+=` is reproduced rather than dropped because the bash's GIT_CONFIG_KEY_n pattern matches it
// — see classifyAssign.
func assignToken(assign Assign) string {
	if assign.Append {
		return assign.Name + "+=" + assign.Value.Text
	}

	return assign.Name + "=" + assign.Value.Text
}

// wrapperOptions is how one command wrapper reads the words between itself and the command it runs.
type wrapperOptions struct {
	// short is the short flags that take a value, long the long ones without their dashes.
	short string
	long  []string
	// duration is set when the wrapper also takes one bare operand first (`timeout 60`).
	duration bool
}

// takesNext reports whether option consumes the next word as its value.
//
// WHICH flags do depends on the wrapper, because `sudo -p` takes a prompt while `command -p` takes
// nothing, and getting that backwards swallows the command. A short cluster does when its
// value-taking letter comes last (`-Eu deploy`); anything after that letter is the value itself
// (`-udeploy`).
func (w wrapperOptions) takesNext(option string) bool {
	if name, isLong := strings.CutPrefix(option, "--"); isLong {
		return slices.Contains(w.long, name)
	}
	letters := strings.TrimPrefix(option, "-")
	first := strings.IndexAny(letters, w.short)

	return first >= 0 && first == len(letters)-1
}

// wrapperOf reports whether token is one of the command wrappers that may stand in front of the
// command word, and how it reads its options.
//
// The set is fixed and copied from wrapper_opts in hooks/guard-bash.sh. `command` and `exec` have
// no path form — they are shell builtins — while the others do, so `/usr/bin/sudo git push
// --force` is still reached.
func wrapperOf(token string) (wrapperOptions, bool) {
	switch token {
	case "command":
		return wrapperOptions{}, true
	case "exec":
		return wrapperOptions{short: "a"}, true
	}

	switch token[strings.LastIndexByte(token, '/')+1:] {
	case "sudo", "doas":
		return wrapperOptions{short: "ugpCUrthDRT", long: []string{
			"user", "group", "prompt", "close-from", "other-user", "role", "type", "host",
			"chdir", "chroot", "command-timeout",
		}}, true
	case "env":
		return wrapperOptions{short: "uCSP", long: []string{"unset", "chdir", "split-string"}}, true
	case "timeout":
		return wrapperOptions{short: "sk", long: []string{"signal", "kill-after"}, duration: true}, true
	case "nice":
		return wrapperOptions{short: "n", long: []string{"adjustment"}}, true
	case "ionice":
		return wrapperOptions{short: "cn", long: []string{"class", "classdata"}}, true
	case "stdbuf":
		return wrapperOptions{short: "ioe", long: []string{"input", "output", "error"}}, true
	case "xargs":
		return wrapperOptions{short: "nILPsEdaJRS", long: []string{
			"max-args", "max-procs", "max-chars", "delimiter", "arg-file",
		}}, true
	case "time":
		return wrapperOptions{short: "fo", long: []string{"format", "output"}}, true
	case "nohup", "setsid":
		return wrapperOptions{}, true
	default:
		return wrapperOptions{}, false
	}
}

// baseCommand is the name of the program a command word runs: its last path component, in lower
// case. A trailing slash leaves an empty name, which matches nothing.
func baseCommand(token string) string {
	return strings.ToLower(token[strings.LastIndexByte(token, '/')+1:])
}

// isShellModifier reports whether token is a shell keyword or modifier that can precede a
// command without being one.
//
// Most of this set cannot reach Args[0] at all: syntax.Walk unwraps `if`, `!`, `while`, `for`,
// `case` and their friends into their own node types, so the git call inside
// `if ! git push --force; then …` arrives with the git binary already first. Measured, not
// assumed. `builtin` and `eval` are the two that DO arrive as ordinary command words, and they
// are the reason this function exists; the rest are kept so the set reads as the bash's
// own list, and so a future parser change cannot quietly turn one of them into a command word
// that stops the scan.
//
// Unlike a wrapper, a modifier takes no options of its own — which is why it CLEARS the wrapper
// state rather than setting it.
func isShellModifier(token string) bool {
	switch token {
	case "if", "then", "else", "elif", "fi",
		"while", "until", "for", "do", "done",
		"case", "esac", "in", "!",
		"builtin", "eval", "coproc":
		return true
	default:
		return false
	}
}

// isASCIIDigit is the `[0-9]` of the bash's own glob, spelled out.
func isASCIIDigit(c byte) bool {
	return c >= '0' && c <= '9'
}
