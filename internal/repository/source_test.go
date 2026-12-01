// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/md-indexer/internal/entities"
)

func TestRepository_ExposesDocumentSource(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "All_about_Microservices.pdf"), []byte("%PDF"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo, err := NewSQLiteRepository(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteRepository: %v", err)
	}
	defer repo.Close()
	ctx := context.Background()

	withSource := &entities.Document{
		ID: "d-ms", Path: filepath.Join(root, "vault", "Microservices.md"), Title: "Microservices",
		Content: "microservices patterns", Markdown: "# Microservices",
		Metadata: map[string]interface{}{"source": "../All_about_Microservices.pdf"},
	}
	plain := &entities.Document{
		ID: "d-plain", Path: filepath.Join(root, "vault", "Plain.md"), Title: "Plain",
		Content: "microservices notes", Markdown: "# Plain",
	}
	for _, d := range []*entities.Document{withSource, plain} {
		if err := repo.UpsertDocument(ctx, d); err != nil {
			t.Fatalf("UpsertDocument: %v", err)
		}
	}
	wantPath := filepath.Join(root, "All_about_Microservices.pdf")

	doc, err := NewSearchRepository(repo).DocumentByPath(ctx, withSource.Path)
	if err != nil || doc == nil {
		t.Fatalf("DocumentByPath: %v, %v", doc, err)
	}
	if doc.Source == nil || doc.Source.Name != "All_about_Microservices.pdf" || doc.Source.Path != wantPath ||
		!doc.Source.Exists || !doc.Source.Openable {
		t.Errorf("unexpected document source %+v", doc.Source)
	}
	if doc, _ := NewSearchRepository(repo).DocumentByPath(ctx, plain.Path); doc == nil || doc.Source != nil {
		t.Errorf("expected no source for plain document, got %+v", doc)
	}

	res, err := repo.Search(ctx, "microservices")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("expected 2 hits, got %+v", res)
	}
	for _, r := range res {
		switch r.DocumentID {
		case "d-ms":
			if r.Source == nil || r.Source.Path != wantPath {
				t.Errorf("unexpected search hit source %+v", r.Source)
			}
		case "d-plain":
			if r.Source != nil {
				t.Errorf("expected no source for plain hit, got %+v", r.Source)
			}
		}
	}
}
