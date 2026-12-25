package linkcheck

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const whitespace = " \t\r\v\f"

// document is what one Markdown file contributes to the check.
type document struct {
	links    []string
	refs     []sectionRef
	anchors  map[string]bool
	sections map[string]bool // the N of every `## N. ` heading
	unclosed bool            // the file ends inside a code fence
}

// sectionRef is a `file.md §N` mention in prose.
type sectionRef struct {
	file, section string
}

// linkTitle is a CommonMark title: "double-quoted", 'single-quoted' or (parenthesised).
const linkTitle = `("[^"]*"|'[^']*'|\([^)]*\))`

var (
	// One level of brackets inside the destination, for a (title) and for URLs that contain them.
	inlineLink = regexp.MustCompile(`\]\((([^()]|\([^()]*\))+)\)`)
	// A definition is a destination, an optional title, and nothing else: `[Note]: remember to …` is prose.
	definition    = regexp.MustCompile(`^\s{0,3}\[[^\]]+\]:\s*((<[^<>]*>|\S+)(\s+` + linkTitle + `)?)\s*$`)
	trailingTitle = regexp.MustCompile(`\s+` + linkTitle + `\s*$`)

	heading       = regexp.MustCompile(`^#{1,6}\s+(.*)$`)
	linkTarget    = regexp.MustCompile(`\]\([^)]*\)`)
	numberedTitle = regexp.MustCompile(`^## ([0-9]+)\. `)

	// `testing.md §3`, and the further numbers of `§3/§4` or `§3–5`.
	firstRef = regexp.MustCompile(`([A-Za-z0-9_./-]+\.md)[^§A-Za-z]{0,20}§([0-9]+)`)
	nextRef  = regexp.MustCompile(`^[–—,;/-]\s{0,2}§?([0-9]+)`)
)

func parse(text string) document {
	doc := document{anchors: map[string]bool{}, sections: map[string]bool{}}
	var (
		state       blocks
		definitions []string
		paragraph   []string
		slugs       = map[string]int{}
	)
	endParagraph := func() {
		doc.refs = append(doc.refs, sectionRefs(strings.Join(paragraph, " "))...)
		paragraph = nil
	}

	for line := range strings.SplitSeq(text, "\n") {
		if number := numberedTitle.FindStringSubmatch(line); number != nil {
			doc.sections[number[1]] = true
		}
		kind := state.classify(line)
		if kind != prose {
			endParagraph()

			continue
		}
		paragraph = append(paragraph, line)
		if title := heading.FindStringSubmatch(line); title != nil {
			doc.anchors[uniqueSlug(title[1], slugs)] = true
		}
		text := stripSpans(line)
		for _, link := range inlineLink.FindAllStringSubmatch(text, -1) {
			doc.links = append(doc.links, link[1])
		}
		if link := definition.FindStringSubmatch(text); link != nil {
			definitions = append(definitions, link[1])
		}
	}
	endParagraph()
	doc.links = append(doc.links, definitions...)
	doc.unclosed = state.fence != ""

	return doc
}

// uniqueSlug is the anchor GitHub gives a heading. A repeated one is numbered from -1.
func uniqueSlug(title string, seen map[string]int) string {
	slug := slugOf(title)
	count := seen[slug]
	seen[slug]++
	if count > 0 {
		slug += "-" + strconv.Itoa(count)
	}

	return slug
}

// slugOf lowercases a heading, drops everything but letters, digits, `_` and `-`, and turns each space
// into a hyphen. Code keeps its text and a link keeps only its label.
func slugOf(title string) string {
	title = linkTarget.ReplaceAllString(strings.TrimRight(title, whitespace), "")

	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-', unicode.In(r, unicode.L, unicode.M, unicode.Nd, unicode.Pc):
			return unicode.ToLower(r)
		default:
			return -1
		}
	}, title)
}

func sectionRefs(paragraph string) []sectionRef {
	var refs []sectionRef
	for {
		match := firstRef.FindStringSubmatchIndex(paragraph)
		if match == nil {
			return refs
		}
		file := paragraph[match[2]:match[3]]
		refs = append(refs, sectionRef{file, paragraph[match[4]:match[5]]})
		paragraph = paragraph[match[1]:]
		for {
			next := nextRef.FindStringSubmatchIndex(paragraph)
			if next == nil {
				break
			}
			refs = append(refs, sectionRef{file, paragraph[next[2]:next[3]]})
			paragraph = paragraph[next[1]:]
		}
	}
}
