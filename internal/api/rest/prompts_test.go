// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/assistant"
	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/provider"
	"github.com/md-indexer/internal/ai/retriever"
	"github.com/md-indexer/internal/search"
)

func TestRESTServer_PromptsAndModes(t *testing.T) {
	repo, _ := setupTestServer(t)
	path := filepath.Join(t.TempDir(), "prompts.yaml")
	write := func(content string) {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`prompts:
  - {id: short, label: "Kurz", kind: mode, system_append: "Answer in one sentence."}
  - {id: bad, label: "x", kind: other}
`)
	llm := provider.NewMockProvider("Antwort")
	asst := assistant.NewAssistant(config.DefaultConfig(), classifier.NewRuleClassifier(), retriever.NewRetriever(repo.GetDB(), 3),
		contextbuilder.NewContextBuilder(1000), llm).WithPrompts(path)
	h := NewServer(search.NewSearchEngine(repo)).WithAssistant(asst).Handler()
	do := func(method, url, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, url, strings.NewReader(body)))
		return rec
	}

	rec := do("GET", "/api/ai/prompts", "")
	var res struct {
		Data struct {
			Prompts []struct{ ID, Kind, Source string }
			Errors  []string
		}
	}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("GET /api/ai/prompts: %d %v", rec.Code, err)
	}
	if len(res.Data.Prompts) != 1 || res.Data.Prompts[0].ID != "short" || res.Data.Prompts[0].Source != "global" || len(res.Data.Errors) != 1 {
		t.Errorf("unexpected collection %+v", res.Data)
	}

	if rec := do("POST", "/api/ai/ask", `{"question":"What is PaymentService?","mode_id":"short"}`); rec.Code != http.StatusOK {
		t.Fatalf("ask with mode: %d %s", rec.Code, rec.Body.String())
	}
	if sys := llm.Calls[len(llm.Calls)-1].System; !strings.HasSuffix(sys, "Answer in one sentence.") {
		t.Errorf("mode not applied to the system prompt: %q", sys[max(0, len(sys)-120):])
	}
	for _, url := range []string{"/api/ai/ask", "/api/ai/ask/stream"} {
		if rec := do("POST", url, `{"question":"What is PaymentService?","mode_id":"nope"}`); rec.Code != http.StatusBadRequest {
			t.Errorf("%s with unknown mode: %d, want 400", url, rec.Code)
		}
	}

	// Edits apply without a restart.
	write(`prompts:
  - {id: table, label: "Tabelle", kind: mode, system_append: "Use a table."}
`)
	if rec := do("POST", "/api/ai/ask", `{"question":"What is PaymentService?","mode_id":"table"}`); rec.Code != http.StatusOK {
		t.Errorf("edited collection not picked up: %d %s", rec.Code, rec.Body.String())
	}
}
