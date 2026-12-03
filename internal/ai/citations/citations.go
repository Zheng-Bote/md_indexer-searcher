// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package citations

import (
	"regexp"
	"strings"

	"github.com/md-indexer/internal/ai/model"
)

var (
	// citationRegex matches `[Doc: <path>#<section>]` (group 1) and numbered context references like
	// `[Source: N]`, `[Source N]` and `[Source [N]]` (group 2), which models copy from the block labels.
	// Both forms may list several sources.
	citationRegex = regexp.MustCompile(`\[Doc:\s*([^\]]+)\]|\[Sources?:?\s*(\[?\d{1,4}\]?(?:\s*[,;]\s*(?:Source:?\s*)?\[?\d{1,4}\]?)*)\]`)
	// docSeparator separates documents in one bracket: `[Doc: a.md#X, Doc: b.md]`. A plain comma may be
	// part of a section title.
	docSeparator = regexp.MustCompile(`\s*[,;]\s*Doc:\s*`)
	numberRegex  = regexp.MustCompile(`\d+`)
)

// contextSectionSeparator separates path and section in the context block labels
// (`Document: <path> > <section>`); models often copy that form into their citations.
const contextSectionSeparator = " > "

// ExtractCitations extracts all `[Doc: <path>#<section>]` citations from the generated answer.
// `[Doc: <path> > <section>]`, the form of the context block labels, is accepted as well.
// Numbered references (`[Source: N]`, `[Doc: N#<section>]`) are returned with the number as path;
// see BlockNumber.
func ExtractCitations(text string) []model.SourceCitation {
	matches := citationRegex.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}

	seen := make(map[string]bool)
	var citations []model.SourceCitation
	add := func(path, sec string) {
		key := path + "#" + sec
		if path != "" && !seen[key] {
			seen[key] = true
			citations = append(citations, model.SourceCitation{Path: path, Section: sec})
		}
	}

	for _, m := range matches {
		for _, n := range numberRegex.FindAllString(m[2], -1) {
			add(n, "")
		}
		for _, doc := range docSeparator.Split(m[1], -1) {
			path, sec, _ := strings.Cut(doc, "#")
			if strings.TrimSpace(sec) == "" {
				if p, s, ok := strings.Cut(path, contextSectionSeparator); ok {
					path, sec = p, s
				}
			}
			add(strings.TrimSpace(path), strings.TrimSpace(sec))
		}
	}

	return citations
}

// BlockNumber reports whether a citation path is a 1-based context block number (`[Source: 3]`,
// `[Doc: 3#Setup]`) rather than a document path.
func BlockNumber(path string) (int, bool) {
	if path == "" || len(path) > 4 {
		return 0, false
	}
	n := 0
	for _, r := range path {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, n > 0
}
