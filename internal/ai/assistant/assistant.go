// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/md-indexer/internal/ai/citations"
	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/conversation"
	"github.com/md-indexer/internal/ai/gaps"
	"github.com/md-indexer/internal/ai/hybrid"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/prompt"
	"github.com/md-indexer/internal/ai/provider"
	"github.com/md-indexer/internal/ai/reasoning"
	"github.com/md-indexer/internal/ai/retriever"
	"github.com/md-indexer/internal/ai/scope"
	"github.com/md-indexer/internal/docsource"
	"github.com/md-indexer/internal/embedding"
)

// Retriever fetches evidence for a classified question.
type Retriever interface {
	Retrieve(ctx context.Context, query string, intent model.Intent) (*model.RetrievalResult, error)
}

// ScopedRetriever is a Retriever that can restrict retrieval to scopes (the hybrid retriever).
type ScopedRetriever interface {
	RetrieveScoped(ctx context.Context, query string, intent model.Intent, scopes []model.Scope) (*model.RetrievalResult, error)
}

// ErrScopeUnsupported is returned for a scoped request when the configured retriever cannot scope.
var ErrScopeUnsupported = errors.New("retrieval scopes need the hybrid retriever")

// ErrInvalidScope is returned for a request scope with an invalid path pattern.
type ErrInvalidScope struct{ Err error }

func (e *ErrInvalidScope) Error() string {
	return "invalid scope: " + e.Err.Error()
}

func (e *ErrInvalidScope) Unwrap() error { return e.Err }

// ValidateScope checks a request scope; an empty or nil scope is valid (no restriction).
func ValidateScope(s *model.Scope) error {
	if s.Empty() {
		return nil
	}
	if err := scope.Validate(*s); err != nil {
		return &ErrInvalidScope{Err: err}
	}
	return nil
}

// NewRetriever creates the retriever selected by cfg.Retriever on a read-only knowledge.db connection.
func NewRetriever(db *sql.DB, cfg *config.Config) Retriever {
	if cfg.Retriever == config.RetrieverClassic {
		return retriever.NewRetriever(db, cfg.GraphDepth)
	}
	var vectors hybrid.VectorRetriever
	if cfg.EnableVectors {
		embedder := embedding.NewOllamaEmbedder(cfg.OllamaHost, cfg.EmbeddingModel, &http.Client{Timeout: cfg.Timeout()})
		vectors = hybrid.NewSQLiteVectors(db, embedder, cfg.MinVectorScore)
	}
	weights := hybrid.Weights{FTS: cfg.FusionFTSWeight, Vector: cfg.FusionVectorWeight, Graph: cfg.FusionGraphWeight, Entity: cfg.FusionEntityWeight}
	return hybrid.NewSQLiteRetriever(db, cfg.GraphDepth, vectors, weights, cfg.TopKFTS, cfg.TopKVector)
}

// ModelResolver maps a model reference to the provider serving it and the model's locality.
type ModelResolver interface {
	Resolve(ref model.ModelRef) (provider.LLMProvider, string, error)
}

// Assistant orchestrates all AI subcomponents into a coherent Q&A pipeline.
type Assistant struct {
	cfg            *config.Config
	classifier     classifier.Classifier
	retriever      Retriever
	contextBuilder *contextbuilder.ContextBuilder
	provider       provider.LLMProvider
	// models and cloudContext are set by WithModels to answer with per-request models.
	models       ModelResolver
	cloudContext *contextbuilder.ContextBuilder
	defaultRef   *model.ModelRef
	// sources attaches the original source file of cited documents; set by WithSourceLookup.
	sources SourceLookup
	// promptsPath is the prompt collection file; defaultMode is applied when a request names no mode.
	promptsPath string
	defaultMode string
	// defaultScope applies to requests without a scope of their own (md-ai --scope-path/--scope-tag).
	defaultScope *model.Scope
	// reasoningModels remembers "provider/model" keys of models that emitted reasoning although
	// thinking is disabled; their streams are withheld until the reasoning ends.
	reasoningModels sync.Map
}

// SourceLookup returns the raw `source` frontmatter values of the documents at paths, keyed by path.
type SourceLookup interface {
	DocumentSources(ctx context.Context, paths []string) (map[string]string, error)
}

// NewSourceLookup reads `source` frontmatter values from a read-only knowledge.db connection.
func NewSourceLookup(db *sql.DB) SourceLookup {
	return sqlSourceLookup{db: db}
}

type sqlSourceLookup struct {
	db *sql.DB
}

func (l sqlSourceLookup) DocumentSources(ctx context.Context, paths []string) (map[string]string, error) {
	out := make(map[string]string)
	if len(paths) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(paths)+1)
	args = append(args, docsource.Key)
	for _, p := range paths {
		args = append(args, p)
	}
	rows, err := l.db.QueryContext(ctx, `SELECT d.path, m.value FROM documents d
		JOIN metadata m ON m.document_id = d.id AND m.key = ?
		WHERE d.path IN (?`+strings.Repeat(",?", len(paths)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var path, value string
		if err := rows.Scan(&path, &value); err != nil {
			return nil, err
		}
		out[path] = value
	}
	return out, rows.Err()
}

// NewAssistant creates a new Assistant instance.
func NewAssistant(
	cfg *config.Config,
	clf classifier.Classifier,
	ret Retriever,
	cb *contextbuilder.ContextBuilder,
	prov provider.LLMProvider,
) *Assistant {
	return &Assistant{
		cfg:            cfg,
		classifier:     clf,
		retriever:      ret,
		contextBuilder: cb,
		provider:       prov,
	}
}

// WithModels enables per-request model selection; cloudContext budgets the context for cloud models.
func (a *Assistant) WithModels(r ModelResolver, cloudContext *contextbuilder.ContextBuilder) *Assistant {
	a.models = r
	a.cloudContext = cloudContext
	return a
}

// WithSourceLookup attaches the original source file (frontmatter `source`) to cited documents.
func (a *Assistant) WithSourceLookup(l SourceLookup) *Assistant {
	a.sources = l
	return a
}

// attachSources sets the resolved original source on every citation whose document declares one.
// Lookup failures leave the citations unchanged: the source is supplementary display information.
func (a *Assistant) attachSources(ctx context.Context, cites []model.SourceCitation) {
	if a.sources == nil || len(cites) == 0 {
		return
	}
	paths := make([]string, 0, len(cites))
	for _, c := range cites {
		paths = append(paths, c.Path)
	}
	raw, err := a.sources.DocumentSources(ctx, paths)
	if err != nil {
		return
	}
	for i := range cites {
		cites[i].Source = docsource.Resolve(cites[i].Path, raw[cites[i].Path])
	}
}

// WithDefaultModel answers requests without an explicit model with ref (e.g. md-ai --provider claude).
func (a *Assistant) WithDefaultModel(ref model.ModelRef) *Assistant {
	a.defaultRef = &ref
	return a
}

// Ask processes a single question and returns the grounded answer.
func (a *Assistant) Ask(ctx context.Context, question string, session *conversation.Session) (*model.Answer, error) {
	return a.AskStream(ctx, question, session, nil, nil, nil)
}

// AskModel answers with the referenced model; nil uses the configured default model.
func (a *Assistant) AskModel(ctx context.Context, question string, session *conversation.Session, ref *model.ModelRef) (*model.Answer, error) {
	return a.ask(ctx, question, session, ref, AskOptions{}, nil, nil, nil)
}

// AskModelStream answers with the referenced model while streaming generated tokens via onToken.
// onReset (optional) is called when tokens streamed so far turn out to be model reasoning and must be
// discarded by the caller; the following tokens are the answer.
func (a *Assistant) AskModelStream(
	ctx context.Context,
	question string,
	session *conversation.Session,
	ref *model.ModelRef,
	onToken func(token string),
	onReset func(),
) (*model.Answer, error) {
	return a.ask(ctx, question, session, ref, AskOptions{}, nil, onToken, onReset)
}

// AskOptions are per-request settings of AskModelWith.
type AskOptions struct {
	// ContextTokens is the context budget the client chose for a local model (e.g. from host
	// hardware). It is ignored for cloud models and when max_context_tokens is configured explicitly.
	ContextTokens int
	// ModeID selects a mode preset of the prompt collection; empty uses the default mode, if any.
	ModeID string
	// Scope restricts retrieval for this request; with a mode scope, documents must match both.
	// Nil uses the default scope, if any.
	Scope *model.Scope
}

// ErrUnknownMode is returned when a requested mode is not a mode preset of the prompt collection.
type ErrUnknownMode struct{ ID string }

func (e *ErrUnknownMode) Error() string {
	return fmt.Sprintf("unknown prompt mode %q", e.ID)
}

// Presets loads the prompt collection; it is called per request so that edits apply immediately.
func (a *Assistant) Presets() (*prompt.Collection, error) {
	if a.promptsPath == "" {
		return &prompt.Collection{}, nil
	}
	return prompt.LoadPresets(a.promptsPath)
}

// AddTemplate appends a question template to the prompt collection.
func (a *Assistant) AddTemplate(id, label, template string) (prompt.Preset, error) {
	if a.promptsPath == "" {
		return prompt.Preset{}, errors.New("no prompt collection configured")
	}
	return prompt.AddTemplate(a.promptsPath, id, label, template)
}

// WithPrompts reads mode presets from the prompt collection at path (see config.PromptsPath).
func (a *Assistant) WithPrompts(path string) *Assistant {
	a.promptsPath = path
	return a
}

// WithDefaultMode applies the mode preset id to requests without a mode (e.g. md-ai --mode).
func (a *Assistant) WithDefaultMode(id string) *Assistant {
	a.defaultMode = id
	return a
}

// WithDefaultScope restricts retrieval of requests without a scope of their own (e.g. md-ai --scope-path).
func (a *Assistant) WithDefaultScope(s *model.Scope) *Assistant {
	if s.Empty() {
		s = nil
	}
	a.defaultScope = s
	return a
}

// mode returns the system prompt addition and the scope of the requested or default mode.
func (a *Assistant) mode(id string) (string, *model.Scope, error) {
	if id == "" {
		id = a.defaultMode
	}
	if id == "" {
		return "", nil, nil
	}
	presets, err := a.Presets()
	if err != nil {
		return "", nil, err
	}
	mode, ok := presets.Mode(id)
	if !ok {
		return "", nil, &ErrUnknownMode{ID: id}
	}
	return mode.SystemAppend, mode.Scope, nil
}

// scopes combines the scope of the mode with the request scope (or the default scope).
func (a *Assistant) scopes(modeScope, requestScope *model.Scope) []model.Scope {
	if requestScope.Empty() {
		requestScope = a.defaultScope
	}
	var out []model.Scope
	for _, s := range []*model.Scope{modeScope, requestScope} {
		if !s.Empty() {
			out = append(out, *s)
		}
	}
	return out
}

// retrieve runs retrieval, scoped when scopes are given.
func (a *Assistant) retrieve(ctx context.Context, query string, intent model.Intent, scopes []model.Scope) (*model.RetrievalResult, error) {
	if len(scopes) == 0 {
		return a.retriever.Retrieve(ctx, query, intent)
	}
	scoped, ok := a.retriever.(ScopedRetriever)
	if !ok {
		return nil, ErrScopeUnsupported
	}
	return scoped.RetrieveScoped(ctx, query, intent, scopes)
}

// minRequestContextTokens and maxRequestContextTokens bound a client-chosen context budget.
const (
	minRequestContextTokens = 1000
	maxRequestContextTokens = 262144
)

// AskModelWith answers like AskModelStream with per-request options; onToken and onReset may be nil.
func (a *Assistant) AskModelWith(
	ctx context.Context,
	question string,
	session *conversation.Session,
	ref *model.ModelRef,
	opts AskOptions,
	onToken func(token string),
	onReset func(),
) (*model.Answer, error) {
	return a.ask(ctx, question, session, ref, opts, nil, onToken, onReset)
}

// TestModel sends a minimal ping prompt without vault context to the referenced model (or default
// model when ref is nil) to verify connectivity, credentials, and latency.
func (a *Assistant) TestModel(ctx context.Context, ref *model.ModelRef) (*model.ModelTestResult, error) {
	tgt, err := a.resolve(ref)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	resp, err := tgt.provider.Generate(ctx, &model.GenerateRequest{
		Model:       tgt.model,
		Prompt:      "Respond only with OK.",
		Temperature: 0,
		MaxTokens:   16,
	})
	if err != nil {
		return nil, fmt.Errorf("llm test failed: %w", err)
	}
	answeredModel := resp.Model
	if answeredModel == "" {
		answeredModel = tgt.model
	}
	return &model.ModelTestResult{
		Model:      answeredModel,
		Provider:   tgt.provider.Name(),
		Locality:   tgt.locality,
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

// AskStream processes a single question, optionally reporting retrieval plan telemetry via onPlan
// and streaming generated tokens via onToken when the provider supports StreamingLLMProvider.
// onReset (optional) discards tokens that turned out to be model reasoning, see AskModelStream.
func (a *Assistant) AskStream(
	ctx context.Context,
	question string,
	session *conversation.Session,
	onPlan func(plan *model.RetrievalPlanInfo, blocks int),
	onToken func(token string),
	onReset func(),
) (*model.Answer, error) {
	return a.ask(ctx, question, session, nil, AskOptions{}, onPlan, onToken, onReset)
}

// target describes which provider answers and with which budgets.
type target struct {
	provider  provider.LLMProvider
	model     string
	locality  string
	builder   *contextbuilder.ContextBuilder
	maxTokens int
}

// resolve picks the provider for ref. Cloud models get the cloud context and output budgets;
// errors never fall back to another provider.
func (a *Assistant) resolve(ref *model.ModelRef) (target, error) {
	local := target{provider: a.provider, model: a.cfg.Model, locality: model.LocalityLocal, builder: a.contextBuilder, maxTokens: a.cfg.MaxTokens}
	if ref == nil {
		ref = a.defaultRef
	}
	if ref == nil || a.models == nil {
		if ref != nil {
			return target{}, fmt.Errorf("model selection is not configured")
		}
		return local, nil
	}
	p, locality, err := a.models.Resolve(*ref)
	if err != nil {
		return target{}, err
	}
	t := target{provider: p, model: ref.Name, locality: locality, builder: a.contextBuilder, maxTokens: a.cfg.MaxTokens}
	if locality == model.LocalityCloud && a.cloudContext != nil {
		t.builder, t.maxTokens = a.cloudContext, a.cfg.CloudMaxTokens
	}
	return t, nil
}

func (a *Assistant) ask(
	ctx context.Context,
	question string,
	session *conversation.Session,
	ref *model.ModelRef,
	opts AskOptions,
	onPlan func(plan *model.RetrievalPlanInfo, blocks int),
	onToken func(token string),
	onReset func(),
) (*model.Answer, error) {
	tgt, err := a.resolve(ref)
	if err != nil {
		return nil, err
	}
	modeText, modeScope, err := a.mode(opts.ModeID)
	if err != nil {
		return nil, err
	}
	if err := ValidateScope(opts.Scope); err != nil {
		return nil, err
	}
	scopes := a.scopes(modeScope, opts.Scope)
	if opts.ContextTokens > 0 && tgt.locality == model.LocalityLocal && !a.cfg.MaxContextTokensConfigured {
		tgt.builder = contextbuilder.NewContextBuilder(min(max(opts.ContextTokens, minRequestContextTokens), maxRequestContextTokens))
	}

	// 1. Classify intent (for follow-up turns in a session, enrich retrieval query with prior user question)
	retrievalQuery := question
	if session != nil {
		if prev := strings.TrimSpace(session.LastUserQuery()); prev != "" {
			retrievalQuery = prev + " " + question
		}
	}
	intent := a.classifier.Classify(question)
	if intent == model.IntentSearch && retrievalQuery != question {
		intent = a.classifier.Classify(retrievalQuery)
	}

	// 2. Retrieve knowledge
	retrievalRes, err := a.retrieve(ctx, retrievalQuery, intent, scopes)
	if err != nil {
		return nil, fmt.Errorf("retrieval failed: %w", err)
	}

	// 3. Build prioritized context
	blocks, ctxStats := tgt.builder.BuildContextStats(retrievalRes)
	formattedContext := tgt.builder.FormatContext(blocks)
	if onPlan != nil {
		onPlan(retrievalRes.Plan, len(blocks))
	}

	// 4. Inject session history if available
	fullQuestion := question
	if session != nil {
		history := session.FormatHistory()
		if history != "" {
			fullQuestion = fmt.Sprintf("Prior Conversation:\n%s\n\nCurrent Question:\n%s", history, question)
		}
	}

	// 5. Construct prompts
	sysPrompt, userPrompt := prompt.BuildPromptWith(fullQuestion, formattedContext, intent, prompt.Options{
		ModeInstructions: modeText,
		// Detected on the current question only; the session history may be in another language.
		AnswerLanguage: prompt.DetectLanguage(question),
	})

	// 6. Generate answer via LLM Provider
	req := &model.GenerateRequest{
		Model:         tgt.model,
		Prompt:        userPrompt,
		System:        sysPrompt,
		Temperature:   a.cfg.Temperature,
		MaxTokens:     tgt.maxTokens,
		ContextWindow: contextWindow(sysPrompt, userPrompt, tgt.maxTokens),
	}

	var genResp *model.GenerateResponse
	var filter *reasoning.StreamFilter
	reasoningKey := tgt.provider.Name() + "/" + tgt.model
	_, knownReasoning := a.reasoningModels.Load(reasoningKey)
	if onToken != nil {
		filter = reasoning.NewStreamFilter(knownReasoning, onToken, onReset)
		if sp, ok := tgt.provider.(provider.StreamingLLMProvider); ok {
			genResp, err = sp.GenerateStream(ctx, req, filter.Write)
		} else {
			genResp, err = tgt.provider.Generate(ctx, req)
			if err == nil && genResp.Response != "" {
				filter.Write(genResp.Response)
			}
		}
	} else {
		genResp, err = tgt.provider.Generate(ctx, req)
	}
	if err != nil {
		return nil, fmt.Errorf("llm generation failed: %w", err)
	}

	// Models that ignore think=false emit their reasoning as answer text; keep only the answer.
	answerText, hadReasoning := reasoning.Strip(genResp.Response)
	if hadReasoning || (filter != nil && filter.SawReasoning()) {
		a.reasoningModels.Store(reasoningKey, true)
	}
	// A known reasoning model that hit max_tokens before `</think>` returned only (cut-off) reasoning.
	cutOffReasoning := !hadReasoning && knownReasoning && tgt.maxTokens > 0 && genResp.OutputTokens >= tgt.maxTokens
	if (hadReasoning && answerText == "") || cutOffReasoning {
		return nil, fmt.Errorf("llm generation failed: %w", &provider.Error{
			Provider: tgt.provider.Name(),
			Kind:     provider.ErrKindTruncated,
			Detail:   "the model returned only reasoning and no answer (max_tokens reached?)",
		})
	}
	if filter != nil {
		filter.Finish(answerText)
	}

	// 7. Post-process citations and knowledge gaps
	cites, check := collectSources(answerText, blocks, retrievalRes.Snippets)
	a.attachSources(ctx, cites)
	detectedGaps := gaps.MergeGaps(retrievalRes.Gaps, gaps.DetectGaps(answerText))

	answer := &model.Answer{
		Question: question,
		Answer:   answerText,
		Intent:   intent,
		Plan:     retrievalRes.Plan,
		Model:    genResp.Model,
		Provider: tgt.provider.Name(),
		Locality: tgt.locality,
		Sources:  cites,
		Gaps:     detectedGaps,

		CitationCheck: check,
		Usage:         a.usage(tgt, genResp, sysPrompt, userPrompt, ctxStats),
	}

	if session != nil {
		session.AddTurn(question, answerText)
	}

	return answer, nil
}

// RetrieveOnly executes intent classification, query planning, hybrid retrieval, and context budgeting
// without calling the LLM provider. Useful for fast (<50 ms) retrieval inspection and debugging.
func (a *Assistant) RetrieveOnly(ctx context.Context, question string) (*model.Answer, error) {
	return a.RetrieveOnlyWith(ctx, question, AskOptions{})
}

// RetrieveOnlyWith executes intent classification, query planning, hybrid retrieval, and context budgeting
// with per-request scope and mode options without calling the LLM provider.
func (a *Assistant) RetrieveOnlyWith(ctx context.Context, question string, opts AskOptions) (*model.Answer, error) {
	if err := ValidateScope(opts.Scope); err != nil {
		return nil, err
	}
	intent := a.classifier.Classify(question)
	_, modeScope, err := a.mode(opts.ModeID)
	if err != nil {
		return nil, err
	}
	retrievalRes, err := a.retrieve(ctx, question, intent, a.scopes(modeScope, opts.Scope))
	if err != nil {
		return nil, fmt.Errorf("retrieval failed: %w", err)
	}

	blocks := a.contextBuilder.BuildContext(retrievalRes)
	formattedContext := a.contextBuilder.FormatContext(blocks)
	approxTokens := (len(formattedContext) + 2) / 3

	var summary strings.Builder
	if retrievalRes.Plan != nil {
		fmt.Fprintf(&summary, "[Retrieve-Only] Plan: %s (FTS=%v, Vectors=%v, Entities=%v, Graph=%v depth=%d)\n",
			retrievalRes.Plan.QueryType,
			retrievalRes.Plan.UseFTS,
			retrievalRes.Plan.UseVectors,
			retrievalRes.Plan.UseEntities,
			retrievalRes.Plan.UseGraph,
			retrievalRes.Plan.GraphDepth,
		)
	} else {
		fmt.Fprintf(&summary, "[Retrieve-Only] Intent: %s\n", intent)
	}
	fmt.Fprintf(&summary, "Context blocks: %d (~%d tokens) | Entities: %d | Relations: %d | Reasoning chains: %d",
		len(blocks), approxTokens, len(retrievalRes.Entities), len(retrievalRes.Relations), len(retrievalRes.Chains))
	for _, b := range blocks {
		if b.Source == "architecture-model" || (b.Source == "knowledge-graph" && b.Section == "reasoning-chains") {
			summary.WriteString("\n\n" + strings.TrimSpace(b.Content))
		}
	}

	cites, _ := collectSources("", blocks, retrievalRes.Snippets)
	a.attachSources(ctx, cites)
	return &model.Answer{
		Question: question,
		Answer:   summary.String(),
		Intent:   intent,
		Plan:     retrievalRes.Plan,
		Model:    "none (retrieve-only)",
		Sources:  cites,
		Gaps:     retrievalRes.Gaps,
	}, nil
}

// collectSources merges explicit [Doc: ...] citations from the LLM answer with the document
// context blocks that were deterministically provided in the prompt budget, and reports how the
// citations match that context. Citations whose document was not delivered are left out of the
// sources and listed in the check as unverified.
func collectSources(response string, blocks []model.ContextBlock, snippets []model.DocumentSnippet) ([]model.SourceCitation, *model.CitationCheck) {
	delivered := citations.NewContext()
	for _, s := range snippets {
		delivered.Add(s.DocumentPath, s.SectionTitle)
	}
	for _, b := range blocks {
		if isDocumentBlock(b) {
			delivered.Add(b.Source, b.Section)
		}
	}

	check := &model.CitationCheck{}
	var cites []model.SourceCitation
	seen := make(map[string]bool)
	seenUnverified := make(map[string]bool)

	// addCitation fills the snippet of a resolved citation and records it once.
	addCitation := func(c model.SourceCitation) {
		sectionKey := citations.SectionKey(c.Section)
		for _, s := range snippets {
			if s.DocumentPath == c.Path && (sectionKey == "" || citations.SectionKey(s.SectionTitle) == sectionKey) {
				snip := contextbuilder.RedactSecrets(s.Content)
				if len(snip) > 200 {
					snip = snip[:200] + "..."
				}
				c.Snippet = strings.TrimSpace(snip)
				if c.Section == "" {
					c.Section = s.SectionTitle
				}
				break
			}
		}
		key := c.Path + "#" + c.Section
		if !seen[key] {
			seen[key] = true
			seen[c.Path] = true
			cites = append(cites, c)
			if c.Status == model.CitationVerified {
				check.Verified++
			} else {
				check.PathOnly++
			}
		}
	}

	for _, c := range citations.ExtractCitations(response) {
		// Numbered references point to the N-th block as labelled by FormatContext.
		if n, isNumber := citations.BlockNumber(c.Path); isNumber && n <= len(blocks) {
			b := blocks[n-1]
			if !isDocumentBlock(b) {
				continue
			}
			c.Path = b.Source
			if c.Section == "" {
				c.Section = b.Section
			}
		}
		path, section, status, ok := delivered.Resolve(c.Path, c.Section)
		if !ok {
			key := c.Path + "#" + c.Section
			if !seenUnverified[key] {
				seenUnverified[key] = true
				check.Unverified = append(check.Unverified, model.CitationRef{Path: c.Path, Section: c.Section})
			}
			continue
		}
		resolved := []model.SourceCitation{{Path: path, Section: section, Status: status}}
		// "Chapter 1, Chapter 4" lists several sections; a heading that really contains commas has
		// already matched as a whole above.
		if status == model.CitationPathOnly {
			var parts []model.SourceCitation
			for _, part := range citations.SplitSections(c.Section) {
				if _, sec, st, ok := delivered.Resolve(path, part); ok && st == model.CitationVerified {
					parts = append(parts, model.SourceCitation{Path: path, Section: sec, Status: st})
				}
			}
			if len(parts) > 0 {
				resolved = parts
			}
		}
		for _, r := range resolved {
			addCitation(r)
		}
	}

	for _, b := range blocks {
		if !isDocumentBlock(b) {
			continue
		}
		key := b.Source + "#" + b.Section
		if seen[key] || (b.Section == "" && seen[b.Source]) {
			continue
		}
		seen[key] = true
		seen[b.Source] = true
		cites = append(cites, model.SourceCitation{
			Path:    b.Source,
			Section: b.Section,
			Snippet: b.Snippet,
			Status:  model.CitationContext,
		})
		check.Context++
	}
	return cites, check
}

// isDocumentBlock reports whether a context block stems from a vault document (not a synthesized block).
func isDocumentBlock(b model.ContextBlock) bool {
	return b.Source != "" && b.Source != "knowledge-graph" && b.Source != "architecture-model"
}

// usage reports token counts (estimated when the provider reports none), context budget use and,
// for cloud models with a configured price, the estimated cost.
func (a *Assistant) usage(tgt target, resp *model.GenerateResponse, sysPrompt, userPrompt string, stats contextbuilder.Stats) *model.Usage {
	u := &model.Usage{
		PromptTokens:     resp.PromptTokens,
		OutputTokens:     resp.OutputTokens,
		ContextTokens:    stats.Tokens,
		ContextBudget:    stats.Budget,
		ContextTruncated: stats.Dropped > 0,
		DroppedBlocks:    stats.Dropped,
	}
	if u.PromptTokens == 0 && u.OutputTokens == 0 {
		u.PromptTokens = (len(sysPrompt) + len(userPrompt) + 2) / 3
		u.OutputTokens = (len(resp.Response) + 2) / 3
		u.Estimated = true
	}
	if tgt.locality == model.LocalityCloud {
		if price, ok := a.cfg.PriceFor(tgt.model); ok {
			u.EstimatedCost = &model.Cost{
				Amount:   (float64(u.PromptTokens)*price.Input + float64(u.OutputTokens)*price.Output) / 1e6,
				Currency: price.Currency,
			}
		}
	}
	return u
}

// contextWindowStep rounds the window up so that small prompt size changes do not force Ollama to reload the model.
const contextWindowStep = 8192

// contextWindow sizes the model window for the prompt plus the generated answer.
// It assumes ~3 bytes per token, which is conservative for mixed German/English Markdown and code.
func contextWindow(systemPrompt, userPrompt string, maxTokens int) int {
	needed := (len(systemPrompt)+len(userPrompt))/3 + maxTokens
	return (needed/contextWindowStep + 1) * contextWindowStep
}
