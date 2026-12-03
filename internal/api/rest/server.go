// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/md-indexer/internal/ai/assistant"
	"github.com/md-indexer/internal/ai/feedback"
	"github.com/md-indexer/internal/ai/gaps"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/prompt"
	"github.com/md-indexer/internal/ai/provider"
	"github.com/md-indexer/internal/entities"
	"github.com/md-indexer/internal/search"
)

type Server struct {
	searchEngine search.SearchEngine
	assistant    *assistant.Assistant
	modelLister  provider.ModelLister
	activeModels ActiveModels
	indexed      bool
	gapReport    GapReporter
	feedback     *feedback.Store
}

// GapReporter builds the knowledge gap report of the vault with at most limit findings per category (0 = all).
type GapReporter func(ctx context.Context, limit int) (*gaps.Report, error)

// ActiveModels names the generation and embedding models the server is configured with.
type ActiveModels struct {
	Model          string `json:"model"`
	EmbeddingModel string `json:"embedding_model"`
	// MaxContextTokens is the local context budget; when MaxContextTokensConfigured is false,
	// clients may send their own budget per question (max_context_tokens).
	MaxContextTokens           int  `json:"max_context_tokens,omitempty"`
	MaxContextTokensConfigured bool `json:"max_context_tokens_configured,omitempty"`
	CloudMaxContextTokens      int  `json:"cloud_max_context_tokens,omitempty"`
	MaxTokens                  int  `json:"max_tokens,omitempty"`
}

func NewServer(se search.SearchEngine) *Server {
	return &Server{searchEngine: se, indexed: true}
}

// WithIndexed records whether the server is backed by an existing vault index database.
func (s *Server) WithIndexed(indexed bool) *Server {
	s.indexed = indexed
	return s
}

// WithAssistant attaches an AI assistant orchestrator to the REST server.
func (s *Server) WithAssistant(a *assistant.Assistant) *Server {
	s.assistant = a
	return s
}

// WithGapReport enables /api/ai/gaps/report.
func (s *Server) WithGapReport(r GapReporter) *Server {
	s.gapReport = r
	return s
}

// WithFeedback enables /api/ai/feedback.
func (s *Server) WithFeedback(store *feedback.Store) *Server {
	s.feedback = store
	return s
}

// WithModelLister enables /api/ai/models using the given backend and reports the active models.
func (s *Server) WithModelLister(l provider.ModelLister, active ActiveModels) *Server {
	s.modelLister = l
	s.activeModels = active
	return s
}

// respondAskError maps unknown models to 400 and classified provider failures to 502 with an error_kind,
// so clients can show a specific message. Other errors stay 500.
func respondAskError(w http.ResponseWriter, err error) {
	var unknown *provider.ErrUnknownModel
	var unknownMode *assistant.ErrUnknownMode
	var invalidScope *assistant.ErrInvalidScope
	var perr *provider.Error
	status, kind := http.StatusInternalServerError, ""
	switch {
	case errors.As(err, &unknown), errors.As(err, &unknownMode), errors.As(err, &invalidScope), errors.Is(err, assistant.ErrScopeUnsupported):
		status = http.StatusBadRequest
	case errors.As(err, &perr):
		status, kind = http.StatusBadGateway, perr.Kind
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body := map[string]interface{}{"success": false, "error": err.Error()}
	if kind != "" {
		body["error_kind"] = kind
	}
	json.NewEncoder(w).Encode(body)
}

func respondJSON(w http.ResponseWriter, data interface{}, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "data": data})
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if s.indexed {
			w.Write([]byte(`{"status":"ok","indexed":true}`))
		} else {
			w.Write([]byte(`{"status":"ok","indexed":false}`))
		}
	})

	r.Get("/api/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		res, err := s.searchEngine.Search(r.Context(), q)
		respondJSON(w, map[string]interface{}{"results": res}, err)
	})

	r.Get("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		res, err := s.searchEngine.Stats(r.Context(), s.activeModels.EmbeddingModel)
		respondJSON(w, res, err)
	})

	// Folders and tags for the retrieval scope filter of the desktop app.
	r.Get("/api/folders", func(w http.ResponseWriter, r *http.Request) {
		res, err := s.searchEngine.Folders(r.Context())
		respondJSON(w, map[string]interface{}{"folders": res}, err)
	})

	r.Get("/api/tags", func(w http.ResponseWriter, r *http.Request) {
		minDocs := 2
		if v := r.URL.Query().Get("min_documents"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				http.Error(w, `{"success":false,"error":"min_documents must be a positive integer"}`, http.StatusBadRequest)
				return
			}
			minDocs = n
		}
		res, err := s.searchEngine.Tags(r.Context(), minDocs)
		respondJSON(w, map[string]interface{}{"tags": res}, err)
	})

	r.Get("/api/documents/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		res, err := s.searchEngine.FindDocument(r.Context(), name)
		respondJSON(w, res, err)
	})

	// Serves raw Markdown from the index only; paths that are not indexed documents yield 404.
	r.Get("/api/document", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var doc *entities.DocumentView
		var err error
		switch {
		case q.Get("path") != "":
			doc, err = s.searchEngine.Document(r.Context(), q.Get("path"))
		case q.Get("title") != "":
			doc, err = s.searchEngine.ResolveDocument(r.Context(), q.Get("title"), q.Get("from"))
		default:
			http.Error(w, `{"success":false,"error":"path or title required"}`, http.StatusBadRequest)
			return
		}
		if err == nil && doc == nil {
			http.Error(w, `{"success":false,"error":"document not found"}`, http.StatusNotFound)
			return
		}
		respondJSON(w, doc, err)
	})

	r.Get("/api/entities/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		res, err := s.searchEngine.FindEntity(r.Context(), name)
		respondJSON(w, res, err)
	})

	r.Get("/api/backlinks/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		res, err := s.searchEngine.Backlinks(r.Context(), name)
		respondJSON(w, res, err)
	})

	r.Get("/api/impact/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		res, err := s.searchEngine.Impact(r.Context(), name)
		respondJSON(w, res, err)
	})

	r.Get("/api/graph/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		res, err := s.searchEngine.Graph(r.Context(), name)
		respondJSON(w, res, err)
	})

	r.Post("/api/ai/ask", func(w http.ResponseWriter, r *http.Request) {
		if s.assistant == nil {
			http.Error(w, `{"success":false,"error":"AI assistant not configured"}`, http.StatusNotImplemented)
			return
		}
		var req struct {
			Question string          `json:"question"`
			Model    *model.ModelRef `json:"model,omitempty"`
			// MaxContextTokens is the client's context budget for local models (see ActiveModels).
			MaxContextTokens int `json:"max_context_tokens,omitempty"`
			// ModeID selects a mode preset of GET /api/ai/prompts.
			ModeID string `json:"mode_id,omitempty"`
			// Scope restricts retrieval (paths/tags); with a mode scope, documents must match both.
			Scope *model.Scope `json:"scope,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Question == "" {
			http.Error(w, `{"success":false,"error":"invalid question payload"}`, http.StatusBadRequest)
			return
		}
		ans, err := s.assistant.AskModelWith(r.Context(), req.Question, nil, req.Model,
			assistant.AskOptions{ContextTokens: req.MaxContextTokens, ModeID: req.ModeID, Scope: req.Scope}, nil, nil)
		if err != nil {
			respondAskError(w, err)
			return
		}
		respondJSON(w, ans, nil)
	})

	r.Post("/api/ai/ask/stream", func(w http.ResponseWriter, r *http.Request) {
		if s.assistant == nil {
			http.Error(w, `{"success":false,"error":"AI assistant not configured"}`, http.StatusNotImplemented)
			return
		}
		var req struct {
			Question string          `json:"question"`
			Model    *model.ModelRef `json:"model,omitempty"`
			// MaxContextTokens is the client's context budget for local models (see ActiveModels).
			MaxContextTokens int `json:"max_context_tokens,omitempty"`
			// ModeID selects a mode preset of GET /api/ai/prompts.
			ModeID string `json:"mode_id,omitempty"`
			// Scope restricts retrieval (paths/tags); with a mode scope, documents must match both.
			Scope *model.Scope `json:"scope,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Question == "" {
			http.Error(w, `{"success":false,"error":"invalid question payload"}`, http.StatusBadRequest)
			return
		}
		// Reject an invalid scope or unknown mode with 400 before the event stream starts.
		if err := assistant.ValidateScope(req.Scope); err != nil {
			respondAskError(w, err)
			return
		}
		if req.ModeID != "" {
			if presets, err := s.assistant.Presets(); err == nil {
				if _, ok := presets.Mode(req.ModeID); !ok {
					respondAskError(w, &assistant.ErrUnknownMode{ID: req.ModeID})
					return
				}
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		flusher, _ := w.(http.Flusher)
		writeEvent := func(payload interface{}) {
			b, err := json.Marshal(payload)
			if err != nil {
				return
			}
			w.Write([]byte("data: "))
			w.Write(b)
			w.Write([]byte("\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}

		ans, err := s.assistant.AskModelWith(r.Context(), req.Question, nil, req.Model,
			assistant.AskOptions{ContextTokens: req.MaxContextTokens, ModeID: req.ModeID, Scope: req.Scope}, func(token string) {
				if token != "" {
					writeEvent(map[string]interface{}{"type": "token", "token": token})
				}
			}, func() {
				// The tokens sent so far were model reasoning; clients discard their preview.
				writeEvent(map[string]interface{}{"type": "reset"})
			})
		if err != nil {
			var perr *provider.Error
			kind := ""
			if errors.As(err, &perr) {
				kind = perr.Kind
			}
			ev := map[string]interface{}{"type": "error", "error": err.Error()}
			if kind != "" {
				ev["error_kind"] = kind
			}
			writeEvent(ev)
			return
		}
		writeEvent(map[string]interface{}{"type": "done", "answer": ans})
	})

	r.Post("/api/ai/models/test", func(w http.ResponseWriter, r *http.Request) {
		if s.assistant == nil {
			http.Error(w, `{"success":false,"error":"AI assistant not configured"}`, http.StatusNotImplemented)
			return
		}
		var req struct {
			Model *model.ModelRef `json:"model,omitempty"`
		}
		if r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, `{"success":false,"error":"invalid model test payload"}`, http.StatusBadRequest)
				return
			}
		}
		res, err := s.assistant.TestModel(r.Context(), req.Model)
		if err != nil {
			respondAskError(w, err)
			return
		}
		respondJSON(w, res, nil)
	})

	// Deterministic checks of the index only; no LLM is called.
	r.Get("/api/ai/gaps/report", func(w http.ResponseWriter, r *http.Request) {
		if s.gapReport == nil {
			http.Error(w, `{"success":false,"error":"AI assistant not configured"}`, http.StatusNotImplemented)
			return
		}
		limit := 50
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				http.Error(w, `{"success":false,"error":"limit must be a non-negative number"}`, http.StatusBadRequest)
				return
			}
			limit = n
		}
		res, err := s.gapReport(r.Context(), limit)
		respondJSON(w, res, err)
	})

	// Ratings stay in a local file; they are never sent to a provider.
	r.Post("/api/ai/feedback", func(w http.ResponseWriter, r *http.Request) {
		if s.feedback == nil {
			http.Error(w, `{"success":false,"error":"feedback is not available"}`, http.StatusNotImplemented)
			return
		}
		// Browsers send other content types cross-site without a CORS preflight.
		if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
			http.Error(w, `{"success":false,"error":"Content-Type must be application/json"}`, http.StatusUnsupportedMediaType)
			return
		}
		var req feedback.Entry
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"success":false,"error":"invalid feedback payload"}`, http.StatusBadRequest)
			return
		}
		saved, err := s.feedback.Save(req)
		if errors.Is(err, feedback.ErrInvalid) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
			return
		}
		respondJSON(w, saved, err)
	})

	// The prompt collection is read on every request, so edits apply without a restart.
	r.Get("/api/ai/prompts", func(w http.ResponseWriter, r *http.Request) {
		if s.assistant == nil {
			http.Error(w, `{"success":false,"error":"AI assistant not configured"}`, http.StatusNotImplemented)
			return
		}
		presets, err := s.assistant.Presets()
		if err == nil && presets.Presets == nil {
			presets.Presets = []prompt.Preset{}
		}
		respondJSON(w, presets, err)
	})

	// Appends question templates only: modes change the system prompt and stay hand-written.
	r.Post("/api/ai/prompts", func(w http.ResponseWriter, r *http.Request) {
		if s.assistant == nil {
			http.Error(w, `{"success":false,"error":"AI assistant not configured"}`, http.StatusNotImplemented)
			return
		}
		// Browsers send other content types cross-site without a CORS preflight.
		if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
			http.Error(w, `{"success":false,"error":"Content-Type must be application/json"}`, http.StatusUnsupportedMediaType)
			return
		}
		var req struct {
			ID       string `json:"id"`
			Label    string `json:"label"`
			Template string `json:"template"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"success":false,"error":"invalid template payload"}`, http.StatusBadRequest)
			return
		}
		preset, err := s.assistant.AddTemplate(req.ID, req.Label, req.Template)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, prompt.ErrDuplicateID) {
				status = http.StatusConflict
			} else if errors.Is(err, prompt.ErrInvalidTemplate) {
				status = http.StatusBadRequest
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
			return
		}
		respondJSON(w, preset, nil)
	})

	r.Get("/api/ai/models", func(w http.ResponseWriter, r *http.Request) {
		if s.modelLister == nil {
			http.Error(w, `{"success":false,"error":"AI assistant not configured"}`, http.StatusNotImplemented)
			return
		}
		models, err := s.modelLister.ListModels(r.Context())
		var localErr *provider.LocalModelsError
		if errors.As(err, &localErr) {
			respondJSON(w, map[string]interface{}{"models": models, "active": s.activeModels, "local_error": localErr.Error()}, nil)
			return
		}
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
			return
		}
		respondJSON(w, map[string]interface{}{"models": models, "active": s.activeModels}, nil)
	})

	return r
}
