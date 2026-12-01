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

func TestAssistant_RequestContextBudget(t *testing.T) {
	db := setupAssistantTestDB(t)
	const q = "What ADR was decided for SQLite?"
	build := func(configured bool) *Assistant {
		cfg := config.DefaultConfig()
		cfg.MaxContextTokensConfigured = configured
		local := provider.NewMockProvider("lokal")
		return NewAssistant(cfg, classifier.NewRuleClassifier(), NewRetriever(db, cfg), contextbuilder.NewContextBuilder(cfg.MaxContextTokens), local).
			WithModels(stubResolver{"claude/claude-opus-5-5": {provider.NewMockProvider("cloud"), model.LocalityCloud}},
				contextbuilder.NewContextBuilder(cfg.CloudMaxContextTokens))
	}
	budget := func(a *Assistant, ref *model.ModelRef, tokens int) int {
		ans, err := a.AskModelWith(context.Background(), q, nil, ref, AskOptions{ContextTokens: tokens}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ans.Usage.ContextBudget
	}
	cloud := &model.ModelRef{Provider: "claude", Name: "claude-opus-5-5"}

	tests := []struct {
		name       string
		configured bool
		ref        *model.ModelRef
		tokens     int
		want       int
	}{
		{"local uses the client budget", false, nil, 16000, 16000},
		{"client budget is clamped", false, nil, 10, minRequestContextTokens},
		{"no client budget keeps the default", false, nil, 0, 4000},
		{"explicit config wins", true, nil, 16000, 4000},
		{"cloud keeps its budget", false, cloud, 4000, 16000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := budget(build(tt.configured), tt.ref, tt.tokens); got != tt.want {
				t.Errorf("context budget = %d, want %d", got, tt.want)
			}
		})
	}
}
