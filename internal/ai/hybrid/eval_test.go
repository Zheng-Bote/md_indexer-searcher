// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/entities"
	"github.com/md-indexer/internal/repository"
)

// precisionAtK computes the fraction of top-K results that are relevant.
func precisionAtK(relevant map[string]bool, results []string, k int) float64 {
	if k <= 0 {
		return 0
	}
	if len(results) > k {
		results = results[:k]
	}
	seen := make(map[string]bool)
	hits := 0
	for _, r := range results {
		if !seen[r] && relevant[r] {
			hits++
		}
		seen[r] = true
	}
	return float64(hits) / float64(k)
}

// recallAtK computes the fraction of all relevant items found in the top-K results.
func recallAtK(relevant map[string]bool, results []string, k int) float64 {
	if len(relevant) == 0 {
		return 0
	}
	if len(results) > k {
		results = results[:k]
	}
	seen := make(map[string]bool)
	hits := 0
	for _, r := range results {
		if !seen[r] && relevant[r] {
			hits++
		}
		seen[r] = true
	}
	return float64(hits) / float64(len(relevant))
}

// mrrAtK computes the reciprocal rank (1 / rank) of the first relevant result in the top-K list.
func mrrAtK(relevant map[string]bool, results []string, k int) float64 {
	if len(results) > k {
		results = results[:k]
	}
	for i, r := range results {
		if relevant[r] {
			return 1.0 / float64(i+1)
		}
	}
	return 0
}

// ndcgAtK computes Normalized Discounted Cumulative Gain at K with binary relevance.
func ndcgAtK(relevant map[string]bool, results []string, k int) float64 {
	if len(relevant) == 0 || k <= 0 {
		return 0
	}
	limit := k
	if len(results) < limit {
		limit = len(results)
	}
	seen := make(map[string]bool)
	dcg := 0.0
	for i := 0; i < limit; i++ {
		r := results[i]
		if !seen[r] && relevant[r] {
			dcg += 1.0 / math.Log2(float64(i+2))
		}
		seen[r] = true
	}
	idealHits := len(relevant)
	if idealHits > k {
		idealHits = k
	}
	idcg := 0.0
	for i := 0; i < idealHits; i++ {
		idcg += 1.0 / math.Log2(float64(i+2))
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}

func TestHybridRetriever_QualityMetricsEvaluationSuite(t *testing.T) {
	repo, err := repository.NewSQLiteRepository(filepath.Join(t.TempDir(), "eval.db"))
	if err != nil {
		t.Fatalf("failed to init repository: %v", err)
	}
	t.Cleanup(func() { repo.Close() })

	ctx := context.Background()
	corpus := []*entities.Document{
		{
			ID:    "doc-adr-003",
			Path:  "docs/adr/ADR-003.md",
			Title: "ADR-003 Envelope Encryption",
			Tags:  []string{"security", "adr"},
			Sections: []entities.Section{
				{ID: "adr-003-dec", Heading: "Decision", Level: 2, Content: "All payloads use AES-256-GCM envelope encryption with keys managed by KMS."},
			},
		},
		{
			ID:    "doc-enc",
			Path:  "docs/components/encryption-service.md",
			Title: "Encryption Service",
			Tags:  []string{"security"},
			Sections: []entities.Section{
				{ID: "enc-ov", Heading: "Overview", Level: 2, Content: "Encrypts packages with AES-GCM envelope encryption per [[ADR-003 Envelope Encryption]]."},
				{ID: "enc-api", Heading: "API", Level: 2, Content: "POST /v1/encrypt and key rotation endpoint."},
			},
			Links:            []entities.Link{{SourceDocID: "doc-enc", TargetDocID: "ADR-003 Envelope Encryption"}},
			IsEntity:         true,
			EntityType:       "Service",
			EntityName:       "Encryption Service",
			EntityProperties: map[string]string{"description": "Envelope encryption service"},
			EntityRelations: []entities.EntityRelation{
				{SourceID: "Encryption Service", TargetID: "KMS", Type: "USES"},
				{SourceID: "Encryption Service", TargetID: "ADR-003 Envelope Encryption", Type: "ADR"},
			},
		},
		{
			ID:    "doc-delivery",
			Path:  "docs/components/rest-delivery.md",
			Title: "REST Delivery",
			Tags:  []string{"delivery"},
			Sections: []entities.Section{
				{ID: "del-flow", Heading: "Flow", Level: 2, Content: "Delivers encrypted packages over HTTPS and depends on [[Encryption Service]]."},
			},
			Links:            []entities.Link{{SourceDocID: "doc-delivery", TargetDocID: "Encryption Service"}},
			IsEntity:         true,
			EntityType:       "Component",
			EntityName:       "REST Delivery",
			EntityProperties: map[string]string{"description": "HTTPS package delivery"},
			EntityRelations: []entities.EntityRelation{
				{SourceID: "REST Delivery", TargetID: "Encryption Service", Type: "DEPENDS_ON"},
			},
		},
		{
			ID:    "doc-ingest",
			Path:  "docs/pipelines/ingestion.md",
			Title: "Ingestion Pipeline",
			Tags:  []string{"pipeline"},
			Sections: []entities.Section{
				{ID: "ing-steps", Heading: "Steps", Level: 2, Content: "Collects documents, validates schema, and hands packages to [[REST Delivery]]."},
			},
			Links:            []entities.Link{{SourceDocID: "doc-ingest", TargetDocID: "REST Delivery"}},
			IsEntity:         true,
			EntityType:       "Pipeline",
			EntityName:       "Ingestion Pipeline",
			EntityProperties: map[string]string{"description": "Document ingestion pipeline"},
			EntityRelations: []entities.EntityRelation{
				{SourceID: "Ingestion Pipeline", TargetID: "REST Delivery", Type: "LINKS_TO"},
			},
		},
		{
			ID:    "doc-sensor",
			Path:  "notes/iot/raspberry-sensor.md",
			Title: "Raspberry Pi Sensor Node",
			Tags:  []string{"iot", "mqtt"},
			Sections: []entities.Section{
				{ID: "sens-1", Heading: "Setup", Level: 2, Content: "Reads BME280 temperature and humidity on Raspberry Pi and publishes telemetry."},
			},
		},
	}

	for _, d := range corpus {
		if err := repo.UpsertDocument(ctx, d); err != nil {
			t.Fatalf("failed to upsert %s: %v", d.Path, err)
		}
	}

	r := NewSQLiteRetriever(repo.GetDB(), 3, nil, Weights{FTS: 0.35, Vector: 0.35, Graph: 0.20, Entity: 0.10}, 25, 25)

	testCases := []struct {
		name         string
		query        string
		intent       model.Intent
		relevantDocs map[string]bool
	}{
		{
			name:         "fact_adr_query",
			query:        "What was decided in ADR-003 regarding AES-256-GCM?",
			intent:       model.IntentADR,
			relevantDocs: map[string]bool{"docs/adr/ADR-003.md": true},
		},
		{
			name:         "entity_query",
			query:        "What is the Encryption Service?",
			intent:       model.IntentEntity,
			relevantDocs: map[string]bool{"docs/components/encryption-service.md": true},
		},
		{
			name:   "impact_query",
			query:  "Which components depend on Encryption Service?",
			intent: model.IntentImpact,
			relevantDocs: map[string]bool{
				"docs/components/encryption-service.md": true,
				"docs/components/rest-delivery.md":      true,
			},
		},
		{
			name:   "architecture_query",
			query:  "How does the Ingestion Pipeline architecture work?",
			intent: model.IntentSearch,
			relevantDocs: map[string]bool{
				"docs/pipelines/ingestion.md":           true,
				"docs/components/rest-delivery.md":      true,
				"docs/components/encryption-service.md": true,
			},
		},
		{
			name:         "exploratory_query",
			query:        "Raspberry Pi BME280 humidity telemetry",
			intent:       model.IntentSearch,
			relevantDocs: map[string]bool{"notes/iot/raspberry-sensor.md": true},
		},
	}

	var sumRecall, sumMRR, sumNDCG, sumPrecision float64
	const k = 5

	for _, tc := range testCases {
		res, err := r.Retrieve(ctx, tc.query, tc.intent)
		if err != nil {
			t.Fatalf("%s: Retrieve failed: %v", tc.name, err)
		}
		var docPaths []string
		seen := make(map[string]bool)
		for _, s := range res.Snippets {
			if !seen[s.DocumentPath] {
				seen[s.DocumentPath] = true
				docPaths = append(docPaths, s.DocumentPath)
			}
		}

		rec := recallAtK(tc.relevantDocs, docPaths, k)
		mrr := mrrAtK(tc.relevantDocs, docPaths, k)
		ndcg := ndcgAtK(tc.relevantDocs, docPaths, k)
		prec := precisionAtK(tc.relevantDocs, docPaths, k)

		if rec < 1.0 {
			t.Errorf("%s: expected Recall@%d = 1.0, got %.2f (docs=%v)", tc.name, k, rec, docPaths)
		}
		if mrr < 0.5 {
			t.Errorf("%s: expected MRR@%d >= 0.5, got %.2f (docs=%v)", tc.name, k, mrr, docPaths)
		}

		sumRecall += rec
		sumMRR += mrr
		sumNDCG += ndcg
		sumPrecision += prec
	}

	n := float64(len(testCases))
	meanRecall := sumRecall / n
	meanMRR := sumMRR / n
	meanNDCG := sumNDCG / n

	if meanRecall < 0.85 || meanMRR < 0.80 || meanNDCG < 0.80 {
		t.Errorf("retrieval quality gate failed: MeanRecall@5=%.2f MeanMRR@5=%.2f MeanNDCG@5=%.2f",
			meanRecall, meanMRR, meanNDCG)
	}
}
