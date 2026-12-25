package kitsync

import (
	"regexp"
	"strings"
)

// marker is what .mastergauge.toml says: the version the repo pins and the files it means to keep
// different. Only the two keys this check needs are read, line by line, as scripts/check-sync.sh does.
type marker struct {
	version    string
	divergence []divergence
}

// divergence is one entry of the `diverge` list: "file :: its hash :: the kit file's hash :: reason".
type divergence struct {
	file, hash, kitHash, reason string
}

const fieldSeparator = " :: "

var (
	versionLine  = regexp.MustCompile(`^version\s*=\s*"([^"]+)"`)
	divergeStart = regexp.MustCompile(`^diverge\s*=`)
	listEnd      = regexp.MustCompile(`\]\s*(#.*)?$`)
	quoted       = regexp.MustCompile(`"([^"]*)"`)
)

func parseMarker(text string) marker {
	var m marker
	inList, listed := false, false
	for line := range strings.SplitSeq(text, "\n") {
		if version := versionLine.FindStringSubmatch(line); version != nil && m.version == "" {
			m.version = version[1]
		}
		if listed || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if divergeStart.MatchString(line) {
			inList = true
		}
		if !inList {
			continue
		}
		for _, entry := range quoted.FindAllStringSubmatch(line, -1) {
			if entry[1] != "" {
				m.divergence = append(m.divergence, parseDivergence(entry[1]))
			}
		}
		listed = listEnd.MatchString(line)
	}

	return m
}

func parseDivergence(entry string) divergence {
	const fields = 4
	parts := append(strings.SplitN(entry, fieldSeparator, fields), make([]string, fields)...)

	return divergence{file: parts[0], hash: parts[1], kitHash: parts[2], reason: parts[3]}
}

func (d divergence) String() string {
	return strings.Join([]string{d.file, d.hash, d.kitHash, d.reason}, fieldSeparator)
}

// declared returns the first entry for file, or nil.
func (m marker) declared(file string) *divergence {
	for i := range m.divergence {
		if m.divergence[i].file == file {
			return &m.divergence[i]
		}
	}

	return nil
}
