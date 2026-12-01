// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package model

import "github.com/md-indexer/internal/entities"

// Intent represents the classified intention of a user query.
type Intent string

const (
	IntentSearch       Intent = "search"
	IntentEntity       Intent = "entity"
	IntentRelationship Intent = "relationship"
	IntentADR          Intent = "adr"
	IntentImpact       Intent = "impact"
	IntentSummary      Intent = "summary"
	IntentCompare      Intent = "compare"
	IntentKnowledgeGap Intent = "knowledge_gap"
)

// DocumentSnippet represents a specific section or content slice of a document.
type DocumentSnippet struct {
	DocumentPath string   `json:"document_path"`
	Title        string   `json:"title"`
	SectionTitle string   `json:"section_title,omitempty"`
	Content      string   `json:"content"`
	Tags         []string `json:"tags,omitempty"`
	Score        float64  `json:"score,omitempty"`
	Strategy     string   `json:"strategy"` // "fts", "entity", "adr", "graph"
}

// EntityMatch represents an entity discovered in the knowledge base.
type EntityMatch struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	DocumentURI string `json:"document_uri"`
	Description string `json:"description,omitempty"`
}

// EntityRelationMatch represents a relationship between two entities.
type EntityRelationMatch struct {
	SourceEntity string `json:"source_entity"`
	RelationType string `json:"relation_type"`
	TargetEntity string `json:"target_entity"`
	DocumentURI  string `json:"document_uri"`
}

// KnowledgeGap represents a missing piece of documentation or architecture knowledge for an entity.
type KnowledgeGap struct {
	Entity string `json:"entity"`
	Reason string `json:"reason"`
}

// RetrievalPlanInfo exposes the executed retrieval plan for debugging and JSON output.
type RetrievalPlanInfo struct {
	QueryType   string `json:"query_type"`
	UseFTS      bool   `json:"use_fts"`
	UseEntities bool   `json:"use_entities"`
	UseGraph    bool   `json:"use_graph"`
	UseVectors  bool   `json:"use_vectors"`
	GraphDepth  int    `json:"graph_depth"`
	MaxResults  int    `json:"max_results"`
	// FocusDocuments are the documents the question is about; their outline and further sections
	// follow the top sections in the context.
	FocusDocuments []string `json:"focus_documents,omitempty"`
	// Filtered counts sections of other documents dropped as too weak (below 30% of the best score).
	Filtered int `json:"filtered,omitempty"`
	// VectorTimings reports where vector retrieval spent its time.
	VectorTimings *VectorTimings `json:"vector_timings,omitempty"`
	// GraphMs is the time the graph expansion took.
	GraphMs int64 `json:"graph_ms,omitempty"`
	// Scope lists the active retrieval scopes (of the mode and of the request); a document must match all.
	Scope []Scope `json:"scope,omitempty"`
	// ScopeDocuments is the number of documents inside the scope (only set when a scope is active).
	ScopeDocuments *int `json:"scope_documents,omitempty"`
}

// Scope restricts retrieval to part of the vault. A document matches when its path matches one of
// Paths (if any) and it carries one of Tags (if any).
type Scope struct {
	// Paths are glob patterns relative to the vault (`*`, `?`, `**`); a pattern without wildcards
	// names a folder or file. They match the end of the document path at a folder boundary.
	Paths []string `json:"paths,omitempty" yaml:"paths"`
	// Tags are tag names without '#', compared case-insensitively.
	Tags []string `json:"tags,omitempty" yaml:"tags"`
}

// Empty reports a scope without any condition.
func (s *Scope) Empty() bool {
	return s == nil || (len(s.Paths) == 0 && len(s.Tags) == 0)
}

// VectorTimings breaks down one vector search.
type VectorTimings struct {
	// EmbedMs is the time to embed the question (Ollama).
	EmbedMs int64 `json:"embed_ms"`
	// LoadMs is the time to bring the stored vectors into memory (0 when cached).
	LoadMs int64 `json:"load_ms"`
	// ScoreMs is the time to score all vectors and pick the top hits.
	ScoreMs int64 `json:"score_ms"`
	// Vectors is the number of scored vectors.
	Vectors int `json:"vectors"`
	// Cache is "cached", "incremental" or "full".
	Cache string `json:"cache"`
}

// ArchitectureContext summarizes architectural building blocks discovered during retrieval.
type ArchitectureContext struct {
	Services     []string              `json:"services,omitempty"`
	Components   []string              `json:"components,omitempty"`
	Pipelines    []string              `json:"pipelines,omitempty"`
	ADRs         []string              `json:"adrs,omitempty"`
	Entities     []string              `json:"entities,omitempty"`
	Dependencies []EntityRelationMatch `json:"dependencies,omitempty"`
}

// RetrievalResult holds all evidence retrieved from the knowledge base.
type RetrievalResult struct {
	Query        string                `json:"query"`
	Intent       Intent                `json:"intent"`
	Plan         *RetrievalPlanInfo    `json:"plan,omitempty"`
	Architecture *ArchitectureContext  `json:"architecture,omitempty"`
	Snippets     []DocumentSnippet     `json:"snippets"`
	Entities     []EntityMatch         `json:"entities"`
	Relations    []EntityRelationMatch `json:"relations"`
	Chains       []ReasoningChain      `json:"chains,omitempty"`
	Gaps         []KnowledgeGap        `json:"gaps,omitempty"`
}

// ReasoningStep is one directed edge of a reasoning chain, e.g. "Transformation Engine" USES "Encryption".
type ReasoningStep struct {
	Source   string `json:"source"`
	Relation string `json:"relation"`
	Target   string `json:"target"`
}

// ReasoningChain is a multi-hop path through the knowledge graph from a retrieved document to a related one.
type ReasoningChain struct {
	Steps []ReasoningStep `json:"steps"`
}

// ContextBlock represents a prioritized and formatted piece of evidence for prompt assembly.
type ContextBlock struct {
	Priority int     `json:"priority"` // 1 (Highest) to 6 (Lowest)
	Score    float64 `json:"score,omitempty"`
	Source   string  `json:"source"`
	Section  string  `json:"section,omitempty"`
	Snippet  string  `json:"snippet,omitempty"`
	Content  string  `json:"content"`
	Tokens   int     `json:"tokens"`
}

// GenerateRequest represents the request passed to an LLM provider.
type GenerateRequest struct {
	Model       string  `json:"model"`
	Prompt      string  `json:"prompt"`
	System      string  `json:"system,omitempty"`
	Temperature float64 `json:"temperature"`
	MaxTokens   int     `json:"max_tokens"`
	// ContextWindow is the total token window (prompt + output) the model must allocate; 0 keeps the provider default.
	ContextWindow int `json:"context_window,omitempty"`
}

// GenerateResponse represents the response received from an LLM provider.
type GenerateResponse struct {
	Response     string `json:"response"`
	Model        string `json:"model"`
	PromptTokens int    `json:"prompt_tokens,omitempty"`
	OutputTokens int    `json:"output_tokens,omitempty"`
}

// Model localities: local models run on this machine, cloud models send the prompt to a provider.
const (
	LocalityLocal = "local"
	LocalityCloud = "cloud"
)

// Model kinds: generation models answer questions, embedding models vectorise sections.
const (
	KindGeneration = "generation"
	KindEmbedding  = "embedding"
	// KindBoth marks models that can generate and embed; they are offered for both purposes.
	KindBoth = "both"
)

// ModelInfo describes a model offered by an LLM backend.
type ModelInfo struct {
	Name          string `json:"name"`
	Size          int64  `json:"size"`
	Family        string `json:"family,omitempty"`
	Provider      string `json:"provider,omitempty"`
	ProviderName  string `json:"provider_name,omitempty"`
	Locality      string `json:"locality,omitempty"`
	Kind          string `json:"kind,omitempty"`
	ParameterSize string `json:"parameter_size,omitempty"`
	// Loaded reports that a local model is currently held in memory by the daemon.
	Loaded bool `json:"loaded,omitempty"`
	// ContextLength is the model's maximum context window in tokens, if the provider reports it.
	ContextLength int `json:"context_length,omitempty"`
	// ExpertCount and ExpertUsedCount describe mixture-of-experts models (experts per layer and
	// experts active per token); both are 0 for dense models.
	ExpertCount     int `json:"expert_count,omitempty"`
	ExpertUsedCount int `json:"expert_used_count,omitempty"`
}

// ModelRef selects a model of a provider for one request.
type ModelRef struct {
	Provider string `json:"provider"`
	Name     string `json:"name"`
}

// ModelTestResult reports reachability and latency of a tested generation model.
type ModelTestResult struct {
	Model      string `json:"model"`
	Provider   string `json:"provider"`
	Locality   string `json:"locality"`
	DurationMs int64  `json:"duration_ms"`
}

// CitationStatus says how a source is grounded in the context delivered to the model.
type CitationStatus string

const (
	// CitationVerified: cited by the model; path (and section, if given) were in the context.
	CitationVerified CitationStatus = "verified"
	// CitationPathOnly: cited by the model; the document was in the context, the cited section was not.
	CitationPathOnly CitationStatus = "path_only"
	// CitationContext: not cited by the model, but delivered in the context.
	CitationContext CitationStatus = "context"
)

// CitationRef is a citation as written by the model.
type CitationRef struct {
	Path    string `json:"path"`
	Section string `json:"section,omitempty"`
}

// CitationCheck summarizes how the model's citations match the delivered context.
type CitationCheck struct {
	Verified int `json:"verified"`
	PathOnly int `json:"path_only"`
	Context  int `json:"context"`
	// Unverified lists citations whose document was not in the context; they are not part of Sources.
	Unverified []CitationRef `json:"unverified,omitempty"`
}

// SourceCitation represents a cited document or section in the answer.
type SourceCitation struct {
	Path    string         `json:"path"`
	Section string         `json:"section,omitempty"`
	Snippet string         `json:"snippet,omitempty"`
	Status  CitationStatus `json:"status,omitempty"`
	// Source is the original file or URL the cited document was converted from (frontmatter `source`).
	Source *entities.DocumentSource `json:"source,omitempty"`
}

// Answer represents the final grounded answer returned to the user or caller.
type Answer struct {
	Question string             `json:"question"`
	Answer   string             `json:"answer"`
	Intent   Intent             `json:"intent"`
	Plan     *RetrievalPlanInfo `json:"plan,omitempty"`
	Model    string             `json:"model"`
	Provider string             `json:"provider,omitempty"`
	Locality string             `json:"locality,omitempty"`
	Sources  []SourceCitation   `json:"sources"`
	Gaps     []KnowledgeGap     `json:"gaps,omitempty"`
	// CitationCheck is set for generated answers (not for retrieve-only results).
	CitationCheck *CitationCheck `json:"citation_check,omitempty"`
	// Usage reports token counts and context budget use; set for generated answers.
	Usage *Usage `json:"usage,omitempty"`
}

// Usage reports the token counts of a generated answer and how full the context budget was.
type Usage struct {
	PromptTokens int `json:"prompt_tokens"`
	OutputTokens int `json:"output_tokens"`
	// Estimated is true when the provider reported no counts and they were estimated (~3 bytes/token).
	Estimated bool `json:"estimated,omitempty"`
	// ContextTokens is the estimated size of the vault context sent to the model.
	ContextTokens int `json:"context_tokens"`
	// ContextBudget is the context token budget of the answering model's locality.
	ContextBudget int `json:"context_budget"`
	// ContextTruncated is true when retrieved blocks were left out because the budget was exhausted.
	ContextTruncated bool `json:"context_truncated"`
	// DroppedBlocks counts the context blocks left out by the budget.
	DroppedBlocks int `json:"dropped_blocks,omitempty"`
	// EstimatedCost is set for cloud models with a configured price.
	EstimatedCost *Cost `json:"estimated_cost,omitempty"`
}

// Cost is an amount of money in an ISO 4217 currency.
type Cost struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}
