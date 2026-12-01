// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/scope"
)

// ScopeFilter is the set of documents a retrieval may use. A nil filter allows every document.
type ScopeFilter struct {
	docs  map[string]bool
	paths map[string]bool
	// docJSON is the allowed document IDs as a JSON array, for `IN (SELECT value FROM json_each(?))`.
	docJSON string
}

// NewScopeFilter allows exactly the given documents (document ID -> path).
func NewScopeFilter(docs map[string]string) *ScopeFilter {
	f := &ScopeFilter{docs: make(map[string]bool, len(docs)), paths: make(map[string]bool, len(docs))}
	ids := make([]string, 0, len(docs))
	for id, path := range docs {
		f.docs[id] = true
		f.paths[path] = true
		ids = append(ids, id)
	}
	sort.Strings(ids)
	data, _ := json.Marshal(ids)
	f.docJSON = string(data)
	return f
}

// Allows reports whether the document lies inside the scope.
func (f *ScopeFilter) Allows(docID string) bool {
	return f == nil || f.docs[docID]
}

// AllowsPath reports whether the document at path lies inside the scope.
func (f *ScopeFilter) AllowsPath(path string) bool {
	return f == nil || f.paths[path]
}

// Len is the number of documents inside the scope.
func (f *ScopeFilter) Len() int {
	return len(f.docs)
}

// filterCandidates keeps the candidates of documents inside the scope.
func (f *ScopeFilter) filterCandidates(cands []Candidate) []Candidate {
	if f == nil {
		return cands
	}
	out := cands[:0:0]
	for _, c := range cands {
		if f.Allows(c.DocumentID) {
			out = append(out, c)
		}
	}
	return out
}

// ScopeResolver turns retrieval scopes into the set of documents inside all of them.
type ScopeResolver interface {
	Resolve(ctx context.Context, scopes []model.Scope) (*ScopeFilter, error)
}

// SQLiteScopes resolves scopes against document paths and tags in knowledge.db.
type SQLiteScopes struct {
	db *sql.DB
}

// NewSQLiteScopes creates a scope resolver.
func NewSQLiteScopes(db *sql.DB) *SQLiteScopes {
	return &SQLiteScopes{db: db}
}

// Resolve reads path and tags of every document (never the Markdown) and keeps those inside all scopes.
func (s *SQLiteScopes) Resolve(ctx context.Context, scopes []model.Scope) (*ScopeFilter, error) {
	m, err := scope.Compile(scopes)
	if err != nil {
		return nil, err
	}
	if !m.Active() {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, COALESCE(d.path, ''), COALESCE(t.tag_id, '')
		FROM documents d
		LEFT JOIN document_tags t ON t.document_id = d.id
		ORDER BY d.id`)
	if err != nil {
		return nil, fmt.Errorf("scope documents: %w", err)
	}
	defer rows.Close()

	allowed := make(map[string]string)
	var curID, curPath string
	var curTags []string
	flush := func() {
		if curID != "" && m.Match(curPath, curTags) {
			allowed[curID] = curPath
		}
	}
	for rows.Next() {
		var id, path, tag string
		if err := rows.Scan(&id, &path, &tag); err != nil {
			return nil, fmt.Errorf("scope documents scan: %w", err)
		}
		if id != curID {
			flush()
			curID, curPath, curTags = id, path, nil
		}
		if tag != "" {
			curTags = append(curTags, tag)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("scope documents: %w", err)
	}
	flush()
	return NewScopeFilter(allowed), nil
}

// filterEntities keeps entities defined inside the scope, relations documented inside the scope (or
// without a document, between kept entities), the gaps of kept entities, and in-scope candidates.
func (f *ScopeFilter) filterEntities(er *EntityResult) *EntityResult {
	out := &EntityResult{Candidates: f.filterCandidates(er.Candidates)}
	kept := make(map[string]bool)
	for _, e := range er.Entities {
		if f.AllowsPath(e.DocumentURI) {
			out.Entities = append(out.Entities, e)
			kept[e.Name] = true
		}
	}
	for _, r := range er.Relations {
		// A relation with a document becomes a source of the answer, so that document must be in scope.
		if f.AllowsPath(r.DocumentURI) || (r.DocumentURI == "" && (kept[r.SourceEntity] || kept[r.TargetEntity])) {
			out.Relations = append(out.Relations, r)
		}
	}
	for _, g := range er.Gaps {
		if kept[g.Entity] {
			out.Gaps = append(out.Gaps, g)
		}
	}
	return out
}
