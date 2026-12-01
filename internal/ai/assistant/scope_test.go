// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/provider"
)

// scopeRecorder records the scopes of each retrieval.
type scopeRecorder struct {
	calls [][]model.Scope
}

func (r *scopeRecorder) Retrieve(ctx context.Context, q string, intent model.Intent) (*model.RetrievalResult, error) {
	return r.RetrieveScoped(ctx, q, intent, nil)
}

func (r *scopeRecorder) RetrieveScoped(_ context.Context, q string, intent model.Intent, scopes []model.Scope) (*model.RetrievalResult, error) {
	r.calls = append(r.calls, scopes)
	return &model.RetrievalResult{Query: q, Intent: intent, Plan: &model.RetrievalPlanInfo{Scope: scopes}}, nil
}

// plainRetriever cannot scope.
type plainRetriever struct{}

func (plainRetriever) Retrieve(_ context.Context, q string, intent model.Intent) (*model.RetrievalResult, error) {
	return &model.RetrievalResult{Query: q, Intent: intent}, nil
}

func TestAssistant_Scopes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prompts.yaml")
	os.WriteFile(path, []byte(`prompts:
  - {id: adr, label: "ADR", kind: mode, system_append: "Review.", scope: {paths: ["docs/adr/**"]}}
  - {id: short, label: "Kurz", kind: mode, system_append: "Short."}
`), 0o600)
	rec := &scopeRecorder{}
	asst := NewAssistant(config.DefaultConfig(), classifier.NewRuleClassifier(), rec, contextbuilder.NewContextBuilder(1000), provider.NewMockProvider("Antwort")).WithPrompts(path)
	ctx := context.Background()
	modeScope := model.Scope{Paths: []string{"docs/adr/**"}}
	request := &model.Scope{Tags: []string{"security"}}
	cli := &model.Scope{Paths: []string{"books"}}

	for name, tc := range map[string]struct {
		opts AskOptions
		def  *model.Scope
		want []model.Scope
	}{
		"none":              {AskOptions{ModeID: "short"}, nil, nil},
		"mode":              {AskOptions{ModeID: "adr"}, nil, []model.Scope{modeScope}},
		"request":           {AskOptions{Scope: request}, nil, []model.Scope{*request}},
		"mode and request":  {AskOptions{ModeID: "adr", Scope: request}, nil, []model.Scope{modeScope, *request}},
		"default":           {AskOptions{}, cli, []model.Scope{*cli}},
		"request overrides": {AskOptions{Scope: request}, cli, []model.Scope{*request}},
		"empty request":     {AskOptions{Scope: &model.Scope{}}, nil, nil},
	} {
		asst.WithDefaultScope(tc.def)
		ans, err := asst.AskModelWith(ctx, "Was gilt?", nil, nil, tc.opts, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := rec.calls[len(rec.calls)-1]; !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: scopes %+v, want %+v", name, got, tc.want)
		}
		if !reflect.DeepEqual(ans.Plan.Scope, tc.want) {
			t.Errorf("%s: answer plan scope %+v", name, ans.Plan.Scope)
		}
	}

	asst.WithDefaultScope(cli)
	if _, err := asst.RetrieveOnly(ctx, "Was gilt?"); err != nil || !reflect.DeepEqual(rec.calls[len(rec.calls)-1], []model.Scope{*cli}) {
		t.Errorf("RetrieveOnly must use the default scope: %v %+v", err, rec.calls[len(rec.calls)-1])
	}

	plain := NewAssistant(config.DefaultConfig(), classifier.NewRuleClassifier(), plainRetriever{}, contextbuilder.NewContextBuilder(1000), provider.NewMockProvider("x")).WithPrompts(path)
	if _, err := plain.AskModelWith(ctx, "Was gilt?", nil, nil, AskOptions{ModeID: "adr"}, nil, nil); !errors.Is(err, ErrScopeUnsupported) {
		t.Errorf("expected ErrScopeUnsupported, got %v", err)
	}
	if _, err := plain.AskModelWith(ctx, "Was gilt?", nil, nil, AskOptions{ModeID: "short"}, nil, nil); err != nil {
		t.Errorf("unscoped requests must work without scope support: %v", err)
	}
}
