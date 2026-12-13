// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/md-indexer/internal/ai/assistant"
	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/provider"
	"github.com/md-indexer/internal/entities"
	"github.com/md-indexer/internal/repository"
	"github.com/md-indexer/internal/search"
)

const testFakeSecret = "sk-ant-api03-1234567890abcdef1234567890abcdef"

func setupTestServer(t *testing.T) *Server {
	t.Helper()
	ctx := context.Background()
	dbFile := filepath.Join(t.TempDir(), "vault.db")

	writer, err := repository.NewSQLiteRepository(dbFile)
	if err != nil {
		t.Fatalf("NewSQLiteRepository: %v", err)
	}

	authMarkdown := strings.Join([]string{
		"# AuthService",
		"",
		"Handles authentication and signs tokens using [[TokenSigner]].",
		"",
		"## Security",
		"Never leak credentials like " + testFakeSecret + " in responses.",
		"",
		"## Deployment",
		"Runs behind loopback API gateway.",
	}, "\n")

	docs := []*entities.Document{
		{
			ID:       "doc-auth",
			Path:     "arch/AuthService.md",
			Title:    "AuthService",
			Content:  authMarkdown,
			Markdown: authMarkdown,
			Tags:     []string{"security", "architecture"},
			Sections: []entities.Section{
				{ID: "doc-auth-sec", Heading: "Security", Level: 2, Content: "Never leak credentials like " + testFakeSecret + " in responses."},
				{ID: "doc-auth-dep", Heading: "Deployment", Level: 2, Content: "Runs behind loopback API gateway."},
			},
			Links:      []entities.Link{{SourceDocID: "doc-auth", TargetDocID: "doc-signer"}},
			IsEntity:   true,
			EntityType: "Service",
			EntityName: "AuthService",
			EntityProperties: map[string]string{
				"owner": "platform",
			},
			EntityRelations: []entities.EntityRelation{
				{SourceID: "AuthService", TargetID: "TokenSigner", Type: "uses"},
			},
		},
		{
			ID:       "doc-signer",
			Path:     "arch/TokenSigner.md",
			Title:    "TokenSigner",
			Content:  "# TokenSigner\n\nSigns Ed25519 access tokens.",
			Markdown: "# TokenSigner\n\nSigns Ed25519 access tokens.\n",
			Tags:     []string{"security"},
			Sections: []entities.Section{
				{ID: "doc-signer-main", Heading: "TokenSigner", Level: 1, Content: "Signs Ed25519 access tokens."},
			},
			IsEntity:   true,
			EntityType: "Component",
			EntityName: "TokenSigner",
		},
		{
			ID:       "doc-ops",
			Path:     "ops/Runbook.md",
			Title:    "Runbook",
			Content:  "# Runbook\n\nOperational notes.",
			Markdown: "# Runbook\n\nOperational notes.\n",
			Tags:     []string{"operations"},
			Sections: []entities.Section{
				{ID: "doc-ops-main", Heading: "Runbook", Level: 1, Content: "Operational notes."},
			},
		},
	}

	for _, doc := range docs {
		if err := writer.UpsertDocument(ctx, doc); err != nil {
			t.Fatalf("UpsertDocument(%s): %v", doc.ID, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close writer: %v", err)
	}

	roRepo, err := repository.NewReadOnlySQLiteRepository(dbFile)
	if err != nil {
		t.Fatalf("NewReadOnlySQLiteRepository: %v", err)
	}
	t.Cleanup(func() { _ = roRepo.Close() })

	cfg := config.DefaultConfig()
	cfg.DBPath = dbFile
	cfg.EnableVectors = false

	se := search.NewSearchEngine(roRepo)
	clf := classifier.NewRuleClassifier()
	ret := assistant.NewRetriever(roRepo.GetDB(), cfg)
	cb := contextbuilder.NewContextBuilder(cfg.MaxContextTokens)
	mockLLM := provider.NewMockProvider("AuthService signs tokens via TokenSigner [Doc: arch/AuthService.md#Security].")
	asst := assistant.NewAssistant(cfg, clf, ret, cb, mockLLM).
		WithSourceLookup(assistant.NewSourceLookup(roRepo.GetDB()))

	return NewServer(se, asst, Config{Version: "test-1.0"})
}

func connectInMemory(t *testing.T, srv *Server) *sdkmcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := sdkmcp.NewInMemoryTransports()

	serverSession, err := srv.MCPServer().Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server Connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "1.0"}, nil)
	clientSession, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client Connect: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	return clientSession
}

func decodeStructured[T any](t *testing.T, res *sdkmcp.CallToolResult) T {
	t.Helper()
	if res.IsError {
		t.Fatalf("expected tool success, got error result: %+v", res.Content)
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal StructuredContent into %T: %v (raw=%s)", out, err, string(raw))
	}
	return out
}

func TestServer_InMemoryTools(t *testing.T) {
	ctx := context.Background()
	srv := setupTestServer(t)
	session := connectInMemory(t, srv)

	t.Run("ListTools", func(t *testing.T) {
		listed, err := session.ListTools(ctx, nil)
		if err != nil {
			t.Fatalf("ListTools: %v", err)
		}
		expected := map[string]bool{
			"vault_stats":    false,
			"vault_search":   false,
			"vault_retrieve": false,
			"vault_document": false,
			"vault_graph":    false,
			"vault_ask":      false,
		}
		for _, tool := range listed.Tools {
			if _, ok := expected[tool.Name]; ok {
				expected[tool.Name] = true
			}
			if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
				t.Errorf("tool %s must declare ReadOnlyHint=true", tool.Name)
			}
		}
		for name, found := range expected {
			if !found {
				t.Errorf("expected tool %s to be registered", name)
			}
		}
	})

	t.Run("vault_stats", func(t *testing.T) {
		res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name: "vault_stats",
			Arguments: map[string]any{
				"include_folders": true,
				"include_tags":    true,
				"min_documents":   1,
			},
		})
		if err != nil {
			t.Fatalf("CallTool vault_stats: %v", err)
		}
		out := decodeStructured[statsOutput](t, res)
		if out.Stats == nil || out.Stats.Documents != 3 {
			t.Fatalf("expected 3 indexed documents, got %+v", out.Stats)
		}
		if len(out.Folders) == 0 {
			t.Errorf("expected folders to be returned")
		}
		if len(out.Tags) == 0 {
			t.Errorf("expected tags to be returned")
		}
	})

	t.Run("vault_search_redacts_secrets_and_validates", func(t *testing.T) {
		res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      "vault_search",
			Arguments: map[string]any{"query": "credentials", "limit": 5},
		})
		if err != nil {
			t.Fatalf("CallTool vault_search: %v", err)
		}
		out := decodeStructured[searchOutput](t, res)
		if out.Total == 0 || len(out.Results) == 0 {
			t.Fatalf("expected search hit for 'credentials'")
		}
		for _, hit := range out.Results {
			if strings.Contains(hit.Snippet, testFakeSecret) {
				t.Fatalf("secret leaked in search snippet: %s", hit.Snippet)
			}
		}

		errRes, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      "vault_search",
			Arguments: map[string]any{"query": "   "},
		})
		if err == nil && !errRes.IsError {
			t.Fatal("expected error for blank query")
		}
	})

	t.Run("vault_document_section_pagination_and_redaction", func(t *testing.T) {
		res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name: "vault_document",
			Arguments: map[string]any{
				"path":    "arch/AuthService.md",
				"section": "Security",
			},
		})
		if err != nil {
			t.Fatalf("CallTool vault_document(section): %v", err)
		}
		out := decodeStructured[documentOutput](t, res)
		if strings.Contains(out.Content, testFakeSecret) {
			t.Fatalf("secret leaked in vault_document output: %s", out.Content)
		}
		if !strings.Contains(out.Content, "[REDACTED]") {
			t.Errorf("expected redacted marker in output, got: %s", out.Content)
		}
		if strings.Contains(out.Content, "## Deployment") {
			t.Errorf("expected only Security section, got: %s", out.Content)
		}

		// Paginate by title lookup.
		page1, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name: "vault_document",
			Arguments: map[string]any{
				"title":     "AuthService",
				"max_chars": 25,
			},
		})
		if err != nil {
			t.Fatalf("CallTool vault_document(page1): %v", err)
		}
		p1 := decodeStructured[documentOutput](t, page1)
		if !p1.Truncated || p1.NextOffset != 25 || p1.ReturnedChars != 25 {
			t.Fatalf("unexpected page1 metadata: %+v", p1)
		}

		missingRes, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      "vault_document",
			Arguments: map[string]any{"path": "missing.md"},
		})
		if err == nil && !missingRes.IsError {
			t.Fatal("expected error for missing document")
		}
	})

	t.Run("vault_graph", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			op   string
		}{
			{"AuthService", "graph"},
			{"TokenSigner", "impact"},
			{"TokenSigner", "backlinks"},
			{"AuthService", "relations"},
			{"AuthService", "entity"},
		} {
			res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
				Name:      "vault_graph",
				Arguments: map[string]any{"name": tc.name, "operation": tc.op},
			})
			if err != nil {
				t.Fatalf("CallTool vault_graph(%s): %v", tc.op, err)
			}
			out := decodeStructured[graphOutput](t, res)
			if out.Operation != tc.op {
				t.Errorf("expected op %s, got %s", tc.op, out.Operation)
			}
			if tc.op == "entity" && (out.Entity == nil || out.Entity.Name != "AuthService") {
				t.Errorf("expected AuthService entity, got %+v", out.Entity)
			}
			if tc.op == "graph" && len(out.Edges) == 0 {
				t.Errorf("expected outgoing edges for AuthService")
			}
			if tc.op == "impact" && len(out.Edges) == 0 {
				t.Errorf("expected incoming impact edges for TokenSigner")
			}
		}

		badOp, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      "vault_graph",
			Arguments: map[string]any{"name": "AuthService", "operation": "delete"},
		})
		if err == nil && !badOp.IsError {
			t.Fatal("expected error for unsupported graph operation")
		}
	})

	t.Run("vault_retrieve_with_scope", func(t *testing.T) {
		res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name: "vault_retrieve",
			Arguments: map[string]any{
				"question":    "How does AuthService sign tokens?",
				"scope_paths": []string{"arch/**"},
				"scope_tags":  []string{"security"},
			},
		})
		if err != nil {
			t.Fatalf("CallTool vault_retrieve: %v", err)
		}
		out := decodeStructured[retrieveOutput](t, res)
		if len(out.Sources) == 0 {
			t.Fatalf("expected at least one retrieved source, got %+v", out)
		}
		for _, src := range out.Sources {
			if strings.Contains(src.Snippet, testFakeSecret) {
				t.Fatalf("secret leaked in vault_retrieve snippet: %s", src.Snippet)
			}
		}
	})

	t.Run("vault_ask", func(t *testing.T) {
		res, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
			Name:      "vault_ask",
			Arguments: map[string]any{"question": "What does AuthService use to sign tokens?"},
		})
		if err != nil {
			t.Fatalf("CallTool vault_ask: %v", err)
		}
		out := decodeStructured[askOutput](t, res)
		if !strings.Contains(out.Answer, "TokenSigner") {
			t.Errorf("expected mock grounded answer mentioning TokenSigner, got: %s", out.Answer)
		}
	})
}

func TestServer_StreamableHTTP(t *testing.T) {
	ctx := context.Background()
	srv := setupTestServer(t)

	ts := httptest.NewServer(srv.HTTPHandler())
	t.Cleanup(ts.Close)

	// Verify /health responds with 200 JSON and emits no wildcard CORS header.
	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /health, got %d", resp.StatusCode)
	}
	if cors := resp.Header.Get("Access-Control-Allow-Origin"); cors != "" {
		t.Fatalf("expected no CORS header, got %q", cors)
	}

	// Verify real JSON-RPC 2.0 Streamable HTTP client roundtrip over /mcp.
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "http-test-client", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, &sdkmcp.StreamableClientTransport{
		Endpoint:             ts.URL + "/mcp",
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("StreamableClientTransport Connect: %v", err)
	}
	defer func() { _ = session.Close() }()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("HTTP ListTools: %v", err)
	}
	if len(tools.Tools) != 6 {
		t.Fatalf("expected 6 tools over Streamable HTTP, got %d", len(tools.Tools))
	}

	callRes, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "vault_stats",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("HTTP CallTool vault_stats: %v", err)
	}
	out := decodeStructured[statsOutput](t, callRes)
	if out.Stats == nil || out.Stats.Documents != 3 {
		t.Fatalf("expected 3 documents over Streamable HTTP, got %+v", out.Stats)
	}
}
