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

// Markdown renders the answer: YAML front matter (question, date, model, provider, locality, mode,
// intent, vault, scope), the question as heading, the answer text unchanged (its [Doc: ...] citations
// included), a "Quellen" section and, if any, a "Wissenslücken" section.
func Markdown(ans *model.Answer, meta Meta) string {
	var b strings.Builder
	b.WriteString("---\n")
	field := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s\n", key, quote(value))
		}
	}
	field("question", ans.Question)
	field("date", meta.Date.Format(time.RFC3339))
	field("model", ans.Model)
	field("provider", ans.Provider)
	field("locality", ans.Locality)
	field("mode", meta.Mode)
	field("intent", string(ans.Intent))
	field("vault", meta.Vault)
	if s := scopeItems(ans.Plan); len(s) > 0 {
		fmt.Fprintf(&b, "scope: %s\n", jsonText(s))
	}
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
func quote(s string) string {
	return jsonText(s)
}

// jsonText encodes v like JavaScript's JSON.stringify (no HTML escaping), so the desktop app's
// export is byte-identical.
func jsonText(v interface{}) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
