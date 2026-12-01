// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"context"
	"fmt"
	"testing"

	"github.com/md-indexer/internal/ai/model"
)

// scopedNotes are pipelineNotes with tags; setupGraphDB stores them as vault/<title>.md.
var scopedNotes = []note{
	{title: "Transformation Engine", content: "Transforms collected records into packages.", tags: []string{"pipeline"}, relations: map[string][]string{"CONTAINS": {"Package"}}},
	{title: "Package", content: "A signed bundle of transformed records, encrypted with Encryption.", tags: []string{"pipeline"}, relations: map[string][]string{"USES": {"Encryption"}}},
	{title: "Encryption", content: "AES-GCM envelope encryption with rotating keys.", tags: []string{"security"}},
	{title: "REST Delivery", content: "Delivers encrypted packages to subscribers over HTTPS.", tags: []string{"delivery"}, relations: map[string][]string{"DEPENDS_ON": {"Encryption"}}},
}

func documentTitles(res *model.RetrievalResult) map[string]bool {
	out := make(map[string]bool)
	for _, s := range res.Snippets {
		out[s.Title] = true
	}
	return out
}

func TestRetrieveScoped_RestrictsAllSources(t *testing.T) {
	r := NewSQLiteRetriever(setupGraphDB(t, scopedNotes), 3, nil, testWeights, 25, 25)
	ctx := context.Background()
	const query = "Welche Komponenten verwenden Encryption?"

	unscoped, err := r.Retrieve(ctx, query, model.IntentImpact)
	if err != nil {
		t.Fatal(err)
	}
	if titles := documentTitles(unscoped); !titles["Package"] || !titles["REST Delivery"] {
		t.Fatalf("test setup: unscoped retrieval should reach the users of Encryption, got %v", titles)
	}
	if unscoped.Plan.Scope != nil || unscoped.Plan.ScopeDocuments != nil {
		t.Errorf("unscoped plan must not report a scope: %+v", unscoped.Plan)
	}

	for name, tc := range map[string]struct {
		scopes []model.Scope
		want   []string
	}{
		"tag":          {[]model.Scope{{Tags: []string{"#Security"}}}, []string{"Encryption"}},
		"path":         {[]model.Scope{{Paths: []string{"vault/REST*.md", "Encryption.md"}}}, []string{"Encryption", "REST Delivery"}},
		"intersection": {[]model.Scope{{Paths: []string{"vault"}}, {Tags: []string{"pipeline"}}}, []string{"Package", "Transformation Engine"}},
	} {
		res, err := r.RetrieveScoped(ctx, query, model.IntentImpact, tc.scopes)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		titles := documentTitles(res)
		allowed := make(map[string]bool)
		for _, w := range tc.want {
			allowed[w] = true
		}
		for title := range titles {
			if !allowed[title] {
				t.Errorf("%s: document %q outside the scope in snippets %v", name, title, titles)
			}
		}
		for _, e := range res.Entities {
			if !allowed[e.Name] {
				t.Errorf("%s: entity %q outside the scope", name, e.Name)
			}
		}
		if len(titles) == 0 {
			t.Errorf("%s: expected in-scope evidence", name)
		}
		if res.Plan.ScopeDocuments == nil || *res.Plan.ScopeDocuments != len(tc.want) || len(res.Plan.Scope) != len(tc.scopes) {
			t.Errorf("%s: plan scope %+v / %v", name, res.Plan.Scope, res.Plan.ScopeDocuments)
		}
	}
}

func TestRetrieveScoped_NoDocumentInScope(t *testing.T) {
	r := NewSQLiteRetriever(setupGraphDB(t, scopedNotes), 3, nil, testWeights, 25, 25)
	res, err := r.RetrieveScoped(context.Background(), "Encryption", model.IntentSearch, []model.Scope{{Tags: []string{"unknown"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Snippets) != 0 || res.Plan.ScopeDocuments == nil || *res.Plan.ScopeDocuments != 0 || len(res.Plan.Scope) != 1 {
		t.Errorf("expected no evidence and the scope in the plan, got %d snippets, plan %+v", len(res.Snippets), res.Plan)
	}
}

func TestRetrieveScoped_EmptyScopeIsUnscoped(t *testing.T) {
	db := setupGraphDB(t, scopedNotes)
	// Without WithScopes: no scope resolver.
	r := NewRetriever(NewPlanner(3), NewSQLiteFTS(db), NewSQLiteEntities(db), NewSQLiteGraph(db), nil, testWeights, 25, 25)
	res, err := r.RetrieveScoped(context.Background(), "Encryption", model.IntentSearch, []model.Scope{{Paths: []string{" "}}})
	if err != nil {
		t.Fatalf("an empty scope needs no resolver: %v", err)
	}
	if res.Plan.Scope != nil {
		t.Errorf("empty scope reported: %+v", res.Plan.Scope)
	}
	if _, err := r.RetrieveScoped(context.Background(), "Encryption", model.IntentSearch, []model.Scope{{Tags: []string{"x"}}}); err == nil {
		t.Error("a retriever without scope resolver must reject scoped requests")
	}
}

// A narrow scope must get its own top hits, not the in-scope remainder of the vault-wide top hits.
func TestSQLiteFTS_SearchInNarrowScope(t *testing.T) {
	var notes []note
	for i := 0; i < 8; i++ {
		notes = append(notes, note{title: fmt.Sprintf("Kafka %d", i), content: "Kafka Kafka Kafka topics and partitions."})
	}
	notes = append(notes, note{title: "Archive", content: "An old note that mentions Kafka once among many other words about storage."})
	db := setupGraphDB(t, notes)
	fts := NewSQLiteFTS(db)
	ctx := context.Background()

	top, err := fts.Search(ctx, []string{"kafka"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range top {
		if c.Title == "Archive" {
			t.Fatalf("test setup: Archive should not be among the vault-wide top hits")
		}
	}
	scoped, err := fts.SearchIn(ctx, []string{"kafka"}, 3, NewScopeFilter(map[string]string{"doc-8": "vault/Archive.md"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(scoped) != 1 || scoped[0].Title != "Archive" {
		t.Errorf("expected the in-scope hit, got %+v", scoped)
	}
}

func TestTopK_Allow(t *testing.T) {
	vecs := []cachedEmbedding{
		{sectionID: "a", vec: unitVector([]float32{1, 0})},
		{sectionID: "b", vec: unitVector([]float32{0.9, 0.1})},
		{sectionID: "c", vec: unitVector([]float32{0, 1})},
	}
	got := topK(vecs, unitVector([]float32{1, 0}), -1, 2, map[string]bool{"b": true, "c": true})
	if len(got) != 2 || got[0].id != "b" || got[1].id != "c" {
		t.Errorf("topK must skip sections outside allow, got %+v", got)
	}
}

func TestScopeFilter_FilterEntities(t *testing.T) {
	f := NewScopeFilter(map[string]string{"d1": "/v/Rust.md"})
	got := f.filterEntities(&EntityResult{
		Candidates: []Candidate{{DocumentID: "d1"}, {DocumentID: "d2"}},
		Entities:   []model.EntityMatch{{Name: "Rust", DocumentURI: "/v/Rust.md"}, {Name: "Rocket", DocumentURI: "/v/Rocket.md"}},
		Relations: []model.EntityRelationMatch{
			{SourceEntity: "Rust", TargetEntity: "Cargo", DocumentURI: "/v/Rust.md"},    // documented in scope
			{SourceEntity: "Rocket", TargetEntity: "Rust", DocumentURI: "/v/Rocket.md"}, // in-scope entity, but documented outside
			{SourceEntity: "Cargo", TargetEntity: "Rust"},                               // no document, kept entity
			{SourceEntity: "Cargo", TargetEntity: "Serde"},                              // no document, no kept entity
		},
		Gaps: []model.KnowledgeGap{{Entity: "Rust"}, {Entity: "Rocket"}},
	})
	if len(got.Candidates) != 1 || len(got.Entities) != 1 || got.Entities[0].Name != "Rust" {
		t.Errorf("candidates/entities: %+v / %+v", got.Candidates, got.Entities)
	}
	if len(got.Relations) != 2 || got.Relations[0].TargetEntity != "Cargo" || got.Relations[1].SourceEntity != "Cargo" {
		t.Errorf("relations: %+v", got.Relations)
	}
	if len(got.Gaps) != 1 || got.Gaps[0].Entity != "Rust" {
		t.Errorf("gaps: %+v", got.Gaps)
	}
}
