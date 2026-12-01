// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/provider"
)

// tokenProvider streams a fixed answer in the given tokens, like a model that ignores think=false.
type tokenProvider struct {
	tokens []string
}

func (p *tokenProvider) Name() string { return "tokens" }

func (p *tokenProvider) Generate(ctx context.Context, req *model.GenerateRequest) (*model.GenerateResponse, error) {
	return &model.GenerateResponse{Response: strings.Join(p.tokens, ""), Model: req.Model}, nil
}

func (p *tokenProvider) GenerateStream(ctx context.Context, req *model.GenerateRequest, onToken func(string)) (*model.GenerateResponse, error) {
	for _, tok := range p.tokens {
		onToken(tok)
	}
	return p.Generate(ctx, req)
}

func (p *tokenProvider) ListModels(ctx context.Context) ([]model.ModelInfo, error) { return nil, nil }

func TestAssistant_StripsReasoning(t *testing.T) {
	db := setupAssistantTestDB(t)
	cfg := config.DefaultConfig()
	newAsst := func(p provider.LLMProvider) *Assistant {
		return NewAssistant(cfg, classifier.NewRuleClassifier(), NewRetriever(db, cfg), contextbuilder.NewContextBuilder(2000), p)
	}
	ctx := context.Background()
	const q = "What ADR was decided for SQLite?"
	reasoningTokens := []string{"Let me analyze ", "the question.\n</thi", "nk>\n\nSQLite ohne CGO ", "[Doc: docs/adr/001-sqlite.md#Decision]."}

	t.Run("non-streaming answer without reasoning and with verified citation", func(t *testing.T) {
		ans, err := newAsst(&tokenProvider{tokens: reasoningTokens}).Ask(ctx, q, nil)
		if err != nil {
			t.Fatal(err)
		}
		if ans.Answer != "SQLite ohne CGO [Doc: docs/adr/001-sqlite.md#Decision]." {
			t.Errorf("unexpected answer %q", ans.Answer)
		}
		if ans.CitationCheck == nil || ans.CitationCheck.Verified != 1 {
			t.Errorf("expected verified citation, got %+v", ans.CitationCheck)
		}
	})

	t.Run("stream resets once, then hides reasoning of the known model", func(t *testing.T) {
		asst := newAsst(&tokenProvider{tokens: reasoningTokens})
		for i, wantResets := range []int{1, 0} {
			var shown strings.Builder
			resets := 0
			ans, err := asst.AskStream(ctx, q, nil, nil,
				func(tok string) { shown.WriteString(tok) },
				func() { resets++; shown.Reset() })
			if err != nil {
				t.Fatal(err)
			}
			if resets != wantResets || shown.String() != ans.Answer || strings.Contains(shown.String(), "analyze") {
				t.Errorf("run %d: resets %d (want %d), shown %q, answer %q", i+1, resets, wantResets, shown.String(), ans.Answer)
			}
		}
	})

	t.Run("plain models keep streaming without resets", func(t *testing.T) {
		var shown strings.Builder
		resets := 0
		ans, err := newAsst(&tokenProvider{tokens: []string{"SQLite ", "ohne CGO."}}).AskStream(ctx, q, nil, nil,
			func(tok string) { shown.WriteString(tok) }, func() { resets++ })
		if err != nil || resets != 0 || shown.String() != "SQLite ohne CGO." || ans.Answer != "SQLite ohne CGO." {
			t.Errorf("unexpected stream: err %v, resets %d, shown %q, answer %q", err, resets, shown.String(), ans.Answer)
		}
	})

	t.Run("known reasoning model cut off at max_tokens is reported as truncated", func(t *testing.T) {
		p := &countingProvider{tokenProvider: tokenProvider{tokens: reasoningTokens}}
		asst := newAsst(p)
		if _, err := asst.Ask(ctx, q, nil); err != nil { // learns that the model emits reasoning
			t.Fatal(err)
		}
		p.tokens, p.outputTokens = []string{"Let me analyze the question. So the answer is"}, cfg.MaxTokens
		_, err := asst.Ask(ctx, q, nil)
		var perr *provider.Error
		if !errors.As(err, &perr) || perr.Kind != provider.ErrKindTruncated {
			t.Errorf("expected truncated error, got %v", err)
		}

		// An unknown model with a long answer is not affected.
		ans, err := newAsst(p).Ask(ctx, q, nil)
		if err != nil || ans.Answer == "" {
			t.Errorf("expected the long answer of an unknown model, got %v", err)
		}
	})

	t.Run("reasoning only is reported as truncated", func(t *testing.T) {
		_, err := newAsst(&tokenProvider{tokens: []string{"<think>still thinking"}}).Ask(ctx, q, nil)
		var perr *provider.Error
		if !errors.As(err, &perr) || perr.Kind != provider.ErrKindTruncated {
			t.Errorf("expected truncated error, got %v", err)
		}
	})
}

// countingProvider reports outputTokens like a provider that counts generated tokens.
type countingProvider struct {
	tokenProvider
	outputTokens int
}

func (p *countingProvider) Generate(ctx context.Context, req *model.GenerateRequest) (*model.GenerateResponse, error) {
	resp, err := p.tokenProvider.Generate(ctx, req)
	if resp != nil {
		resp.OutputTokens = p.outputTokens
	}
	return resp, err
}

func (p *countingProvider) GenerateStream(ctx context.Context, req *model.GenerateRequest, onToken func(string)) (*model.GenerateResponse, error) {
	for _, tok := range p.tokens {
		onToken(tok)
	}
	return p.Generate(ctx, req)
}
