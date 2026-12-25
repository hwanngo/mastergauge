package linkcheck

import (
	"regexp"
	"strings"
)

type lineKind int

const (
	prose lineKind = iota
	blank
	code
)

// blocks classifies the lines of one file, in order, as prose, blank or code.
//
// Each fence is closed only by its own marker, so a `~~~` shown inside a backquoted block does not end
// it. And a marker counts only within three columns of the list item it sits in: further in, it is part
// of an indented code sample. Getting either wrong hides the rest of the file from the check.
type blocks struct {
	fence      string // the marker that opened the current block, "" outside one
	listColumn int    // where the text of the innermost list item starts
	afterText  bool   // the previous line was not blank, so an indented line continues it
	indented   bool   // inside an indented code block
}

const (
	codeIndent = 4
	tabWidth   = 4
)

var listItem = regexp.MustCompile(`^\s*([-*+]|[0-9]+[.)])\s+`)

func (b *blocks) classify(line string) lineKind {
	trimmed := strings.TrimLeft(line, whitespace)
	if b.fence != "" {
		if strings.HasPrefix(trimmed, b.fence) {
			b.fence = ""
		}

		return code
	}
	if trimmed == "" {
		b.afterText = false

		return blank
	}

	column := indentOf(line)
	if column >= b.listColumn+codeIndent && (!b.afterText || b.indented) {
		b.afterText, b.indented = true, true

		return code
	}
	b.afterText, b.indented = true, false
	if column < b.listColumn {
		b.listColumn = 0
	}
	if marker := listItem.FindString(line); marker != "" {
		b.listColumn = len(marker)
	}
	if column < b.listColumn+codeIndent {
		for _, fence := range []string{"```", "~~~"} {
			if strings.HasPrefix(trimmed, fence) {
				b.fence = fence

				return code
			}
		}
	}

	return prose
}

func indentOf(line string) int {
	column := 0
	for _, c := range line {
		switch c {
		case ' ':
			column++
		case '\t':
			column += tabWidth
		default:
			return column
		}
	}

	return column
}

// stripSpans removes the inline code of one line. A span opened by N backquotes is closed by the next
// run of exactly N, which is how a span holds a backquote of its own. An unclosed run is plain text.
func stripSpans(line string) string {
	var out strings.Builder
	for line != "" {
		start := strings.IndexByte(line, '`')
		if start < 0 {
			break
		}
		out.WriteString(line[:start])
		run := runLength(line[start:])
		rest := line[start+run:]

		length := spanLength(rest, run)
		if length < 0 {
			out.WriteString(line[start : start+run])
			line = rest

			continue
		}
		line = rest[length:]
	}
	out.WriteString(line)

	return out.String()
}

// spanLength returns how many bytes a span takes up to and including its closing run, or -1.
func spanLength(rest string, run int) int {
	for i := 0; i < len(rest); {
		if rest[i] != '`' {
			i++

			continue
		}
		closing := runLength(rest[i:])
		i += closing
		if closing == run {
			return i
		}
	}

	return -1
}

func runLength(s string) int {
	return len(s) - len(strings.TrimLeft(s, "`"))
}
