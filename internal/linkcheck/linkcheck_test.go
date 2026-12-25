package linkcheck

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture trees in tests/gates/check-links.test.sh cover the report. These cover the parsing.

func TestAnchorsFollowGitHub(t *testing.T) {
	for title, want := range map[string]string{
		"Build & deploy":          "build--deploy",
		"Setup — local":           "setup--local",
		"Café Écrit":              "café-écrit",
		"Đo lường ỨNG DỤNG":       "đo-lường-ứng-dụng",
		"Use `net/http` now":      "use-nethttp-now",
		"See [docs](README.md)":   "see-docs",
		"What's new in v1.2? 🎉  ": "whats-new-in-v12-",
		"snake_case - kebab":      "snake_case---kebab",
	} {
		if got := slugOf(title); got != want {
			t.Errorf("slugOf(%q) = %q, want %q", title, got, want)
		}
	}

	doc := parse("## Same\n\n## Same\n\n## Same\n")
	for _, anchor := range []string{"same", "same-1", "same-2"} {
		if !doc.anchors[anchor] {
			t.Errorf("repeated heading: no anchor %q in %v", anchor, doc.anchors)
		}
	}
}

func TestStripSpans(t *testing.T) {
	for line, want := range map[string]string{
		"a `b` c":             "a  c",
		"``[x](no`.md)`` end": " end",
		"open `a b":           "open `a b",
		"a ``b` c":            "a ``b` c",
		"`a` `b`":             " ",
	} {
		if got := stripSpans(line); got != want {
			t.Errorf("stripSpans(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestSectionRefs(t *testing.T) {
	for text, want := range map[string]string{
		"see testing.md §3":             "testing.md:3",
		"see a.md §1/§2, b.md (§4–§5)":  "a.md:1 a.md:2 b.md:4 b.md:5",
		"see a.md\n§3, 4":               "a.md:3 a.md:4",
		"see a.md for this, unlike §3":  "",
		"see a.md\n\n§3":                "",
		"```\nsee a.md §3\n```":         "",
		"see [a.md](docs/a.md) §7 here": "docs/a.md:7",
	} {
		var got []string
		for _, ref := range parse(text).refs {
			got = append(got, ref.file+":"+ref.section)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestDestinations(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"my file.md": "# Café\n",
		"README.md":  "# Kit\n\n[a](my%20file.md) [b](my%20file.md#caf%C3%A9) [c](<my file.md>)\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if ok, err := Run(root, &out); !ok || err != nil {
		t.Errorf("encoded and bracketed names: ok=%v err=%v\n%s", ok, err, &out)
	}
}

// An unreadable tree is an error, never a pass.
func TestMissingRootIsAnError(t *testing.T) {
	var out bytes.Buffer
	if ok, err := Run(filepath.Join(t.TempDir(), "gone"), &out); ok || err == nil {
		t.Errorf("got ok=%v err=%v, want an error", ok, err)
	}
}
