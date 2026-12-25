package guardbash

import (
	"strings"

	"github.com/hwanngo/mastergauge/internal/secretpath"
)

// This file holds one deny rule: a Bash command must not write a `.env`-family file. Port of
// hooks/guard-bash.sh:208-451 — check_secret_write and the is_secret_target predicate in front of
// it — decision for decision.
//
// It exists because the policy is a POLICY, not a property of one tool: block-secrets.sh refuses
// those names through Write/Edit, and without this rule the same file is one `cat >` away, so
// switching tools would change the answer. Scope, stated precisely because the deny message once
// overclaimed it: this checks NAMES ONLY, through secretpath.IsSecret. It does not read content
// and has no private-key detection of any kind — only block-secrets.sh inspects content.
//
// The failure mode to read this file against is a SILENT ALLOW. A hole in the deny path does not
// turn a test red; it quietly lets a secret through, and the only thing that would have caught it
// is a row somebody thought to write. So each arm below is a transcription of the bash arm it
// replaces, and every place where the two differ is marked and justified rather than tidied away.
//
// RECOGNITION IS POSITIONAL, NEVER A FLAT TOKEN SCAN, and that is the half that keeps the rule
// usable rather than the half that makes it work. A write target is a redirect's target, or an
// argument of a writer recognised AT THE COMMAND WORD. Scan tokens instead and
// `echo "update .env" > notes.txt` (prose) and `grep -l cp .env` (a read whose argument happens
// to be a writer's name) both deny; the live hook allows both, and the bash suite carries each as
// a named false-positive row.
//
// The AST does three of the bash's jobs for it:
//
//   - REDIRECTS ARE NOT ARGV. The bash guard re-split glued operators (`cat>.env`), then stripped
//     a leading `&` and leading fd digits off every token to tell `10>` from a word, and had to
//     keep `>|` from being read as a pipe. Invocation.Redirects reports the operator already
//     normalized, so this file only has to say which operators WRITE.
//   - A HEREDOC BODY IS NEVER COMMAND TEXT. The bash guard detected and skipped the body by hand,
//     and a `<<` inside `$((1<<3))` once made that skip swallow the rest of the buffer — every
//     rule silently off for every following line. The parser hands the body over as part of the
//     redirect.
//   - A STATEMENT WITH NO COMMAND WORD IS STILL A WRITE. `> .env` truncates the file, and Parse
//     reports it as an invocation with empty Args and a populated Redirects — so the redirect
//     loop must not be guarded by a command word.
//
// A quoted target is judged as the name it is. The bash guard instead rewrites every unusual byte of
// a quoted span to `_`, so it denies a few names that are not protected, such as `'.env{x}'`: see
// TestQuotedTargetIsJudgedAsWritten.

// secretWriteReason is copied verbatim from hooks/guard-bash.sh:271, the `$STD` interpolation
// included — which is the std argument here. A reason's job is to route the agent to the rule it
// just broke, so the standards path must be the resolved one (see internal/stdpath), never a
// literal `standards/…`: these hooks are byte-copied into adopting repos, where the docs live in
// a vendored submodule and a hard-coded path points into thin air.
//
// Byte-exactness is NOT test-gated — the differential harness asserts only the decision — so this
// was extracted from the bash file with sed and the rendered Go string was diffed against those
// bytes, rather than retyped. The em dash is the one multi-byte character in it; both apostrophes
// are ASCII.
const secretWriteReason = "mastergauge: don't write a .env-family file from Bash — " +
	"the Write guard blocks these names and switching tools doesn't change the policy " +
	"(%s/practices/security.md)."

// checkSecretWrite reports whether one invocation writes a `.env`-family file, and with what
// reason. std is where the standards docs live (see internal/stdpath).
//
// ONE invocation, deliberately: Task 10's Decide calls this once per invocation Parse returned
// and takes the first deny, so "the whole command" is not this function's problem. Precedence
// WITHIN the invocation does not arise — there is a single reason, so which target was found
// first cannot change the answer — which is why the redirects are read before argv even though
// the bash guard interleaves the two in one token scan.
func checkSecretWrite(inv Invocation, std string) (string, bool) {
	for _, redirect := range inv.Redirects {
		if writesFile(redirect.Op) && secretpath.IsSecret(redirect.Target.Text) {
			return reason(secretWriteReason, std), true
		}
	}

	if writesSecretArg(inv.Args) {
		return reason(secretWriteReason, std), true
	}

	return "", false
}

// writesFile reports whether a redirection operator OPENS ITS TARGET FOR WRITING.
//
// All seven of these write, and the bash guard missed four of them at some point: `&>` and `&>>`
// written apart from their target were not recognized as redirections at all, `>|` (noclobber
// override) was read as a pipe, and `<>` (open read-write) was read as neither. The read
// operators are the load-bearing exclusions rather than an omission — `<`, `<&`, `<<`, `<<-` and
// `<<<` all carry a target word in the same field, and a source is not a target:
// `cp secretfile < .env` allows, and so does `cat <<.env`, whose `<<` target is a heredoc
// DELIMITER and not a filename at all.
//
// `>&` is here because bash reads `>&word` as `&>word` when word is not a file descriptor, so
// `cat >& .env` really does write the file and the bash suite carries it as a deny row. See the
// divergence recorded in TestRedirectToEnvDenies for the attached spelling.
func writesFile(op string) bool {
	switch op {
	case ">", ">>", ">|", "<>", "&>", "&>>", ">&":
		return true
	default:
		return false
	}
}

// writerKind is what an invocation's command word turned out to be, which decides how its
// ARGUMENTS are read: every non-flag argument of cp is a target, sed's are targets only once an
// in-place flag has armed it, and dd's and curl's only in one named option.
type writerKind int

const (
	// writerNone is a command word this rule has nothing to say about, which is almost all of
	// them: the invocation's arguments are then never examined.
	writerNone writerKind = iota
	// writerFile is tee/cp/mv/install/rsync/ln — every non-flag argument is a write target.
	writerFile
	// writerSed is sed, which writes only under `-i`.
	writerSed
	// writerPerl is perl/ruby, which write only under a switch cluster containing `i`.
	writerPerl
	// writerDd is dd, which names its output in the `of=` operand.
	writerDd
	// writerCurl is curl, which names its output in an option.
	writerCurl
	// writerWget is wget, whose short options are a different set.
	writerWget
	// writerDispatch is a multi-call shell-utility dispatcher (busybox/toybox): the writer is
	// the NEXT word.
	writerDispatch
)

// writesSecretArg reports whether one invocation's argv writes a `.env`-family file.
//
// WRITER RECOGNITION IS POSITIONAL. A bare `cp`/`mv`/`tee` appearing as an ARGUMENT used to arm
// the check for the rest of the bash guard's segment, so `grep -l cp .env` — a read — denied. A
// writer counts at the command word and nowhere else.
func writesSecretArg(args []Word) bool {
	// The words in front of the command word are the ones checkGit steps over, by the same scan:
	// assignments, shell modifiers, and wrappers with their options (`sudo -u deploy cp …`). An
	// arbitrary leading word stops it, so `echo mv .env`, which moves nothing, is left alone.
	cursor, _ := scanPrefix(args, gitBypass{})
	if cursor >= len(args) {
		return false
	}

	writer := writerOf(args[cursor].Text)
	cursor++
	// A dispatcher consumes one word and re-arms, which is what the bash does too (it clears its
	// `subwriter` flag before testing the word, and the busybox arm sets it again), so
	// `busybox busybox cp secrets.txt .env` resolves to cp.
	for writer == writerDispatch {
		if cursor >= len(args) {
			return false
		}
		writer = writerOf(args[cursor].Text)
		cursor++
	}

	// checking is the bash's latch of the same name: once armed, every later non-flag argument is
	// a candidate target. The bash's separate `in_place` flag is not reproduced, because it is a
	// second latch for the one fact this one already records.
	checking := writer == writerFile
	awaitingTarget := false

	for ; cursor < len(args); cursor++ {
		token := args[cursor].Text

		if awaitingTarget {
			awaitingTarget = false
			if secretpath.IsSecret(token) {
				return true
			}

			continue
		}

		switch writer {
		case writerSed:
			checking = checking || isSedInPlace(token)
		case writerPerl:
			checking = checking || isPerlInPlace(token)
		case writerDd:
			if target, isOutput := strings.CutPrefix(token, "of="); isOutput && secretpath.IsSecret(target) {
				return true
			}

			continue
		case writerCurl, writerWget:
			target, awaits := fetchOutput(token, writer)
			if awaits {
				awaitingTarget = true

				continue
			}
			if secretpath.IsSecret(target) {
				return true
			}

			continue
		case writerNone, writerFile, writerDispatch:
		}

		if !checking || strings.HasPrefix(token, "-") {
			continue
		}
		if secretpath.IsSecret(token) {
			return true
		}
	}

	return false
}

// writerOf classifies a command word as a writer this rule knows how to read.
//
// A trailing path component counts, exactly as it does for the git binary: `/bin/cp` is cp, and
// requiring the bare name was a four-character bypass. Still deliberately narrow — `mycp` and
// `cp-foo` match nothing, and a trailing slash (`cp/`) matches nothing either, which is the same
// answer the bash's `*/cp` glob gives.
//
// `git` is deliberately NOT a dispatcher, though it was at first. `git mv` is not cp: it renames a
// file git already TRACKS, so no secret content enters the repo that was not already in it, and
// `git mv old.env new.env` was denied with a message claiming a .env-family file was being written
// from Bash. It is not. The rule that motivated examining git-led commands at all is the REDIRECT
// rule above — `git status > .env` and `git config -l > .env`, a plausible credential dump — and
// that path never ran through here.
func writerOf(token string) writerKind {
	switch baseCommand(token) {
	case "tee", "cp", "mv", "install", "rsync", "ln":
		return writerFile
	case "sed":
		return writerSed
	case "perl", "ruby":
		return writerPerl
	case "dd":
		return writerDd
	case "curl":
		return writerCurl
	case "wget":
		return writerWget
	case "busybox", "toybox":
		return writerDispatch
	default:
		return writerNone
	}
}

// isSedInPlace reports whether a sed argument turns on in-place editing, which is the only mode in
// which sed writes the file it reads.
//
// BSD sed takes a MANDATORY backup suffix (`sed -i "" s/a/b/ f`) and GNU sed takes none, so the
// short test is `-i` plus anything: that is one arm for both platforms, and it is also what
// catches `-i.bak` and the glued `-ie` — the spelling that let `sed -ie "s/a/b/" .env` through.
// It may follow other bare flags (`-Ei`), up to the first letter that takes a value (`-ne s/i/j/`),
// and BSD also spells it `-I`. `--i…` is in-place in any of getopt's abbreviations: sed has no
// other long option starting with `i`.
func isSedInPlace(token string) bool {
	if strings.HasPrefix(token, "--") {
		return strings.HasPrefix(token, "--i")
	}
	letters, isFlag := strings.CutPrefix(token, "-")
	if !isFlag {
		return false
	}
	letters = strings.TrimLeft(letters, "nErsuzab")

	return strings.HasPrefix(letters, "i") || strings.HasPrefix(letters, "I")
}

// isPerlInPlace reports whether a perl or ruby argument turns on in-place editing.
//
// Both CLUSTER their switches (`-pi`, `-pi.bak`, `-w -i -e`), so any single-dash cluster
// containing an `i` counts. Over-approximating here only ARMS the check; a secret-shaped filename
// still has to follow for anything to be denied. A long option is excluded from that test, or
// `--include` would arm it.
func isPerlInPlace(token string) bool {
	switch {
	case token == "--in-place", strings.HasPrefix(token, "--in-place="):
		return true
	case strings.HasPrefix(token, "--"):
		return false
	default:
		return strings.HasPrefix(token, "-") && strings.Contains(token[1:], "i")
	}
}

// fetchOutput reads one curl or wget argument as its output option: the target it names, and
// whether the target is instead the NEXT word.
//
// curl and wget spell the same thing four ways each, and only curl's were handled: wget's long
// form (`--output-document=.env`) and its attached short form (`-O.env`) both allowed while the
// separate-word `wget -O .env` denied. Same operator, same target, same harm.
//
// The bare spellings are tested FIRST, in the bash's own order: reached by the attached arms
// instead, `-o` alone would be read as an attached target of the empty string and the following
// word — the real target — would never be checked. `-o` and `-O` stay distinct options throughout,
// since `-O-` is wget's spelling of "write to stdout" and `-` is not a filename.
//
// wget also accepts any unique abbreviation of --output-document. curl's --output-dir is not one.
func fetchOutput(token string, writer writerKind) (target string, awaits bool) {
	switch token {
	case "-o", "-O", "--output":
		return "", true
	}

	for _, option := range []string{"--output=", "-o", "-O"} {
		if value, ok := strings.CutPrefix(token, option); ok {
			return value, false
		}
	}

	if strings.HasPrefix(token, "--") {
		name, value, attached := strings.Cut(token, "=")
		if name != "--output-d" && !strings.HasPrefix(name, "--output-do") {
			return "", false
		}

		return value, !attached
	}

	return clusterOutput(token, writer)
}

// clusterOutput finds the output option inside a short cluster (`-sSLo .env`, `-qO.env`), stopping
// at the first letter that takes a value of its own.
func clusterOutput(token string, writer writerKind) (target string, awaits bool) {
	letters, isFlag := strings.CutPrefix(token, "-")
	if !isFlag {
		return "", false
	}

	output, valued := "o", "AbcCdDeEFHKmPQrtTuUwxXyYz"
	if writer == writerWget {
		output, valued = "Oo", "aeiBtTwQPUlARDIX"
	}
	for i := range len(letters) {
		if strings.IndexByte(output, letters[i]) >= 0 {
			target = letters[i+1:]

			return target, target == ""
		}
		if strings.IndexByte(valued, letters[i]) >= 0 {
			break
		}
	}

	return "", false
}
