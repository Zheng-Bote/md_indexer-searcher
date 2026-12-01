// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/provider"
	"github.com/md-indexer/internal/ai/retriever"
	"github.com/md-indexer/internal/entities"
	"github.com/md-indexer/internal/repository"
)

func TestAssistant_AttachesOriginalSource(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "All_about_Microservices.pdf"), []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo, err := repository.NewSQLiteRepository(filepath.Join(t.TempDir(), "knowledge.db"))
	if err != nil {
		t.Fatalf("failed to init repository: %v", err)
	}
	t.Cleanup(func() { repo.Close() })
	docPath := filepath.Join(root, "vault", "adr", "001-sqlite.md")
	err = repo.UpsertDocument(context.Background(), &entities.Document{
		ID:       "doc-adr",
		Path:     docPath,
		Title:    "ADR 001: SQLite Choice",
		Content:  "Decision\nModernc sqlite avoids CGO.",
		Sections: []entities.Section{{ID: "doc-adr-decision", Heading: "Decision", Level: 2, Content: "Modernc sqlite avoids CGO."}},
		Metadata: map[string]interface{}{"source": "../../All_about_Microservices.pdf"},
	})
	if err != nil {
		t.Fatalf("failed to insert data: %v", err)
	}
	db := repo.GetDB()

	llm := provider.NewMockProvider("SQLite without CGO [Doc: " + docPath + "#Decision].")
	asst := NewAssistant(config.DefaultConfig(), classifier.NewRuleClassifier(), retriever.NewRetriever(db, 3),
		contextbuilder.NewContextBuilder(1000), llm)

	ans, err := asst.Ask(context.Background(), "What ADR was decided for SQLite?", nil)
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if len(ans.Sources) == 0 || ans.Sources[0].Source != nil {
		t.Fatalf("expected sources without original source when no lookup is set, got %+v", ans.Sources)
	}

	asst.WithSourceLookup(NewSourceLookup(db))
	for name, ask := range map[string]func() ([]entities.DocumentSource, error){
		"ask": func() ([]entities.DocumentSource, error) {
			a, err := asst.Ask(context.Background(), "What ADR was decided for SQLite?", nil)
			return sourcesOf(a.Sources), err
		},
		"retrieve-only": func() ([]entities.DocumentSource, error) {
			a, err := asst.RetrieveOnly(context.Background(), "What ADR was decided for SQLite?")
			return sourcesOf(a.Sources), err
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ask()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) == 0 || got[0].Name != "All_about_Microservices.pdf" ||
				got[0].Path != filepath.Join(root, "All_about_Microservices.pdf") || !got[0].Openable {
				t.Errorf("unexpected original sources %+v", got)
			}
		})
	}
}

func sourcesOf(cites []model.SourceCitation) []entities.DocumentSource {
	var out []entities.DocumentSource
	for _, c := range cites {
		if c.Source != nil {
			out = append(out, *c.Source)
		}
	}
	return out
}
