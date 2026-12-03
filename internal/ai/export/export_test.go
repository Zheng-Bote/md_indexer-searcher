// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package export

import (
	"strings"
	"testing"
	"time"

	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/entities"
	"gopkg.in/yaml.v2"
)

const want = `---
type:
title: "Was nutzt der \"AuthService\" & <UserDB>? Kurz."
status:
notebook:
tags: []
uses: []
depends_on: []
contains: []
references: []
adr: []
relation: []
source: ""
model: "qwen3:30b"
provider: "ollama"
locality: "local"
intent: "entity"
mode: "adr-review"
vault: "/Users/me/vault"
scope: "docs/**, #security"
creation date: 2026-12-01 18:30
modification date: 2026-12-01 18:30:05
---

# Was nutzt der "AuthService" & <UserDB>? Kurz.

Der AuthService nutzt die UserDatabase [Doc: docs/AuthService.md#Abhängigkeiten].

## Quellen

- [Doc: docs/AuthService.md#Abhängigkeiten] (Originalquelle: auth.pdf)
- [Doc: docs/UserDatabase.md] – im Kontext, nicht zitiert

## Wissenslücken

- **AuthService**: no ADR linked or documented
`

func sample() (*model.Answer, Meta) {
	ans := &model.Answer{
		Question: "Was nutzt der \"AuthService\" & <UserDB>?\nKurz.",
		Answer:   "\nDer AuthService nutzt die UserDatabase [Doc: docs/AuthService.md#Abhängigkeiten].\n",
		Intent:   model.IntentEntity,
		Model:    "qwen3:30b",
		Provider: "ollama",
		Locality: "local",
		Plan:     &model.RetrievalPlanInfo{Scope: []model.Scope{{Paths: []string{"docs/**"}, Tags: []string{"security"}}}},
		Sources: []model.SourceCitation{
			{Path: "docs/AuthService.md", Section: "Abhängigkeiten", Status: model.CitationVerified, Source: &entities.DocumentSource{Name: "auth.pdf"}},
			{Path: "docs/UserDatabase.md", Status: model.CitationContext},
		},
		Gaps: []model.KnowledgeGap{{Entity: "AuthService", Reason: "no ADR linked or documented"}},
	}
	return ans, Meta{Date: time.Date(2026, 12, 1, 18, 30, 5, 0, time.FixedZone("CET", 3600)), Vault: "/Users/me/vault", Mode: "adr-review"}
}

func TestMarkdown(t *testing.T) {
	ans, meta := sample()
	got := Markdown(ans, meta)
	if got != want {
		t.Errorf("unexpected export:\n%s\n--- want ---\n%s", got, want)
	}

	// The front matter must be valid YAML with the question as title.
	var fm map[string]interface{}
	end := strings.Index(got[4:], "\n---\n")
	if err := yaml.Unmarshal([]byte(got[4:4+end]), &fm); err != nil {
		t.Fatalf("front matter is not YAML: %v", err)
	}
	if fm["title"] != "Was nutzt der \"AuthService\" & <UserDB>? Kurz." || fm["mode"] != "adr-review" {
		t.Errorf("front matter: %v", fm)
	}
}

func TestMarkdown_Minimal(t *testing.T) {
	got := Markdown(&model.Answer{Question: "q", Answer: "a", Intent: model.IntentSearch, Model: "m"}, Meta{Date: time.Unix(0, 0).UTC()})
	minimal := "---\ntype:\ntitle: \"q\"\n" + noteFields + "model: \"m\"\nintent: \"search\"\n" +
		"creation date: 1970-01-01 00:00\nmodification date: 1970-01-01 00:00:00\n---\n\n# q\n\na\n"
	if got != minimal {
		t.Errorf("got %q", got)
	}
}
