// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"container/heap"
	"context"
	"database/sql"
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/embedding"
)

// VectorRetriever returns sections semantically similar to a query.
type VectorRetriever interface {
	Search(ctx context.Context, query string, limit int) ([]Candidate, error)
}

// TimedVectorRetriever is a VectorRetriever that also reports where a search spent its time.
type TimedVectorRetriever interface {
	SearchTimed(ctx context.Context, query string, limit int) ([]Candidate, *model.VectorTimings, error)
}

// ScopedVectorRetriever is a TimedVectorRetriever that scores only the sections of a scope.
type ScopedVectorRetriever interface {
	SearchTimedIn(ctx context.Context, query string, limit int, scope *ScopeFilter) ([]Candidate, *model.VectorTimings, error)
}

// cachedEmbedding is a stored section embedding scaled to unit length, so that the dot product with a
// unit-length query is the cosine similarity.
type cachedEmbedding struct {
	sectionID string
	vec       []float32
}

// SQLiteVectors ranks the stored section embeddings of one model by cosine similarity (exact search
// over all vectors, parallel across CPU cores) with an in-memory vector cache. The cache is updated
// incrementally while md-indexer adds embeddings and rebuilt only when embeddings were removed.
type SQLiteVectors struct {
	db       *sql.DB
	embedder embedding.Embedder
	minScore float64

	mu         sync.RWMutex
	cacheModel string
	cacheCount int
	cacheStamp string
	cacheVecs  []cachedEmbedding
	// cacheIndex maps section IDs to their position in cacheVecs.
	cacheIndex map[string]int
}

// NewSQLiteVectors creates a vector retriever; candidates below minScore cosine similarity are dropped,
// so unrelated sections do not fill the context when nothing relevant exists.
func NewSQLiteVectors(db *sql.DB, embedder embedding.Embedder, minScore float64) *SQLiteVectors {
	return &SQLiteVectors{db: db, embedder: embedder, minScore: minScore}
}

type scoredSection struct {
	id    string
	score float64
}

// Search embeds the query and returns the top sections. It returns no candidates, without calling the
// embedder, when the database holds no embeddings for the model (e.g. the indexer ran without embeddings).
func (v *SQLiteVectors) Search(ctx context.Context, query string, limit int) ([]Candidate, error) {
	cands, _, err := v.SearchTimed(ctx, query, limit)
	return cands, err
}

// SearchTimed is Search with a breakdown of embedding, loading and scoring time.
func (v *SQLiteVectors) SearchTimed(ctx context.Context, query string, limit int) ([]Candidate, *model.VectorTimings, error) {
	return v.SearchTimedIn(ctx, query, limit, nil)
}

// SearchTimedIn is SearchTimed restricted to the sections of the documents in scope (nil: all).
func (v *SQLiteVectors) SearchTimedIn(ctx context.Context, query string, limit int, scope *ScopeFilter) ([]Candidate, *model.VectorTimings, error) {
	var allow map[string]bool
	if scope != nil {
		var err error
		if allow, err = v.scopeSections(ctx, scope); err != nil {
			return nil, nil, err
		}
		if len(allow) == 0 {
			return nil, &model.VectorTimings{}, nil
		}
	}
	timings := &model.VectorTimings{}
	embModel := v.embedder.Model()
	var count int
	var stamp string
	err := v.db.QueryRowContext(ctx, "SELECT count(*), COALESCE(max(created_at), '') FROM section_embeddings WHERE model = ?", embModel).Scan(&count, &stamp)
	if err != nil && strings.Contains(err.Error(), "no such table") {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("vector lookup: %w", err)
	}
	if count == 0 {
		return nil, nil, nil
	}

	start := time.Now()
	vecs, err := v.embedder.Embed(ctx, []string{embedding.QueryText(embModel, query)})
	if err != nil {
		return nil, nil, fmt.Errorf("embed query: %w", err)
	}
	q := vecs[0]
	timings.EmbedMs = time.Since(start).Milliseconds()

	start = time.Now()
	cached, cacheState, err := v.getEmbeddings(ctx, embModel, count, stamp)
	if err != nil {
		return nil, nil, err
	}
	timings.LoadMs, timings.Cache, timings.Vectors = time.Since(start).Milliseconds(), cacheState, len(cached)

	// The cache also holds embeddings of removed sections; load() drops them, so fetch extra
	// candidates and widen the search until limit live sections are found or none are left.
	unit := unitVector(q)
	var cands []Candidate
	for k := limit + max(limit/2, 5); ; k *= 2 {
		start = time.Now()
		scored := topK(cached, unit, v.minScore, k, allow)
		timings.ScoreMs += time.Since(start).Milliseconds()
		if cands, err = v.load(ctx, scored); err != nil {
			return nil, nil, err
		}
		if len(cands) >= limit || len(scored) < k {
			break
		}
	}
	if len(cands) > limit {
		cands = cands[:limit]
	}
	return cands, timings, nil
}

// getEmbeddings returns the cached unit vectors of embModel. count and stamp (number of embeddings
// and newest created_at) detect changes: new or re-embedded sections are loaded incrementally; if
// embeddings were removed, the cache is rebuilt. The cache state is "cached", "incremental" or "full".
func (v *SQLiteVectors) getEmbeddings(ctx context.Context, embModel string, count int, stamp string) ([]cachedEmbedding, string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.cacheModel == embModel && v.cacheVecs != nil && v.cacheCount == count && v.cacheStamp == stamp {
		return v.cacheVecs, "cached", nil
	}

	// One read transaction gives a consistent snapshot while md-indexer keeps writing, so that the
	// cache size can be compared with the stored count exactly.
	tx, err := v.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, "", fmt.Errorf("vector scan: %w", err)
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "SELECT count(*), COALESCE(max(created_at), '') FROM section_embeddings WHERE model = ?", embModel).Scan(&count, &stamp); err != nil {
		return nil, "", fmt.Errorf("vector lookup: %w", err)
	}

	if v.cacheModel == embModel && v.cacheVecs != nil {
		// created_at is written by md-indexer as UTC text, which sorts chronologically; ">=" also
		// catches rows written in the same instant as the previous newest one.
		if err := v.scan(ctx, tx, embModel, `AND created_at >= ?`, v.cacheStamp); err != nil {
			return nil, "", err
		}
		if len(v.cacheVecs) == count {
			v.cacheCount, v.cacheStamp = count, stamp
			return v.cacheVecs, "incremental", nil
		}
		// More cached than stored: embeddings were removed, rebuild.
	}

	v.cacheModel, v.cacheVecs, v.cacheIndex = embModel, nil, map[string]int{}
	if err := v.scan(ctx, tx, embModel, "", nil); err != nil {
		v.cacheVecs = nil
		return nil, "", err
	}
	v.cacheCount, v.cacheStamp = count, stamp
	return v.cacheVecs, "full", nil
}

// scan reads embeddings of embModel matching the extra condition into the cache, replacing entries
// of sections that are already cached. The caller holds v.mu.
func (v *SQLiteVectors) scan(ctx context.Context, tx *sql.Tx, embModel, cond string, arg any) error {
	query := `SELECT section_id, embedding FROM section_embeddings WHERE model = ? ` + cond
	args := []any{embModel}
	if arg != nil {
		args = append(args, arg)
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("vector scan: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var blob []byte
		if err := rows.Scan(&id, &blob); err != nil {
			return fmt.Errorf("vector scan: %w", err)
		}
		vec, err := embedding.Decode(blob)
		if err != nil {
			return fmt.Errorf("vector decode %s: %w", id, err)
		}
		ce := cachedEmbedding{sectionID: id, vec: unitVector(vec)}
		if i, ok := v.cacheIndex[id]; ok {
			v.cacheVecs[i] = ce
		} else {
			v.cacheIndex[id] = len(v.cacheVecs)
			v.cacheVecs = append(v.cacheVecs, ce)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("vector scan: %w", err)
	}
	return nil
}

// unitVector returns v scaled to length 1 (a zero vector stays zero).
func unitVector(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	out := make([]float32, len(v))
	if sum == 0 {
		return out
	}
	inv := float32(1 / math.Sqrt(sum))
	for i, x := range v {
		out[i] = x * inv
	}
	return out
}

func dot(a, b []float32) float32 {
	var s0, s1, s2, s3 float32
	n := len(a)
	i := 0
	for ; i+4 <= n; i += 4 {
		s0 += a[i] * b[i]
		s1 += a[i+1] * b[i+1]
		s2 += a[i+2] * b[i+2]
		s3 += a[i+3] * b[i+3]
	}
	for ; i < n; i++ {
		s0 += a[i] * b[i]
	}
	return s0 + s1 + s2 + s3
}

// topK scores all vectors against the unit query in parallel and returns the k best at or above
// minScore, best first. Vectors of another dimension are skipped, and so are sections missing from
// allow unless allow is nil.
func topK(vecs []cachedEmbedding, q []float32, minScore float64, k int, allow map[string]bool) []scoredSection {
	workers := min(runtime.GOMAXPROCS(0), max(1, len(vecs)/2048))
	chunk := (len(vecs) + workers - 1) / workers
	results := make([][]scoredSection, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		lo, hi := w*chunk, min((w+1)*chunk, len(vecs))
		if lo >= hi {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			h := &scoreHeap{}
			for _, ce := range vecs[lo:hi] {
				if len(ce.vec) != len(q) || (allow != nil && !allow[ce.sectionID]) {
					continue
				}
				s := float64(dot(q, ce.vec))
				if s < minScore {
					continue
				}
				if h.Len() < k {
					heap.Push(h, scoredSection{id: ce.sectionID, score: s})
				} else if s > (*h)[0].score {
					(*h)[0] = scoredSection{id: ce.sectionID, score: s}
					heap.Fix(h, 0)
				}
			}
			results[w] = *h
		}()
	}
	wg.Wait()

	var all []scoredSection
	for _, r := range results {
		all = append(all, r...)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].score != all[j].score {
			return all[i].score > all[j].score
		}
		return all[i].id < all[j].id
	})
	if len(all) > k {
		all = all[:k]
	}
	return all
}

// scoreHeap is a min-heap of scored sections; its root is the weakest of the current top k.
type scoreHeap []scoredSection

func (h scoreHeap) Len() int           { return len(h) }
func (h scoreHeap) Less(i, j int) bool { return h[i].score < h[j].score }
func (h scoreHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *scoreHeap) Push(x any)        { *h = append(*h, x.(scoredSection)) }
func (h *scoreHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// scopeSections returns the IDs of the sections of the documents in scope.
func (v *SQLiteVectors) scopeSections(ctx context.Context, scope *ScopeFilter) (map[string]bool, error) {
	rows, err := v.db.QueryContext(ctx, `SELECT id FROM sections WHERE document_id IN (SELECT value FROM json_each(?))`, scope.docJSON)
	if err != nil {
		return nil, fmt.Errorf("vector scope: %w", err)
	}
	defer rows.Close()
	allow := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("vector scope scan: %w", err)
		}
		allow[id] = true
	}
	return allow, rows.Err()
}

// load fetches section details for the scored IDs, keeping score order.
func (v *SQLiteVectors) load(ctx context.Context, scored []scoredSection) ([]Candidate, error) {
	if len(scored) == 0 {
		return nil, nil
	}
	args := make([]interface{}, len(scored))
	for i, s := range scored {
		args[i] = s.id
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(scored)), ",")
	rows, err := v.db.QueryContext(ctx, `
		SELECT s.id, s.document_id, d.path, d.title, s.heading, s.content
		FROM sections s
		JOIN documents d ON d.id = s.document_id
		WHERE s.id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("vector load: %w", err)
	}
	defer rows.Close()

	byID := make(map[string]Candidate)
	for rows.Next() {
		c := Candidate{SourceType: SourceVector}
		if err := rows.Scan(&c.SectionID, &c.DocumentID, &c.Path, &c.Title, &c.Heading, &c.Content); err != nil {
			return nil, fmt.Errorf("vector load scan: %w", err)
		}
		byID[c.SectionID] = c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("vector load: %w", err)
	}

	out := make([]Candidate, 0, len(scored))
	for _, s := range scored {
		if c, ok := byID[s.id]; ok {
			c.VectorScore = s.score
			out = append(out, c)
		}
	}
	return out, nil
}
