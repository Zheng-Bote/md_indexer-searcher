// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/provider"
)

func TestAssistant_Modes(t *testing.T) {
	db := setupAssistantTestDB(t)
	path := filepath.Join(t.TempDir(), "prompts.yaml")
	os.WriteFile(path, []byte(`prompts:
  - {id: short, label: "Kurz", kind: mode, system_append: "Answer in one sentence."}
  - {id: tpl, label: "Vorlage", kind: template, template: "Was ist {{x}}?", vars: [x]}
`), 0o600)
	cfg := config.DefaultConfig()
	llm := provider.NewMockProvider("Antwort")
	asst := NewAssistant(cfg, classifier.NewRuleClassifier(), NewRetriever(db, cfg), contextbuilder.NewContextBuilder(1000), llm).WithPrompts(path)
	ctx := context.Background()
	const q = "What ADR was decided for SQLite?"
	lastSystem := func() string { return llm.Calls[len(llm.Calls)-1].System }

	if _, err := asst.Ask(ctx, q, nil); err != nil || strings.Contains(lastSystem(), "Additional instructions") {
		t.Errorf("without mode the prompt must be unchanged: %v", err)
	}
	if _, err := asst.AskModelWith(ctx, q, nil, nil, AskOptions{ModeID: "short"}, nil, nil); err != nil || !strings.HasSuffix(lastSystem(), "Answer in one sentence.") {
		t.Errorf("request mode not applied: %v", err)
	}
	asst.WithDefaultMode("short")
	if _, err := asst.Ask(ctx, q, nil); err != nil || !strings.HasSuffix(lastSystem(), "Answer in one sentence.") {
		t.Errorf("default mode not applied: %v", err)
	}
	for _, id := range []string{"nope", "tpl"} {
		var unknown *ErrUnknownMode
		if _, err := asst.AskModelWith(ctx, q, nil, nil, AskOptions{ModeID: id}, nil, nil); !errors.As(err, &unknown) {
			t.Errorf("mode %q: expected ErrUnknownMode, got %v", id, err)
		}
	}
}
