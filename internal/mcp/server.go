// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

// Package mcp exposes a read-only Model Context Protocol (JSON-RPC 2.0) server over an indexed
// Markdown vault, supporting both Stdio and Streamable HTTP transports.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/md-indexer/internal/ai/assistant"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/entities"
	"github.com/md-indexer/internal/search"
)

const (
	defaultSearchLimit = 20
	maxSearchLimit     = 100
	defaultMaxDocChars = 24000
	hardMaxDocChars    = 200000
	defaultMinTagDocs  = 2
)

// Config controls server metadata and response limits.
type Config struct {
	Version        string
	EmbeddingModel string
	MaxDocChars    int
}

// Server wraps the official MCP SDK server and binds read-only vault tools.
type Server struct {
	searchEngine search.SearchEngine
	assistant    *assistant.Assistant
	cfg          Config
	mcpServer    *sdkmcp.Server
}

// NewServer creates a read-only MCP server backed by se and optional asst (required for
// vault_retrieve and vault_ask).
func NewServer(se search.SearchEngine, asst *assistant.Assistant, cfg Config) *Server {
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	if cfg.MaxDocChars <= 0 {
		cfg.MaxDocChars = defaultMaxDocChars
	}
	if cfg.MaxDocChars > hardMaxDocChars {
		cfg.MaxDocChars = hardMaxDocChars
	}

	s := &Server{
		searchEngine: se,
		assistant:    asst,
		cfg:          cfg,
		mcpServer: sdkmcp.NewServer(&sdkmcp.Implementation{
			Name:    "md-mcp",
			Version: cfg.Version,
		}, nil),
	}
	s.registerTools()
	return s
}

// MCPServer returns the underlying SDK server (useful for in-memory tests).
func (s *Server) MCPServer() *sdkmcp.Server {
	return s.mcpServer
}

// RunStdio serves MCP JSON-RPC 2.0 over stdin/stdout until ctx is cancelled or EOF.
func (s *Server) RunStdio(ctx context.Context) error {
	return s.mcpServer.Run(ctx, &sdkmcp.StdioTransport{})
}

// HTTPHandler returns an http.Handler serving MCP Streamable HTTP on /mcp and a health probe on /health.
// Localhost DNS rebinding protection is enabled by default in the SDK; CrossOriginProtection rejects
// cross-origin browser requests without sending wildcard CORS headers.
func (s *Server) HTTPHandler() http.Handler {
	streamHandler := sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server {
		return s.mcpServer
	}, &sdkmcp.StreamableHTTPOptions{
		PropagateRequestCancellation: true,
	})

	protected := http.NewCrossOriginProtection().Handler(streamHandler)

	mux := http.NewServeMux()
	mux.Handle("/mcp", protected)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","transport":"streamable-http"}`))
	})
	return mux
}

func boolPtr(v bool) *bool { return &v }

func readOnlyClosedWorld(title string) *sdkmcp.ToolAnnotations {
	return &sdkmcp.ToolAnnotations{
		Title:          title,
		ReadOnlyHint:   true,
		IdempotentHint: true,
		OpenWorldHint:  boolPtr(false),
	}
}

func (s *Server) registerTools() {
	sdkmcp.AddTool(s.mcpServer, &sdkmcp.Tool{
		Name:        "vault_stats",
		Description: "Return indexed vault statistics (documents, sections, entities, links, embeddings) and optionally list vault folders and tags for scope filtering.",
		Annotations: readOnlyClosedWorld("Vault Statistics & Facets"),
	}, s.handleStats)

	sdkmcp.AddTool(s.mcpServer, &sdkmcp.Tool{
		Name:        "vault_search",
		Description: "Fast full-text search (SQLite FTS5 BM25) over indexed vault titles, content, and tags without calling an LLM or Ollama.",
		Annotations: readOnlyClosedWorld("Vault Full-Text Search"),
	}, s.handleSearch)

	sdkmcp.AddTool(s.mcpServer, &sdkmcp.Tool{
		Name:        "vault_retrieve",
		Description: "Hybrid GraphRAG retrieval (FTS5 + local vector embeddings + knowledge graph) returning ranked sources, redacted snippets, and gaps without calling a second LLM. Supports folder glob and tag scope filters.",
		Annotations: readOnlyClosedWorld("Vault Hybrid Retrieval"),
	}, s.handleRetrieve)

	sdkmcp.AddTool(s.mcpServer, &sdkmcp.Tool{
		Name:        "vault_document",
		Description: "Read an indexed Markdown document (or a specific heading section) from the SQLite index by path or wikilink title, with secret redaction and pagination.",
		Annotations: readOnlyClosedWorld("Vault Document Reader"),
	}, s.handleDocument)

	sdkmcp.AddTool(s.mcpServer, &sdkmcp.Tool{
		Name:        "vault_graph",
		Description: "Query the vault knowledge graph for an entity or document: backlinks, impact (incoming dependencies), graph (outgoing dependency tree), relations, or entity details.",
		Annotations: readOnlyClosedWorld("Vault Knowledge Graph"),
	}, s.handleGraph)

	sdkmcp.AddTool(s.mcpServer, &sdkmcp.Tool{
		Name:        "vault_ask",
		Description: "Generate a grounded AI answer from the vault using the configured local Ollama model (or an explicitly selected provider/model). Prefer vault_retrieve + vault_document unless you specifically want a pre-synthesized local answer.",
		Annotations: &sdkmcp.ToolAnnotations{
			Title:          "Vault Grounded AI Answer",
			ReadOnlyHint:   true,
			IdempotentHint: false,
			OpenWorldHint:  boolPtr(true),
		},
	}, s.handleAsk)
}

// --- vault_stats ---

type statsInput struct {
	IncludeFolders bool `json:"include_folders,omitempty" jsonschema:"Include vault folders and their document counts for scope_paths filtering"`
	IncludeTags    bool `json:"include_tags,omitempty" jsonschema:"Include vault tags and their document counts for scope_tags filtering"`
	MinDocuments   int  `json:"min_documents,omitempty" jsonschema:"Minimum document count for tags when include_tags is true (default 2)"`
}

type statsOutput struct {
	Stats   *entities.VaultStats   `json:"stats"`
	Folders []entities.FolderCount `json:"folders,omitempty"`
	Tags    []entities.TagCount    `json:"tags,omitempty"`
}

func (s *Server) handleStats(ctx context.Context, _ *sdkmcp.CallToolRequest, in statsInput) (*sdkmcp.CallToolResult, statsOutput, error) {
	stats, err := s.searchEngine.Stats(ctx, s.cfg.EmbeddingModel)
	if err != nil {
		return nil, statsOutput{}, fmt.Errorf("vault stats: %w", err)
	}
	out := statsOutput{Stats: stats}
	if in.IncludeFolders {
		folders, err := s.searchEngine.Folders(ctx)
		if err != nil {
			return nil, statsOutput{}, fmt.Errorf("vault folders: %w", err)
		}
		out.Folders = folders
	}
	if in.IncludeTags {
		minDocs := in.MinDocuments
		if minDocs < 1 {
			minDocs = defaultMinTagDocs
		}
		tags, err := s.searchEngine.Tags(ctx, minDocs)
		if err != nil {
			return nil, statsOutput{}, fmt.Errorf("vault tags: %w", err)
		}
		out.Tags = tags
	}
	return nil, out, nil
}

// --- vault_search ---

type searchInput struct {
	Query string `json:"query" jsonschema:"Full-text search query"`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum number of results to return (default 20, max 100)"`
}

type searchOutput struct {
	Query   string                  `json:"query"`
	Total   int                     `json:"total"`
	Results []entities.SearchResult `json:"results"`
}

func (s *Server) handleSearch(ctx context.Context, _ *sdkmcp.CallToolRequest, in searchInput) (*sdkmcp.CallToolResult, searchOutput, error) {
	q := strings.TrimSpace(in.Query)
	if q == "" {
		return nil, searchOutput{}, errors.New("query must not be empty")
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	if limit > maxSearchLimit {
		limit = maxSearchLimit
	}
	res, err := s.searchEngine.Search(ctx, q)
	if err != nil {
		return nil, searchOutput{}, fmt.Errorf("search failed: %w", err)
	}
	total := len(res)
	if len(res) > limit {
		res = res[:limit]
	}
	redacted := make([]entities.SearchResult, len(res))
	for i, r := range res {
		r.Snippet = contextbuilder.RedactSecrets(r.Snippet)
		redacted[i] = r
	}
	return nil, searchOutput{
		Query:   q,
		Total:   total,
		Results: redacted,
	}, nil
}

// --- vault_retrieve ---

type retrieveInput struct {
	Question   string   `json:"question" jsonschema:"Natural-language question or topic to retrieve relevant vault sources for"`
	ScopePaths []string `json:"scope_paths,omitempty" jsonschema:"Optional vault-relative folder prefixes or globs (*, ?, **) to restrict retrieval"`
	ScopeTags  []string `json:"scope_tags,omitempty" jsonschema:"Optional document tags to restrict retrieval"`
	Mode       string   `json:"mode,omitempty" jsonschema:"Optional prompt mode preset ID (may contribute an additional scope)"`
}

type retrieveOutput struct {
	Question string                   `json:"question"`
	Summary  string                   `json:"summary"`
	Intent   model.Intent             `json:"intent"`
	Plan     *model.RetrievalPlanInfo `json:"plan,omitempty"`
	Sources  []model.SourceCitation   `json:"sources"`
	Gaps     []model.KnowledgeGap     `json:"gaps,omitempty"`
}

func (s *Server) handleRetrieve(ctx context.Context, _ *sdkmcp.CallToolRequest, in retrieveInput) (*sdkmcp.CallToolResult, retrieveOutput, error) {
	if s.assistant == nil {
		return nil, retrieveOutput{}, errors.New("hybrid retrieval is not configured")
	}
	q := strings.TrimSpace(in.Question)
	if q == "" {
		return nil, retrieveOutput{}, errors.New("question must not be empty")
	}
	var scope *model.Scope
	if len(in.ScopePaths) > 0 || len(in.ScopeTags) > 0 {
		scope = &model.Scope{Paths: in.ScopePaths, Tags: in.ScopeTags}
	}
	ans, err := s.assistant.RetrieveOnlyWith(ctx, q, assistant.AskOptions{
		ModeID: strings.TrimSpace(in.Mode),
		Scope:  scope,
	})
	if err != nil {
		return nil, retrieveOutput{}, fmt.Errorf("retrieval failed: %w", err)
	}
	sources := make([]model.SourceCitation, len(ans.Sources))
	for i, src := range ans.Sources {
		src.Snippet = contextbuilder.RedactSecrets(src.Snippet)
		sources[i] = src
	}
	return nil, retrieveOutput{
		Question: ans.Question,
		Summary:  contextbuilder.RedactSecrets(ans.Answer),
		Intent:   ans.Intent,
		Plan:     ans.Plan,
		Sources:  sources,
		Gaps:     ans.Gaps,
	}, nil
}

// --- vault_document ---

type documentInput struct {
	Path     string `json:"path,omitempty" jsonschema:"Document path as returned by vault_search or vault_retrieve"`
	Title    string `json:"title,omitempty" jsonschema:"Document title or wikilink target (used when path is empty)"`
	From     string `json:"from,omitempty" jsonschema:"Optional source document path for disambiguating relative wikilink titles"`
	Section  string `json:"section,omitempty" jsonschema:"Optional heading name to extract only that Markdown section"`
	Offset   int    `json:"offset,omitempty" jsonschema:"Character (rune) offset for paginating long documents (default 0)"`
	MaxChars int    `json:"max_chars,omitempty" jsonschema:"Maximum characters (runes) to return (default 24000, max 200000)"`
}

type documentOutput struct {
	ID            string                   `json:"id"`
	Path          string                   `json:"path"`
	Title         string                   `json:"title"`
	Section       string                   `json:"section,omitempty"`
	Content       string                   `json:"content"`
	TotalChars    int                      `json:"total_chars"`
	ReturnedChars int                      `json:"returned_chars"`
	Truncated     bool                     `json:"truncated"`
	NextOffset    int                      `json:"next_offset,omitempty"`
	Links         []entities.ResolvedLink  `json:"links,omitempty"`
	Source        *entities.DocumentSource `json:"source,omitempty"`
}

func (s *Server) handleDocument(ctx context.Context, _ *sdkmcp.CallToolRequest, in documentInput) (*sdkmcp.CallToolResult, documentOutput, error) {
	path := strings.TrimSpace(in.Path)
	title := strings.TrimSpace(in.Title)
	var doc *entities.DocumentView
	var err error
	switch {
	case path != "":
		doc, err = s.searchEngine.Document(ctx, path)
	case title != "":
		doc, err = s.searchEngine.ResolveDocument(ctx, title, strings.TrimSpace(in.From))
	default:
		return nil, documentOutput{}, errors.New("either path or title is required")
	}
	if err != nil {
		return nil, documentOutput{}, fmt.Errorf("load document: %w", err)
	}
	if doc == nil {
		return nil, documentOutput{}, errors.New("document not found in index")
	}

	body := doc.Markdown
	sectionName := strings.TrimSpace(in.Section)
	if sectionName != "" {
		extracted, ok := extractMarkdownSection(body, sectionName)
		if !ok {
			return nil, documentOutput{}, fmt.Errorf("section %q not found in %s", sectionName, doc.Path)
		}
		body = extracted
	}

	body = contextbuilder.RedactSecrets(body)

	maxChars := in.MaxChars
	if maxChars <= 0 {
		maxChars = s.cfg.MaxDocChars
	}
	if maxChars > hardMaxDocChars {
		maxChars = hardMaxDocChars
	}
	sliced, total, nextOffset, truncated := sliceRunes(body, in.Offset, maxChars)
	out := documentOutput{
		ID:            doc.ID,
		Path:          doc.Path,
		Title:         doc.Title,
		Section:       sectionName,
		Content:       sliced,
		TotalChars:    total,
		ReturnedChars: len([]rune(sliced)),
		Truncated:     truncated,
		Links:         doc.Links,
		Source:        doc.Source,
	}
	if truncated {
		out.NextOffset = nextOffset
	}
	return nil, out, nil
}

// --- vault_graph ---

type graphInput struct {
	Name      string `json:"name" jsonschema:"Entity or document name to inspect"`
	Operation string `json:"operation,omitempty" jsonschema:"Graph query: graph (default, outgoing dependencies), impact (incoming dependents), backlinks (linking documents), relations (direct entity relations), or entity (entity metadata)"`
}

type graphOutput struct {
	Name      string                    `json:"name"`
	Operation string                    `json:"operation"`
	Edges     []entities.GraphEdge      `json:"edges,omitempty"`
	Backlinks []string                  `json:"backlinks,omitempty"`
	Relations []entities.EntityRelation `json:"relations,omitempty"`
	Entity    *entities.Entity          `json:"entity,omitempty"`
}

func (s *Server) handleGraph(ctx context.Context, _ *sdkmcp.CallToolRequest, in graphInput) (*sdkmcp.CallToolResult, graphOutput, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, graphOutput{}, errors.New("name must not be empty")
	}
	op := strings.ToLower(strings.TrimSpace(in.Operation))
	if op == "" {
		op = "graph"
	}

	out := graphOutput{Name: name, Operation: op}
	switch op {
	case "graph":
		edges, err := s.searchEngine.Graph(ctx, name)
		if err != nil {
			return nil, graphOutput{}, fmt.Errorf("graph lookup: %w", err)
		}
		out.Edges = edges
	case "impact":
		edges, err := s.searchEngine.Impact(ctx, name)
		if err != nil {
			return nil, graphOutput{}, fmt.Errorf("impact lookup: %w", err)
		}
		out.Edges = edges
	case "backlinks":
		links, err := s.searchEngine.Backlinks(ctx, name)
		if err != nil {
			return nil, graphOutput{}, fmt.Errorf("backlinks lookup: %w", err)
		}
		out.Backlinks = links
	case "relations":
		rels, err := s.searchEngine.Relations(ctx, name)
		if err != nil {
			return nil, graphOutput{}, fmt.Errorf("relations lookup: %w", err)
		}
		out.Relations = rels
	case "entity":
		ent, err := s.searchEngine.FindEntity(ctx, name)
		if err != nil {
			return nil, graphOutput{}, fmt.Errorf("entity lookup: %w", err)
		}
		out.Entity = ent
	default:
		return nil, graphOutput{}, fmt.Errorf("unsupported operation %q (use graph, impact, backlinks, relations, or entity)", op)
	}
	return nil, out, nil
}

// --- vault_ask ---

type askInput struct {
	Question   string   `json:"question" jsonschema:"Question to answer using grounded vault context"`
	ScopePaths []string `json:"scope_paths,omitempty" jsonschema:"Optional vault-relative folder prefixes or globs (*, ?, **) to restrict retrieval"`
	ScopeTags  []string `json:"scope_tags,omitempty" jsonschema:"Optional document tags to restrict retrieval"`
	Mode       string   `json:"mode,omitempty" jsonschema:"Optional prompt mode preset ID"`
	Provider   string   `json:"provider,omitempty" jsonschema:"Optional LLM provider (ollama, ollama-cloud, openrouter, nvidia, claude, gemini)"`
	Model      string   `json:"model,omitempty" jsonschema:"Optional LLM model name"`
}

type askOutput struct {
	Question      string                 `json:"question"`
	Answer        string                 `json:"answer"`
	Model         string                 `json:"model"`
	Provider      string                 `json:"provider,omitempty"`
	Sources       []model.SourceCitation `json:"sources"`
	CitationCheck *model.CitationCheck   `json:"citation_check,omitempty"`
	Gaps          []model.KnowledgeGap   `json:"gaps,omitempty"`
	Usage         *model.Usage           `json:"usage,omitempty"`
}

func (s *Server) handleAsk(ctx context.Context, _ *sdkmcp.CallToolRequest, in askInput) (*sdkmcp.CallToolResult, askOutput, error) {
	if s.assistant == nil {
		return nil, askOutput{}, errors.New("AI assistant is not configured")
	}
	q := strings.TrimSpace(in.Question)
	if q == "" {
		return nil, askOutput{}, errors.New("question must not be empty")
	}
	var scope *model.Scope
	if len(in.ScopePaths) > 0 || len(in.ScopeTags) > 0 {
		scope = &model.Scope{Paths: in.ScopePaths, Tags: in.ScopeTags}
	}
	var ref *model.ModelRef
	if strings.TrimSpace(in.Provider) != "" || strings.TrimSpace(in.Model) != "" {
		ref = &model.ModelRef{
			Provider: strings.TrimSpace(in.Provider),
			Name:     strings.TrimSpace(in.Model),
		}
	}
	ans, err := s.assistant.AskModelWith(ctx, q, nil, ref, assistant.AskOptions{
		ModeID: strings.TrimSpace(in.Mode),
		Scope:  scope,
	}, nil, nil)
	if err != nil {
		return nil, askOutput{}, fmt.Errorf("grounded answer failed: %w", err)
	}
	sources := make([]model.SourceCitation, len(ans.Sources))
	for i, src := range ans.Sources {
		src.Snippet = contextbuilder.RedactSecrets(src.Snippet)
		sources[i] = src
	}
	return nil, askOutput{
		Question:      ans.Question,
		Answer:        contextbuilder.RedactSecrets(ans.Answer),
		Model:         ans.Model,
		Provider:      ans.Provider,
		Sources:       sources,
		CitationCheck: ans.CitationCheck,
		Gaps:          ans.Gaps,
		Usage:         ans.Usage,
	}, nil
}
