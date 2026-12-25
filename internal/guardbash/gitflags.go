// Package guardbash is the PreToolUse(Bash) guard: it denies narrow, unambiguous policy
// violations in a shell command and allows everything else. Port of hooks/guard-bash.sh,
// decision for decision.
//
// This file holds the model of git's own command-line grammar, which the deny rules consult
// before they claim a flag was used. Three things about that grammar are not optional, and each
// of them cost the bash guard a bug before it was understood:
//
//   - A short-flag CLUSTER (`-nq`) carries several flags in one token, so a rule that only ever
//     compared whole tokens against `-n` missed the `-n` in `-nq` entirely.
//   - A value-taking short flag ends the cluster: `-mnote` is `-m note`, so the letters after
//     `m` are a commit message and not flags at all.
//   - A config KEY is case-insensitive to git, so `core.hookspath` is `core.hooksPath`.
//
// Read in the direction of the failure mode: this guard's bad outcome is a silent allow — a
// policy violation that produces no deny and therefore no failing test — so each function below
// is written to be wrong in the safe direction where it can be, and to match the bash exactly
// where "safe" is not well-defined.
package guardbash

import "strings"

// The valid short-flag letters, and the value-taking subset of them, per git subcommand. Copied
// byte for byte from hooks/guard-bash.sh, where the reasoning for each letter lives; the parts
// that matter for the deny rules are repeated here because a missing letter is invisible.
const (
	// ShortCommit is every short flag `git commit` accepts. A token counts as a cluster only
	// if EVERY letter is valid for the subcommand — that is what keeps `-ufqv` a cluster and
	// `-standards` a word.
	ShortCommit = "amneqvsFCcpuSoizt"

	// ShortPush is every short flag `git push` accepts. `d` (--delete) and `o`
	// (--push-option) belong here even though neither is a bypass: because a cluster requires
	// EVERY letter to be valid, an omitted letter makes the whole token "not a cluster" and so
	// HIDES the dangerous letter sitting next to it. Leaving them out meant `git push -fd
	// origin topic` — a real force-delete — was not recognised as containing `-f` at all.
	ShortPush = "fnqvu46do"

	// ValueCommit is the `git commit` short flags that take their value attached. The scan
	// stops at the first of these, because everything after it is that flag's value rather
	// than more flag letters — so `-mnote` is `-m note` and `-amnote` is `-am note`, neither
	// of them a cluster containing `-n`.
	//
	// `u` is here for its optional value: `-uno` is --untracked-files=no, not a cluster with `-n`.
	ValueCommit = "mCcFtSu"

	// ValuePush is the same for `git push`: `o` (--push-option) takes a value, so `-of` is
	// push-option `f`, not a force-push.
	ValuePush = "o"

	// ShortAm and ValueAm are the same two sets for `git am`, whose `-n` is --no-verify.
	ShortAm = "in3qsukmcrCpS"
	ValueAm = "CpS"
)

// hooksPathKey is git's hook-bypass config key, in the canonical spelling. IsHooksPathKey
// compares against it without regard to case.
const hooksPathKey = "core.hooksPath"

// ClusterHas reports whether the argv word token is a short-flag cluster for a subcommand whose
// legal letters are valid, and whether the flag want appears in it. valueTaking is the subset of
// valid whose flags take an attached value.
//
// Two rules do the work, and both are load-bearing:
//
// A token is a cluster only if it begins with a single `-` and every character up to the first
// value-taking letter is a legal flag letter. That is what makes `-standards` a word rather than a cluster containing `-n`, and
// what makes `--no-verify` not a cluster at all. There is no length cap, deliberately: any fixed
// ceiling is defeated by padding a real flag with harmless repeated valid letters (`-nqqqqqqq`).
//
// The scan then stops at the first value-taking letter, at EVERY position and not just the
// first. Checking only position 0 read `-amnote` as the cluster `amnote`, so `git commit -amnote`
// denied with a message wrongly claiming `-n` had been used — the same defect as the earlier
// `-mnote` fix, one position over. Letters after the value-taking one are the value: they are
// neither validated nor searched, so they may be anything: `-nm"fix bug"` is `-n -m "fix bug"`.
//
// Digits count because `git push` has `-4` and `-6`: a letters-only test read `-f4` as a word and
// hid its `f`. A digit that is not a real flag still fails the valid test below.
func ClusterHas(token, valid, want, valueTaking string) bool {
	// A single leading dash, then at least one character. A second dash is no legal letter, so a
	// long option fails the valid test below.
	if len(token) < 2 || token[0] != '-' {
		return false
	}

	body := token[1:]

	// clusterLen delimits the prefix of body that is really flag letters. The letter which
	// STOPS the scan is included in it, because that flag was still used: `-mnote` does
	// contain `-m`. Absent any value-taking letter, the whole body is the cluster.
	clusterLen := len(body)
	for i := range len(body) {
		if strings.IndexByte(valid, body[i]) < 0 {
			return false
		}
		if strings.IndexByte(valueTaking, body[i]) >= 0 {
			clusterLen = i + 1
			break
		}
	}

	return strings.Contains(body[:clusterLen], want)
}

// TakesValue reports whether the git flag token consumes the following word as its value under
// the given subcommand. The deny rules use it to skip over a value that would otherwise be read
// as a flag — a commit message of `--no-verify` must not trip the no-verify rule.
//
// Only the separate-word forms are listed. A flag whose value must be ATTACHED
// (`--force-with-lease=ref`, `-S<keyid>`) is deliberately absent: consuming the following word
// for one of those would swallow a real flag, and swallowing a flag is how a deny rule stops
// seeing the thing it was written to catch. `--force-with-lease` in particular must never be
// here — it is a bare flag as often as it is a valued one.
func TakesValue(subcommand, token string) bool {
	// rebase shares none of the message flags below: its `-m` is --merge, a BARE flag, and
	// consuming the word after it would hide `git rebase -m --no-verify`.
	if subcommand == "rebase" {
		switch token {
		case "-s", "--strategy", "-X", "--strategy-option", "-x", "--exec", "--onto":
			return true
		}

		return false
	}
	// Nor does am: its `-m` is --message-id, bare.
	if subcommand == "am" {
		switch token {
		case "-C", "-p", "--directory", "--exclude", "--include",
			"--patch-format", "--whitespace", "--quoted-cr":
			return true
		}

		return false
	}

	// Shared by every other subcommand.
	switch token {
	case "-m", "--message", "-F", "--file",
		"--author", "--date", "--cleanup", "--trailer", "--pathspec-from-file":
		return true
	}

	switch subcommand {
	case "commit":
		switch token {
		case "-C", "--reuse-message", "-c", "--reedit-message",
			"-t", "--template", "--fixup", "--squash":
			return true
		}
	case "push":
		switch token {
		case "-o", "--push-option", "--repo", "--receive-pack", "--exec":
			return true
		}
	case "merge", "pull":
		switch token {
		case "-s", "--strategy", "-X", "--strategy-option", "--into-name":
			return true
		}
	}

	return false
}

// IsHooksPathKey reports whether token is git's `core.hooksPath` config key, with or without an
// attached `=value`.
//
// GIT CONFIG KEY NAMES ARE CASE-INSENSITIVE — `git -c core.hookspath=X config --get
// core.hooksPath` returns X — and the guard's pattern was not, so a one-character change of case
// walked past the hook-bypass rule entirely.
//
// The fold is ASCII-only, and strings.EqualFold is deliberately NOT used: its simple Unicode
// folding makes U+212A KELVIN SIGN equal to `k`, so `core.hoo<U+212A>sPath` would match here
// while the bash's `[Kk]` bracket class rejects it. That flip only ever ADDS a deny, so it is not
// a hole — but this phase's exit criterion is making the SAME decisions as the bash, and an
// unplanned divergence, even a safe one, is noise in the differential signal the bash suite
// exists to provide. ASCII is also all that git's own config parser folds.
func IsHooksPathKey(token string) bool {
	key := token
	if i := strings.IndexByte(token, '='); i >= 0 {
		key = token[:i]
	}

	return equalFoldASCII(key, hooksPathKey)
}

// equalFoldASCII reports whether a and b are equal with ASCII letter case ignored — the `[Cc]`
// bracket classes of hooks/guard-bash.sh and nothing wider. See IsHooksPathKey for why the
// stdlib's strings.EqualFold is not used here.
func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range len(a) {
		if lowerASCII(a[i]) != lowerASCII(b[i]) {
			return false
		}
	}

	return true
}

// lowerASCII lower-cases an ASCII letter and leaves every other byte exactly as it is.
func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}

	return c
}
