// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

// Package export renders an AI answer with its question, sources and metadata as a Markdown file.
// The desktop app (apps/desktop/src/app/workspace/answer-export.ts) produces the same format.
package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/md-indexer/internal/ai/model"
)

// Meta is the context of an answer that the answer itself does not carry.
type Meta struct {
	Date  time.Time
	Vault string
	Mode  string
}

// noteFields are the fields of the vault's note template that the user fills in after the export.
const noteFields = `status:
notebook:
tags: []
uses: []
depends_on: []
contains: []
references: []
adr: []
relation: []
source: ""
`

// Markdown renders the answer: YAML front matter (the note template, with the question as title, plus
// model, provider, locality, intent, mode, vault and scope), the question as heading, the answer text
// unchanged (its [Doc: ...] citations included), a "Quellen" section and, if any, a "Wissenslücken" section.
func Markdown(ans *model.Answer, meta Meta) string {
	var b strings.Builder
	field := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s\n", key, quote(value))
		}
	}
	b.WriteString("---\ntype:\n")
	field("title", oneLine(ans.Question))
	b.WriteString(noteFields)
	field("model", ans.Model)
	field("provider", ans.Provider)
	field("locality", ans.Locality)
	field("intent", string(ans.Intent))
	field("mode", meta.Mode)
	field("vault", meta.Vault)
	// Text, not a list: md-indexer reads front matter lists of typed notes as entity relations.
	field("scope", strings.Join(scopeItems(ans.Plan), ", "))
	fmt.Fprintf(&b, "creation date: %s\n", meta.Date.Format("2006-01-02 15:04"))
	fmt.Fprintf(&b, "modification date: %s\n", meta.Date.Format("2006-01-02 15:04:05"))
	b.WriteString("---\n\n")

	fmt.Fprintf(&b, "# %s\n\n", oneLine(ans.Question))
	b.WriteString(strings.TrimSpace(ans.Answer))
	b.WriteString("\n")

	if len(ans.Sources) > 0 {
		b.WriteString("\n## Quellen\n\n")
		for _, s := range ans.Sources {
			b.WriteString("- " + citation(s))
			if s.Source != nil && s.Source.Name != "" {
				fmt.Fprintf(&b, " (Originalquelle: %s)", s.Source.Name)
			}
			if note := statusNote(s.Status); note != "" {
				b.WriteString(" – " + note)
			}
			b.WriteString("\n")
		}
	}
	if len(ans.Gaps) > 0 {
		b.WriteString("\n## Wissenslücken\n\n")
		for _, g := range ans.Gaps {
			fmt.Fprintf(&b, "- **%s**: %s\n", g.Entity, g.Reason)
		}
	}
	return b.String()
}

// citation renders a source in the citation form of the answers, [Doc: path#section].
func citation(s model.SourceCitation) string {
	if s.Section != "" {
		return fmt.Sprintf("[Doc: %s#%s]", s.Path, s.Section)
	}
	return fmt.Sprintf("[Doc: %s]", s.Path)
}

func statusNote(st model.CitationStatus) string {
	switch st {
	case model.CitationPathOnly:
		return "zitierter Abschnitt nicht im Kontext"
	case model.CitationContext:
		return "im Kontext, nicht zitiert"
	}
	return ""
}

// scopeItems flattens the active scopes into paths and #tags.
func scopeItems(plan *model.RetrievalPlanInfo) []string {
	if plan == nil {
		return nil
	}
	var out []string
	for _, s := range plan.Scope {
		out = append(out, s.Paths...)
		for _, t := range s.Tags {
			out = append(out, "#"+t)
		}
	}
	return out
}

// quote renders a YAML scalar as a JSON string, which every YAML parser reads as a double-quoted string.
// Like JavaScript's JSON.stringify it does not escape HTML, so the desktop app's export is identical.
func quote(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(buf.String(), "\n")
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
