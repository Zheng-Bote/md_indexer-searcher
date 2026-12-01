// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"context"
	"math"
	"testing"

	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/provider"
)

func TestAssistant_Usage(t *testing.T) {
	db := setupAssistantTestDB(t)
	cfg := config.DefaultConfig()
	cfg.Pricing = map[string]config.ModelPrice{"claude-opus-5-5": {Input: 5, Output: 25}, "qwen3:14b": {Input: 1, Output: 1}}

	local := provider.NewMockProvider("lokal")
	cloud := provider.NewMockProvider("cloud")
	noUsage := &provider.MockProvider{ResponseFunc: func(ctx context.Context, req *model.GenerateRequest) (*model.GenerateResponse, error) {
		return &model.GenerateResponse{Response: "123456789", Model: req.Model}, nil
	}}
	asst := NewAssistant(cfg, classifier.NewRuleClassifier(), NewRetriever(db, cfg), contextbuilder.NewContextBuilder(cfg.MaxContextTokens), local).
		WithModels(stubResolver{
			"claude/claude-opus-5-5": {cloud, model.LocalityCloud},
			"openrouter/unpriced":    {cloud, model.LocalityCloud},
			"openrouter/no-usage":    {noUsage, model.LocalityCloud},
		}, contextbuilder.NewContextBuilder(cfg.CloudMaxContextTokens))
	ctx := context.Background()
	const q = "What ADR was decided for SQLite?"

	t.Run("local: tokens and context, no cost", func(t *testing.T) {
		ans, err := asst.AskModel(ctx, q, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		u := ans.Usage
		if u == nil || u.PromptTokens != 10 || u.OutputTokens != 20 || u.Estimated || u.ContextBudget != 4000 ||
			u.ContextTokens <= 0 || u.ContextTruncated || u.EstimatedCost != nil {
			t.Errorf("unexpected usage %+v", u)
		}
	})

	t.Run("cloud with price", func(t *testing.T) {
		ans, err := asst.AskModel(ctx, q, nil, &model.ModelRef{Provider: "claude", Name: "claude-opus-5-5"})
		if err != nil {
			t.Fatal(err)
		}
		u := ans.Usage
		want := (10*5.0 + 20*25.0) / 1e6
		if u == nil || u.ContextBudget != 16000 || u.EstimatedCost == nil || u.EstimatedCost.Currency != "USD" ||
			math.Abs(u.EstimatedCost.Amount-want) > 1e-12 {
			t.Errorf("unexpected usage %+v (cost %+v), want amount %g", u, u.EstimatedCost, want)
		}
	})

	t.Run("cloud without price", func(t *testing.T) {
		ans, err := asst.AskModel(ctx, q, nil, &model.ModelRef{Provider: "openrouter", Name: "unpriced"})
		if err != nil || ans.Usage == nil || ans.Usage.EstimatedCost != nil {
			t.Errorf("expected no cost, got %+v %v", ans.Usage, err)
		}
	})

	t.Run("provider without counts is estimated", func(t *testing.T) {
		ans, err := asst.AskModel(ctx, q, nil, &model.ModelRef{Provider: "openrouter", Name: "no-usage"})
		if err != nil {
			t.Fatal(err)
		}
		if u := ans.Usage; u == nil || !u.Estimated || u.OutputTokens != 3 || u.PromptTokens <= 0 {
			t.Errorf("expected estimated usage, got %+v", u)
		}
	})

	t.Run("tiny budget reports truncation", func(t *testing.T) {
		small := NewAssistant(cfg, classifier.NewRuleClassifier(), NewRetriever(db, cfg), contextbuilder.NewContextBuilder(1), local)
		ans, err := small.Ask(ctx, q, nil)
		if err != nil {
			t.Fatal(err)
		}
		if u := ans.Usage; u == nil || !u.ContextTruncated || u.DroppedBlocks == 0 || u.ContextBudget != 1 {
			t.Errorf("expected truncated context, got %+v", u)
		}
	})
}
