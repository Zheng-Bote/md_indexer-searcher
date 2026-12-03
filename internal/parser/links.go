// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

var (
	fenceRegex = regexp.MustCompile("^\\s*(```|~~~)")
	// A wikilink; "]](" ends a Markdown link whose text is in brackets, e.g. "[[1]](#note)".
	noteLinkRegex = regexp.MustCompile(`\[\[([^\[\]\n]+)\]\](\(?)`)
	// A Markdown link to a note, e.g. "[Setup](../Setup%20Guide.md#first)".
	fileLinkRegex = regexp.MustCompile(`\]\(<?([^()<>\n]+?\.md)(?:#[^()\n]*)?>?\)`)
	unescape      = strings.NewReplacer(`\|`, "|", `\_`, "_")
)

// LinkTargets returns the titles of the notes that markdown links to, via wikilinks or Markdown links
// to .md files. Code is skipped, as is text that only looks like a wikilink: URLs, shell tests
// ("[[ -f x ]]"), POSIX classes ("[[.a.]]") and other targets that cannot be a note name.
func LinkTargets(markdown string) []string {
	var out []string
	add := func(raw string) {
		raw = unescape.Replace(raw)
		name, _, _ := strings.Cut(raw, "|")
		name, _, _ = strings.Cut(name, "#")
		if strings.HasPrefix(raw, " ") || strings.ContainsAny(name, `*"<>:?`) {
			return
		}
		if t := normalizeLinkTarget(raw); t != "" && !strings.ContainsAny(t[:1], ".=") {
			out = append(out, t)
		}
	}
	fence := ""
	for _, line := range strings.Split(markdown, "\n") {
		if m := fenceRegex.FindStringSubmatch(line); m != nil {
			if fence == "" {
				fence = m[1]
			} else if fence == m[1] {
				fence = ""
			}
			continue
		}
		if fence != "" || !strings.Contains(line, "[") {
			continue
		}
		line = inlineCodeRegex.ReplaceAllString(line, " ")
		for _, m := range noteLinkRegex.FindAllStringSubmatch(line, -1) {
			if m[2] == "" {
				add(m[1])
			}
		}
		for _, m := range fileLinkRegex.FindAllStringSubmatch(line, -1) {
			// A decoded '#' belongs to the file name; the anchor is already cut off.
			if target, err := url.PathUnescape(m[1]); err == nil && !strings.Contains(target, "://") {
				out = append(out, strings.TrimSuffix(path.Base(target), ".md"))
			}
		}
	}
	return out
}
