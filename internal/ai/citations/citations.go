// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package citations

import (
	"regexp"
	"strings"

	"github.com/md-indexer/internal/ai/model"
)

var citationRegex = regexp.MustCompile(`\[Doc:\s*([^\]#]+)(?:#([^\]]+))?\]`)

// contextSectionSeparator separates path and section in the context block labels
// (`Document: <path> > <section>`); models often copy that form into their citations.
const contextSectionSeparator = " > "

// ExtractCitations extracts all `[Doc: <path>#<section>]` citations from the generated answer.
// `[Doc: <path> > <section>]`, the form of the context block labels, is accepted as well.
func ExtractCitations(text string) []model.SourceCitation {
	matches := citationRegex.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}

	seen := make(map[string]bool)
	var citations []model.SourceCitation

	for _, m := range matches {
		path := strings.TrimSpace(m[1])
		sec := ""
		if len(m) > 2 {
			sec = strings.TrimSpace(m[2])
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
