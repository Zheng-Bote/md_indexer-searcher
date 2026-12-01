// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"context"
	"testing"

	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/provider"
)

func TestAssistant_CitationCheck(t *testing.T) {
	db := setupAssistantTestDB(t)
	cfg := config.DefaultConfig()
	newAsst := func(answer string) *Assistant {
		return NewAssistant(cfg, classifier.NewRuleClassifier(), NewRetriever(db, cfg),
			contextbuilder.NewContextBuilder(2000), provider.NewMockProvider(answer))
	}
	ctx := context.Background()

	t.Run("verified, tolerant match and unverified", func(t *testing.T) {
		ans, err := newAsst("SQLite [Doc: ./DOCS/adr/001-sqlite.md#decision], invented [Doc: docs/hallucinated.md#Fake] "+
			"and again [Doc: docs/hallucinated.md#Fake].").Ask(ctx, "What ADR was decided for SQLite?", nil)
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		if len(ans.Sources) != 1 {
			t.Fatalf("expected 1 source, got %+v", ans.Sources)
		}
		src := ans.Sources[0]
		if src.Path != "docs/adr/001-sqlite.md" || src.Section != "Decision" || src.Status != model.CitationVerified || src.Snippet == "" {
			t.Errorf("expected canonical verified source with snippet, got %+v", src)
		}
		chk := ans.CitationCheck
		if chk == nil || chk.Verified != 1 || chk.PathOnly != 0 || chk.Context != 0 {
			t.Fatalf("unexpected citation check %+v", chk)
		}
		want := model.CitationRef{Path: "docs/hallucinated.md", Section: "Fake"}
		if len(chk.Unverified) != 1 || chk.Unverified[0] != want {
			t.Errorf("expected one deduplicated unverified citation %v, got %+v", want, chk.Unverified)
		}
	})

	t.Run("context label form path > section", func(t *testing.T) {
		ans, err := newAsst("SQLite [Doc: docs/adr/001-sqlite.md > Decision].").Ask(ctx, "What ADR was decided for SQLite?", nil)
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		if len(ans.Sources) == 0 || ans.Sources[0].Status != model.CitationVerified || ans.Sources[0].Section != "Decision" {
			t.Errorf("expected verified source, got %+v", ans.Sources)
		}
		if chk := ans.CitationCheck; chk == nil || chk.Verified != 1 || len(chk.Unverified) != 0 {
			t.Errorf("unexpected citation check %+v", chk)
		}
	})

	t.Run("numbered references resolve to the context block", func(t *testing.T) {
		for _, answer := range []string{"SQLite [Source: 1].", "SQLite [Doc: 1#Decision]."} {
			ans, err := newAsst(answer).Ask(ctx, "What ADR was decided for SQLite?", nil)
			if err != nil {
				t.Fatalf("Ask: %v", err)
			}
			if len(ans.Sources) == 0 || ans.Sources[0].Path != "docs/adr/001-sqlite.md" || ans.Sources[0].Status != model.CitationVerified {
				t.Errorf("%q: expected verified block source, got %+v", answer, ans.Sources)
			}
			if chk := ans.CitationCheck; chk == nil || chk.Verified != 1 || len(chk.Unverified) != 0 {
				t.Errorf("%q: unexpected citation check %+v", answer, chk)
			}
		}

		ans, err := newAsst("Out of range [Source: 99].").Ask(ctx, "What ADR was decided for SQLite?", nil)
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		if chk := ans.CitationCheck; chk == nil || len(chk.Unverified) != 1 || chk.Unverified[0].Path != "99" {
			t.Errorf("expected out-of-range number as unverified, got %+v", chk)
		}
	})

	t.Run("title citation and section list", func(t *testing.T) {
		for _, answer := range []string{"SQLite [Doc: 001-sqlite#Decision].", "SQLite [Doc: docs/adr/001-sqlite.md#Decision, Consequences]."} {
			ans, err := newAsst(answer).Ask(ctx, "What ADR was decided for SQLite?", nil)
			if err != nil {
				t.Fatalf("Ask: %v", err)
			}
			if len(ans.Sources) == 0 || ans.Sources[0].Path != "docs/adr/001-sqlite.md" || ans.Sources[0].Section != "Decision" || ans.Sources[0].Status != model.CitationVerified {
				t.Errorf("%q: expected verified Decision source, got %+v", answer, ans.Sources)
			}
			if chk := ans.CitationCheck; chk == nil || chk.Verified != 1 || chk.PathOnly != 0 || len(chk.Unverified) != 0 {
				t.Errorf("%q: unexpected citation check %+v", answer, chk)
			}
		}
	})

	t.Run("section not in context", func(t *testing.T) {
		ans, err := newAsst("See [Doc: docs/adr/001-sqlite.md#Consequences].").Ask(ctx, "What ADR was decided for SQLite?", nil)
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		// The delivered but uncited section "Decision" follows as a context source.
		if len(ans.Sources) != 2 || ans.Sources[0].Status != model.CitationPathOnly || ans.Sources[0].Section != "Consequences" ||
			ans.Sources[1].Status != model.CitationContext || ans.Sources[1].Section != "Decision" {
			t.Errorf("expected path_only source followed by context source, got %+v", ans.Sources)
		}
		if ans.CitationCheck == nil || ans.CitationCheck.PathOnly != 1 || ans.CitationCheck.Context != 1 {
			t.Errorf("unexpected citation check %+v", ans.CitationCheck)
		}
	})

	t.Run("uncited context documents", func(t *testing.T) {
		ans, err := newAsst("SQLite is used without CGO.").Ask(ctx, "What ADR was decided for SQLite?", nil)
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		if len(ans.Sources) == 0 || ans.Sources[0].Status != model.CitationContext {
			t.Errorf("expected context source, got %+v", ans.Sources)
		}
		if chk := ans.CitationCheck; chk == nil || chk.Context != len(ans.Sources) || chk.Verified != 0 || len(chk.Unverified) != 0 {
			t.Errorf("unexpected citation check %+v", chk)
		}
	})

	t.Run("retrieve-only has no check", func(t *testing.T) {
		ans, err := newAsst("unused").RetrieveOnly(ctx, "What ADR was decided for SQLite?")
		if err != nil {
			t.Fatalf("RetrieveOnly: %v", err)
		}
		if ans.CitationCheck != nil {
			t.Errorf("expected no citation check, got %+v", ans.CitationCheck)
		}
	})
}
