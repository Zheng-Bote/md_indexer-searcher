// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package citations

import (
	"regexp"
	"strings"

	"github.com/md-indexer/internal/ai/model"
)

// citationRegex matches `[Doc: <path>#<section>]` (groups 1, 2) and numbered context references
// `[Source: N]`, `[Source N]` and `[Source [N]]` (group 3), which models copy from the block labels.
var citationRegex = regexp.MustCompile(`\[Doc:\s*([^\]#]+)(?:#([^\]]+))?\]|\[Source:?\s*\[?(\d{1,4})\]?\]`)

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

	for _, m := range matches {
		path := strings.TrimSpace(m[1])
		sec := strings.TrimSpace(m[2])
		if m[3] != "" {
			path = m[3]
		}
		if sec == "" {
			if p, s, ok := strings.Cut(path, contextSectionSeparator); ok {
				path, sec = strings.TrimSpace(p), strings.TrimSpace(s)
			}
		}

		key := path + "#" + sec
		if !seen[key] {
			seen[key] = true
			citations = append(citations, model.SourceCitation{
				Path:    path,
				Section: sec,
			})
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
