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

func TestRESTServer_AddTemplate(t *testing.T) {
	repo, _ := setupTestServer(t)
	path := filepath.Join(t.TempDir(), "prompts.yaml")
	asst := assistant.NewAssistant(config.DefaultConfig(), classifier.NewRuleClassifier(), retriever.NewRetriever(repo.GetDB(), 3),
		contextbuilder.NewContextBuilder(1000), provider.NewMockProvider("")).WithPrompts(path)
	h := NewServer(search.NewSearchEngine(repo)).WithAssistant(asst).Handler()
	do := func(method, contentType, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/ai/prompts", strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	const body = `{"id":"dep","label":"Abhängig","template":"Was nutzt {{topic}}?"}`
	for _, c := range []struct {
		contentType, body string
		want              int
	}{
		{"text/plain", body, http.StatusUnsupportedMediaType},
		{"application/json", `{"id":"Bad Id","label":"x","template":"x"}`, http.StatusBadRequest},
		{"application/json", body, http.StatusOK},
		{"application/json", body, http.StatusConflict},
	} {
		if rec := do("POST", c.contentType, c.body); rec.Code != c.want {
			t.Errorf("POST %s %s: %d %s, want %d", c.contentType, c.body, rec.Code, rec.Body.String(), c.want)
		}
	}
	if rec := do("GET", "", ""); !strings.Contains(rec.Body.String(), `"vars":["topic"]`) {
		t.Errorf("saved template is not listed: %s", rec.Body.String())
	}
}

func TestRESTServer_AskScope(t *testing.T) {
	repo, _ := setupTestServer(t)
	cfg := config.DefaultConfig()
	cfg.EnableVectors = false
	asst := assistant.NewAssistant(cfg, classifier.NewRuleClassifier(), assistant.NewRetriever(repo.GetDB(), cfg),
		contextbuilder.NewContextBuilder(1000), provider.NewMockProvider("Antwort"))
	h := NewServer(search.NewSearchEngine(repo)).WithAssistant(asst).Handler()
	do := func(h http.Handler, url, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", url, strings.NewReader(body)))
		return rec
	}

	rec := do(h, "/api/ai/ask", `{"question":"What is PaymentService?","scope":{"tags":["#nothing-has-this"]}}`)
	var res struct {
		Data struct {
			Plan struct {
				Scope          []struct{ Tags []string }
				ScopeDocuments *int `json:"scope_documents"`
			}
		}
	}
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("ask with scope: %d %v", rec.Code, err)
	}
	if p := res.Data.Plan; len(p.Scope) != 1 || p.Scope[0].Tags[0] != "nothing-has-this" || p.ScopeDocuments == nil || *p.ScopeDocuments != 0 {
		t.Errorf("plan must report the active scope and its document count: %+v", p)
	}

	for _, url := range []string{"/api/ai/ask", "/api/ai/ask/stream"} {
		if rec := do(h, url, `{"question":"q","scope":{"paths":["docs/[ab]"]}}`); rec.Code != http.StatusBadRequest {
			t.Errorf("%s with invalid scope: %d, want 400", url, rec.Code)
		}
	}

	classic := assistant.NewAssistant(cfg, classifier.NewRuleClassifier(), retriever.NewRetriever(repo.GetDB(), 3),
		contextbuilder.NewContextBuilder(1000), provider.NewMockProvider("Antwort"))
	hc := NewServer(search.NewSearchEngine(repo)).WithAssistant(classic).Handler()
	if rec := do(hc, "/api/ai/ask", `{"question":"q","scope":{"tags":["x"]}}`); rec.Code != http.StatusBadRequest {
		t.Errorf("scope with the classic retriever: %d, want 400", rec.Code)
	}
}
