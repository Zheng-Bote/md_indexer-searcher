// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package gaps

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/md-indexer/internal/entities"
	"github.com/md-indexer/internal/repository"
)

func TestBuildReport(t *testing.T) {
	ctx := context.Background()
	repo, err := repository.NewSQLiteRepository(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	old := time.Now().AddDate(0, 0, -200)
	add := func(title, markdown, status string, modified time.Time, rels ...entities.EntityRelation) {
		t.Helper()
		doc := &entities.Document{
			ID: title, Path: "/v/" + title + ".md", Title: title, Hash: title, Markdown: markdown, ModifiedAt: modified,
			Metadata: map[string]interface{}{"status": status},
			Sections: []entities.Section{{ID: title + "-1", Heading: "H", Level: 1, Content: "text"}},
		}
		if len(rels) > 0 {
			doc.IsEntity, doc.EntityType, doc.EntityName, doc.EntityRelations = true, "Note", title, rels
		}
		if err := repo.UpsertDocument(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
	add("A", "[[Bu\u0308ro]] [[Missing]] [[Once]] [[7]] [[pic.png]]", "", old,
		entities.EntityRelation{SourceID: "A", TargetID: "Gateway", Type: "USES"},
		entities.EntityRelation{SourceID: "A", TargetID: "some-tag", Type: "TAGS"})
	add("B\u00fcro", "[[missing]] and https://example.com/web", "", old,
		entities.EntityRelation{SourceID: "B\u00fcro", TargetID: "Gateway", Type: "USES"},
		entities.EntityRelation{SourceID: "B\u00fcro", TargetID: "web", Type: "RELATION"})
	add("Alone", "[[Alone]]", "", old)
	add("ADR-1", "[[A]]", "", old)
	add("ADR-2", "[[A]]", "proposed", old)
	add("ADR-3", "[[A]]", "proposed", time.Now())
	add("ADR-4", "[[A]]", "accepted", old)
	for _, id := range []string{"A", "B\u00fcro", "Alone", "ADR-1", "ADR-2", "ADR-3"} {
		if err := repo.SaveEmbedding(ctx, id+"-1", []byte{0, 0, 0, 0}, 1, "bge-m3:latest", "h"); err != nil {
			t.Fatal(err)
		}
	}

	r, err := BuildReport(ctx, repo.GetDB(), "bge-m3", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"missing_documents":  "Gateway Missing",
		"broken_links":       "Once",
		"adr_status":         "ADR-1 ADR-2",
		"missing_embeddings": "ADR-4",
		"orphans":            "Alone",
	}
	for _, c := range r.Categories {
		var got []string
		for _, f := range c.Findings {
			name := f.Name
			if name == "" {
				name = f.Documents[0].Title
			}
			got = append(got, name)
		}
		if s := strings.Join(got, " "); s != want[c.ID] {
			t.Errorf("%s: got %q, want %q", c.ID, s, want[c.ID])
		}
		delete(want, c.ID)
	}
	if len(want) > 0 {
		t.Errorf("missing categories: %v", want)
	}

	limited, err := BuildReport(ctx, repo.GetDB(), "", 1)
	if err != nil {
		t.Fatal(err)
	}
	limited.AddSuggestions([]Finding{{Name: "v", Note: "Backup"}})
	md := limited.Markdown()
	for _, s := range []string{"7 Dokumente geprüft", "- **Gateway**: A, Büro\n- … und 1 weitere", "- **v**: Backup"} {
		if !strings.Contains(md, s) {
			t.Errorf("report lacks %q:\n%s", s, md)
		}
	}
	if strings.Contains(md, "Embeddings") {
		t.Error("the embedding check must be skipped without an embedding model")
	}
	if f := limited.Categories[len(limited.Categories)-1].Findings[0]; f.Source != SourceLLM {
		t.Errorf("suggestion not marked as llm: %+v", f)
	}
}
