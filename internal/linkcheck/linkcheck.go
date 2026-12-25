// Package linkcheck checks that every internal Markdown link in a repo resolves: that the file exists,
// that a `#fragment` names a heading in it, and that a `file.md §N` mention names a `## N.` heading.
//
// The §N check is a range check. It cannot tell that §4 is the section the author meant, only that
// there is a §4.
package linkcheck

import (
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Run checks the repo at root and reports to w. ok is false when something is broken, or when there was
// no Markdown to check: a pass over nothing would certify nothing.
func Run(root string, w io.Writer) (ok bool, err error) {
	files, err := markdownFiles(root)
	if err != nil {
		return false, err
	}
	if len(files) == 0 {
		fmt.Fprintf(w, "No markdown files found under %s — nothing to check.\n", root)

		return false, nil
	}

	c := checker{root: root, w: w, files: files, docs: map[string]document{}}
	for _, file := range files {
		if err := c.checkLinks(file); err != nil {
			return false, err
		}
	}
	for _, file := range files {
		if err := c.checkSectionRefs(file); err != nil {
			return false, err
		}
	}
	c.summarise()

	return !c.broken, nil
}

type checker struct {
	root   string
	w      io.Writer
	files  []string
	docs   map[string]document
	broken bool

	links, anchors, refs int
}

// markdownFiles lists the repo's Markdown, slash-separated and relative to root.
func markdownFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if skipped(rel) {
				return filepath.SkipDir
			}

			return nil
		}
		if strings.HasSuffix(rel, ".md") {
			files = append(files, rel)
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the Markdown files: %w", err)
	}

	return files, nil
}

// skipped reports whether a directory is left out: other people's files, agent scratch, and the
// fixtures, whose broken links are what they are for.
func skipped(dir string) bool {
	switch dir {
	case ".git", ".mastergauge", "node_modules", "tests/fixtures":
		return true
	}

	return path.Base(dir) == ".superpowers" ||
		strings.HasPrefix(dir, "evals/cases/") && path.Base(dir) == "repo"
}

func (c *checker) document(file string) (document, error) {
	if doc, cached := c.docs[file]; cached {
		return doc, nil
	}
	text, err := os.ReadFile(c.path(file))
	if err != nil {
		return document{}, fmt.Errorf("read a Markdown file: %w", err)
	}
	doc := parse(string(text))
	c.docs[file] = doc

	return doc, nil
}

func (c *checker) path(file string) string {
	return filepath.Join(c.root, filepath.FromSlash(file))
}

func (c *checker) report(format string, args ...any) {
	c.broken = true
	fmt.Fprintf(c.w, format+"\n", args...)
}

func (c *checker) checkLinks(file string) error {
	doc, err := c.document(file)
	if err != nil {
		return err
	}
	if doc.unclosed {
		c.report("UNCLOSED-FENCE: %s (ends inside a code fence; everything after the opening marker would be silently unchecked)", file)
	}
	for _, link := range doc.links {
		if err := c.checkLink(file, link); err != nil {
			return err
		}
	}

	return nil
}

// external matches what lives elsewhere: `//host/x` has the scheme of the page around it.
var external = regexp.MustCompile(`^(//|https?://|mailto:|tel:)`)

func (c *checker) checkLink(file, link string) error {
	link = strings.Trim(trailingTitle.ReplaceAllString(link, ""), whitespace)
	if inner, bracketed := strings.CutPrefix(link, "<"); bracketed && strings.HasSuffix(inner, ">") {
		link = strings.TrimSuffix(inner, ">")
	}
	if link == "" || external.MatchString(link) {
		return nil
	}
	c.links++

	name, anchor, _ := strings.Cut(link, "#")
	name, anchor = decode(name), decode(anchor)
	target := file
	switch {
	case strings.HasPrefix(name, "/"):
		// GitHub resolves these against the root of the repo.
		target = "." + name
	case name != "":
		target = path.Dir(file) + "/" + name
	}
	// Whether a link is good must not depend on files the repo does not own.
	if !filepath.IsLocal(target) {
		c.report("OUT-OF-REPO: %s -> %s (resolves outside the repository being scanned)", file, link)

		return nil
	}
	target = path.Clean(target)
	info, err := os.Stat(c.path(target))
	if exists := err == nil; !exists {
		c.report("BROKEN: %s -> %s", file, link)

		return nil
	}

	if anchor == "" || info.IsDir() || !strings.HasSuffix(target, ".md") {
		return nil
	}
	c.anchors++
	doc, err := c.document(target)
	if err != nil {
		return err
	}
	if !doc.anchors[anchor] {
		c.report("BROKEN-ANCHOR: %s -> %s (no heading matches #%s in %s)", file, link, anchor, target)
	}

	return nil
}

// decode resolves %XX escapes. A stray `%` leaves the text as it is.
func decode(s string) string {
	if decoded, err := url.PathUnescape(s); err == nil {
		return decoded
	}

	return s
}

func (c *checker) checkSectionRefs(file string) error {
	doc, err := c.document(file)
	if err != nil {
		return err
	}
	for _, ref := range doc.refs {
		c.refs++
		target := c.resolve(file, ref.file)
		if target == "" {
			c.report("BROKEN-SECTION: %s -> %s §%s (could not resolve '%s' to a file)", file, ref.file, ref.section, ref.file)

			continue
		}
		cited, err := c.document(target)
		if err != nil {
			return err
		}
		if !cited.sections[ref.section] {
			c.report("BROKEN-SECTION: %s -> %s §%s (no '## %s.' heading in %s)", file, ref.file, ref.section, ref.section, target)
		}
	}

	return nil
}

// resolve finds the file a §N mention names: beside the citing file, from the root, under standards/,
// or, as prose usually has it, by a bare name that only one file in the repo carries.
func (c *checker) resolve(file, name string) string {
	for _, candidate := range []string{path.Dir(file) + "/" + name, name, "standards/" + name} {
		if !filepath.IsLocal(candidate) {
			continue
		}
		candidate = path.Clean(candidate)
		if info, err := os.Stat(c.path(candidate)); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}

	found := ""
	for _, other := range c.files {
		if path.Base(other) != path.Base(name) {
			continue
		}
		if found != "" {
			return ""
		}
		found = other
	}

	return found
}

// summarise claims success only for the kinds of reference the repo actually had.
func (c *checker) summarise() {
	if c.broken {
		fmt.Fprintln(c.w, "Broken internal links or section references found.")

		return
	}
	fmt.Fprintf(c.w, "Checked %d markdown file(s): %d internal link(s), %d anchor(s), %d §N section reference(s).\n",
		len(c.files), c.links, c.anchors, c.refs)
	if c.links > 0 {
		fmt.Fprintln(c.w, "All internal links resolve.")
	}
	if c.anchors > 0 {
		fmt.Fprintln(c.w, "All #anchor fragments resolve.")
	}
	if c.refs > 0 {
		fmt.Fprintln(c.w, "All §N section references are in range.")
	}
	if c.links+c.anchors+c.refs == 0 {
		fmt.Fprintln(c.w, "No links, anchors or §N section references present — nothing was verified.")
	}
}
