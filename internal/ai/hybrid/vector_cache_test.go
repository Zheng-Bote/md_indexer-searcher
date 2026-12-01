// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"sort"
	"testing"

	"github.com/md-indexer/internal/embedding"
)

// upsertEmbedding writes an embedding with an explicit created_at like md-indexer does (UTC text).
func upsertEmbedding(t *testing.T, db *sql.DB, sectionID string, vec []float32, createdAt string) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO section_embeddings (section_id, embedding, dimensions, model, content_hash, created_at)
		VALUES (?, ?, ?, 'test-embed', 'h', ?)
		ON CONFLICT(section_id) DO UPDATE SET embedding = excluded.embedding, created_at = excluded.created_at`,
		sectionID, embedding.Encode(vec), len(vec), createdAt)
	if err != nil {
		t.Fatalf("upsert embedding: %v", err)
	}
}

func TestSQLiteVectors_IncrementalCache(t *testing.T) {
	db := setupDB(t)
	upsertEmbedding(t, db, "enc-overview", []float32{1, 0, 0}, "2026-12-01 10:00:00.1 +0000 UTC")
	v := NewSQLiteVectors(db, &keywordEmbedder{query: []float32{1, 0, 0}}, 0.5)
	ctx := context.Background()
	search := func() ([]Candidate, string) {
		t.Helper()
		cands, timings, err := v.SearchTimed(ctx, "Verschlüsselung", 10)
		if err != nil {
			t.Fatal(err)
		}
		return cands, timings.Cache
	}

	if _, state := search(); state != "full" {
		t.Errorf("first search: %s, want full", state)
	}
	if _, state := search(); state != "cached" {
		t.Errorf("unchanged table: %s, want cached", state)
	}

	// md-indexer adds a section: only the new row is loaded.
	upsertEmbedding(t, db, "enc-api", []float32{0.9, 0.1, 0}, "2026-12-01 10:00:05.25 +0000 UTC")
	if cands, state := search(); state != "incremental" || len(cands) != 2 {
		t.Errorf("after insert: %s with %d hits, want incremental with 2", state, len(cands))
	}

	// A section is re-embedded: the cached vector is replaced, not duplicated.
	upsertEmbedding(t, db, "enc-api", []float32{0, 0, 1}, "2026-12-01 10:00:09 +0000 UTC")
	cands, state := search()
	if state != "incremental" || len(cands) != 1 || len(v.cacheVecs) != 2 {
		t.Errorf("after re-embedding: %s with %d hits and %d cached, want incremental, 1, 2", state, len(cands), len(v.cacheVecs))
	}

	// An embedding is removed: the cache is rebuilt.
	if _, err := db.Exec(`DELETE FROM section_embeddings WHERE section_id = 'enc-api'`); err != nil {
		t.Fatal(err)
	}
	if _, state := search(); state != "full" || len(v.cacheVecs) != 1 {
		t.Errorf("after delete: %s with %d cached, want full with 1", state, len(v.cacheVecs))
	}
}

func TestTopK_MatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	const n, dim, k = 20000, 64, 25
	vecs := make([]cachedEmbedding, n)
	for i := range vecs {
		v := make([]float32, dim)
		for j := range v {
			v[j] = rng.Float32()*2 - 1
		}
		vecs[i] = cachedEmbedding{sectionID: fmt.Sprintf("s%05d", i), vec: unitVector(v)}
	}
	q := make([]float32, dim)
	for j := range q {
		q[j] = rng.Float32()*2 - 1
	}
	q = unitVector(q)

	var want []scoredSection
	for _, ce := range vecs {
		if s := embedding.Cosine(q, ce.vec); s >= 0.1 {
			want = append(want, scoredSection{id: ce.sectionID, score: s})
		}
	}
	sort.Slice(want, func(i, j int) bool { return want[i].score > want[j].score })
	want = want[:k]

	got := topK(vecs, q, 0.1, k, nil)
	if len(got) != k {
		t.Fatalf("got %d results, want %d", len(got), k)
	}
	for i := range want {
		if got[i].id != want[i].id {
			t.Fatalf("rank %d: got %s (%.6f), want %s (%.6f)", i, got[i].id, got[i].score, want[i].id, want[i].score)
		}
	}
}

func BenchmarkTopK(b *testing.B) {
	rng := rand.New(rand.NewSource(1))
	const n, dim = 100000, 1024
	vecs := make([]cachedEmbedding, n)
	for i := range vecs {
		v := make([]float32, dim)
		for j := range v {
			v[j] = rng.Float32()*2 - 1
		}
		vecs[i] = cachedEmbedding{sectionID: fmt.Sprint(i), vec: unitVector(v)}
	}
	q := unitVector(vecs[0].vec)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		topK(vecs, q, 0.55, 37, nil)
	}
}
