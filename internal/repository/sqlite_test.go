// SPDX-License-Identifier: Apache-2.0

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/md-indexer/internal/entities"
)

func TestSQLiteRepository_UpsertEntityAndRelations(t *testing.T) {
	ctx := context.Background()
	repo, err := NewSQLiteRepository(":memory:")
	if err != nil {
		t.Fatalf("Failed to initialize in-memory SQLite: %v", err)
	}
	defer repo.Close()

	doc := &entities.Document{
		ID:         "doc-1",
		Path:       "/vault/AuthGateway.md",
		Title:      "AuthGateway",
		Hash:       "hash-123",
		ModifiedAt: time.Now(),
		IndexedAt:  time.Now(),
		IsEntity:   true,
		EntityType: "service",
		EntityName: "AuthGateway",
		Tags:       []string{"security", "gateway"},
		EntityProperties: map[string]string{
			"owner": "sec-ops",
			"tier":  "critical",
		},
		EntityRelations: []entities.EntityRelation{
			{SourceID: "AuthGateway", TargetID: "Database", Type: "USES"},
			{SourceID: "AuthGateway", TargetID: "Cache", Type: "USES"},
		},
	}

	// 1. Upsert entity with forward relations (Database and Cache do not exist yet)
	if err := repo.UpsertDocument(ctx, doc); err != nil {
		t.Fatalf("UpsertDocument failed: %v", err)
	}

	db := repo.GetDB()

	// 2. Verify entity row
	var entType, entName string
	err = db.QueryRowContext(ctx, "SELECT type_id, name FROM entities WHERE id = ?", "AuthGateway").Scan(&entType, &entName)
	if err != nil {
		t.Fatalf("Failed to query inserted entity: %v", err)
	}
	if entType != "service" || entName != "AuthGateway" {
		t.Errorf("Expected type 'service' and name 'AuthGateway', got %s, %s", entType, entName)
	}

	// 3. Verify stub target entities exist
	var stubType string
	err = db.QueryRowContext(ctx, "SELECT type_id FROM entities WHERE id = ?", "Database").Scan(&stubType)
	if err != nil {
		t.Fatalf("Expected stub entity for Database: %v", err)
	}
	if stubType != "unresolved" {
		t.Errorf("Expected stub type 'unresolved', got %s", stubType)
	}

	// 4. Verify relations
	rows, err := db.QueryContext(ctx, "SELECT target_entity_id, relation_type FROM entity_relations WHERE source_entity_id = ?", "AuthGateway")
	if err != nil {
		t.Fatalf("Failed to query relations: %v", err)
	}
	defer rows.Close()

	relCount := 0
	for rows.Next() {
		var target, relType string
		if err := rows.Scan(&target, &relType); err != nil {
			t.Fatalf("Failed to scan relation: %v", err)
		}
		relCount++
		if relType != "USES" {
			t.Errorf("Expected relation_type 'USES', got %s", relType)
		}
	}
	if relCount != 2 {
		t.Errorf("Expected 2 relations, got %d", relCount)
	}

	// 5. Verify properties
	var propValue string
	err = db.QueryRowContext(ctx, "SELECT property_value FROM entity_properties WHERE entity_id = ? AND property_key = ?", "AuthGateway", "owner").Scan(&propValue)
	if err != nil || propValue != "sec-ops" {
		t.Errorf("Expected property owner='sec-ops', got %s, err: %v", propValue, err)
	}

	// 6. Test forward entity resolution when Database is indexed later
	dbDoc := &entities.Document{
		ID:         "doc-2",
		Path:       "/vault/Database.md",
		Title:      "Database",
		Hash:       "hash-456",
		ModifiedAt: time.Now(),
		IndexedAt:  time.Now(),
		IsEntity:   true,
		EntityType: "storage",
		EntityName: "Database",
	}
	if err := repo.UpsertDocument(ctx, dbDoc); err != nil {
		t.Fatalf("UpsertDocument for Database failed: %v", err)
	}

	err = db.QueryRowContext(ctx, "SELECT type_id FROM entities WHERE id = ?", "Database").Scan(&stubType)
	if err != nil {
		t.Fatalf("Failed to query resolved Database entity: %v", err)
	}
	if stubType != "storage" {
		t.Errorf("Expected resolved type 'storage', got %s", stubType)
	}
}

func TestSQLiteRepository_CRUD_Search_AndBacklinks(t *testing.T) {
	ctx := context.Background()
	repo, err := NewSQLiteRepository(":memory:")
	if err != nil {
		t.Fatalf("Failed to initialize repo: %v", err)
	}
	defer repo.Close()

	doc1 := &entities.Document{
		ID:         "doc-101",
		Path:       "/vault/DocA.md",
		Title:      "Document Alpha",
		Content:    "Alpha is an encryption component handling cipher algorithms.",
		Hash:       "hash-alpha",
		ModifiedAt: time.Now(),
		IndexedAt:  time.Now(),
		Tags:       []string{"crypto", "security"},
		Links: []entities.Link{
			{SourceDocID: "doc-101", TargetDocID: "doc-102"},
		},
		Sections: []entities.Section{
			{ID: "doc-101-s1", DocumentID: "doc-101", Heading: "Overview", Level: 1, Content: "Alpha overview content."},
		},
	}

	doc2 := &entities.Document{
		ID:         "doc-102",
		Path:       "/vault/DocB.md",
		Title:      "Document Beta",
		Content:    "Beta is a database adapter with connection pooling.",
		Hash:       "hash-beta",
		ModifiedAt: time.Now(),
		IndexedAt:  time.Now(),
		Tags:       []string{"db"},
	}

	if err := repo.UpsertDocument(ctx, doc1); err != nil {
		t.Fatalf("Upsert doc1 failed: %v", err)
	}
	if err := repo.UpsertDocument(ctx, doc2); err != nil {
		t.Fatalf("Upsert doc2 failed: %v", err)
	}

	// 1. GetDocumentByPath
	foundDoc, err := repo.GetDocumentByPath(ctx, "/vault/DocA.md")
	if err != nil || foundDoc == nil {
		t.Fatalf("Expected to find DocA by path, got %v, err: %v", foundDoc, err)
	}
	if foundDoc.ID != "doc-101" {
		t.Errorf("Expected ID 'doc-101', got %s", foundDoc.ID)
	}

	notFound, err := repo.GetDocumentByPath(ctx, "/non/existent.md")
	if err != nil || notFound != nil {
		t.Errorf("Expected nil for non-existent path, got %v, err: %v", notFound, err)
	}

	// 2. GetAllDocuments
	allDocs, err := repo.GetAllDocuments(ctx)
	if err != nil {
		t.Fatalf("GetAllDocuments failed: %v", err)
	}
	if len(allDocs) != 2 {
		t.Errorf("Expected 2 documents, got %d", len(allDocs))
	}

	// 3. FTS Search
	searchResults, err := repo.Search(ctx, "encryption")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(searchResults) == 0 {
		t.Errorf("Expected search results for 'encryption', got 0")
	} else if searchResults[0].DocumentID != "doc-101" || searchResults[0].Path != "/vault/DocA.md" {
		t.Errorf("Expected match for doc-101 (/vault/DocA.md), got %+v", searchResults[0])
	}

	// 4. SearchRepository tests
	searchRepo := NewSearchRepository(repo)

	// FindDocumentByTitle
	byTitle, err := searchRepo.FindDocumentByTitle(ctx, "Document Beta")
	if err != nil || byTitle == nil {
		t.Fatalf("FindDocumentByTitle failed: %v", err)
	}
	if byTitle.ID != "doc-102" {
		t.Errorf("Expected ID doc-102, got %s", byTitle.ID)
	}

	// GetBacklinks (doc1 links to doc2)
	backlinks, err := searchRepo.GetBacklinks(ctx, "doc-102")
	if err != nil {
		t.Fatalf("GetBacklinks failed: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0] != "Document Alpha" {
		t.Errorf("Expected backlink from 'Document Alpha', got %+v", backlinks)
	}

	// FindEntityByName (non-existent) and FindDocumentByTitle (non-existent)
	ghostEnt, err := searchRepo.FindEntityByName(ctx, "Ghost")
	if err != nil || ghostEnt != nil {
		t.Errorf("Expected nil for non-existent entity, got %v, err: %v", ghostEnt, err)
	}
	ghostDoc, err := searchRepo.FindDocumentByTitle(ctx, "Ghost")
	if err != nil || ghostDoc != nil {
		t.Errorf("Expected nil for non-existent document, got %v, err: %v", ghostDoc, err)
	}

	doc1.Metadata = map[string]interface{}{"author": "alice", "version": 2}
	if err := repo.UpsertDocument(ctx, doc1); err != nil {
		t.Fatalf("Re-upsert doc1 with metadata failed: %v", err)
	}
	var metaCount int
	repo.GetDB().QueryRowContext(ctx, "SELECT count(*) FROM metadata WHERE document_id = 'doc-101'").Scan(&metaCount)
	if metaCount != 2 {
		t.Errorf("Expected 2 metadata rows for doc-101, got %d", metaCount)
	}

	// 5. RemoveDocument (must also cascade-delete sections, links, tags, metadata, fts)
	if err := repo.RemoveDocument(ctx, "/vault/DocA.md"); err != nil {
		t.Fatalf("RemoveDocument failed: %v", err)
	}
	deletedDoc, err := repo.GetDocumentByPath(ctx, "/vault/DocA.md")
	if err != nil || deletedDoc != nil {
		t.Errorf("Expected nil after removal, got %v", deletedDoc)
	}
	for _, query := range []string{
		"SELECT count(*) FROM sections WHERE document_id = 'doc-101'",
		"SELECT count(*) FROM links WHERE source_document_id = 'doc-101'",
		"SELECT count(*) FROM document_tags WHERE document_id = 'doc-101'",
		"SELECT count(*) FROM metadata WHERE document_id = 'doc-101'",
		"SELECT count(*) FROM fts_documents WHERE id = 'doc-101'",
		"SELECT count(*) FROM fts_sections WHERE document_id = 'doc-101'",
	} {
		var n int
		repo.GetDB().QueryRowContext(ctx, query).Scan(&n)
		if n != 0 {
			t.Errorf("Expected 0 orphan rows for (%s), got %d", query, n)
		}
	}
}

func TestSQLiteRepository_FTSSections(t *testing.T) {
	ctx := context.Background()
	repo, err := NewSQLiteRepository(filepath.Join(t.TempDir(), "knowledge.db"))
	if err != nil {
		t.Fatalf("Failed to initialize SQLite: %v", err)
	}
	defer repo.Close()

	doc := &entities.Document{
		ID:               "doc-1",
		Path:             "/vault/Crypto.md",
		Title:            "Crypto",
		Tags:             []string{"security"},
		IsEntity:         true,
		EntityType:       "Note",
		EntityName:       "Crypto",
		EntityProperties: map[string]string{"notebook": "infra"},
		Sections: []entities.Section{
			{ID: "doc-1-title", Heading: "Crypto", Level: 1, Content: ""},
			{ID: "doc-1-aes", Heading: "AES", Level: 2, Content: "AES-GCM envelope encryption."},
		},
	}
	if err := repo.UpsertDocument(ctx, doc); err != nil {
		t.Fatalf("UpsertDocument failed: %v", err)
	}

	db := repo.GetDB()
	countFor := func(match string) int {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM fts_sections WHERE fts_sections MATCH ?", match).Scan(&n); err != nil {
			t.Fatalf("FTS query %q failed: %v", match, err)
		}
		return n
	}

	// Empty sections are not indexed; title, heading, tags, content and metadata are searchable.
	var total int
	db.QueryRowContext(ctx, "SELECT count(*) FROM fts_sections").Scan(&total)
	if total != 1 {
		t.Errorf("Expected 1 indexed section, got %d", total)
	}
	for _, m := range []string{"title:Crypto", "heading:AES", "tags:security", "content:envelope", "metadata:infra"} {
		if countFor(m) != 1 {
			t.Errorf("Expected match for %q", m)
		}
	}

	// Re-upsert replaces instead of duplicating.
	if err := repo.UpsertDocument(ctx, doc); err != nil {
		t.Fatalf("UpsertDocument failed: %v", err)
	}
	db.QueryRowContext(ctx, "SELECT count(*) FROM fts_sections").Scan(&total)
	if total != 1 {
		t.Errorf("Expected 1 indexed section after re-upsert, got %d", total)
	}

	// Backfill: an empty fts_sections table is rebuilt by the migration.
	if _, err := db.ExecContext(ctx, "DELETE FROM fts_sections"); err != nil {
		t.Fatalf("Failed to clear fts_sections: %v", err)
	}
	if err := migrate(db); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	if countFor("heading:AES AND tags:security AND metadata:infra") != 1 {
		t.Errorf("Expected backfilled section with tags and metadata")
	}
}

// TestSQLiteRepository_ConcurrentWriterAndReader simulates md-indexer writing while md-api reads the same file.
func TestSQLiteRepository_ConcurrentWriterAndReader(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "shared.db")

	writer, err := NewSQLiteRepository(dbPath)
	if err != nil {
		t.Fatalf("Failed to open writer: %v", err)
	}
	defer writer.Close()
	reader, err := NewSQLiteRepository(dbPath)
	if err != nil {
		t.Fatalf("Failed to open reader: %v", err)
	}
	defer reader.Close()

	var mode string
	if err := reader.GetDB().QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("expected journal_mode wal, got %q (err %v)", mode, err)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			doc := &entities.Document{
				ID:         fmt.Sprintf("doc-%d", i),
				Path:       fmt.Sprintf("/vault/note-%d.md", i),
				Title:      fmt.Sprintf("Note %d", i),
				Content:    "concurrent ingestion pipeline note",
				Hash:       fmt.Sprintf("hash-%d", i),
				ModifiedAt: time.Now(),
				IndexedAt:  time.Now(),
			}
			if err := writer.UpsertDocument(ctx, doc); err != nil {
				errs <- fmt.Errorf("write %d: %w", i, err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			if _, err := reader.Search(ctx, "ingestion"); err != nil {
				errs <- fmt.Errorf("read %d: %w", i, err)
				return
			}
		}
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestSQLiteRepository_MigratesDocumentsMarkdownColumn(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	if _, err := legacy.Exec(`CREATE TABLE documents (id TEXT PRIMARY KEY, path TEXT UNIQUE, title TEXT, hash TEXT, modified_at DATETIME, indexed_at DATETIME);
		INSERT INTO documents (id, path, title, hash) VALUES ('d1', '/vault/A.md', 'A', 'h1');`); err != nil {
		t.Fatalf("seed legacy db: %v", err)
	}
	legacy.Close()

	repo, err := NewSQLiteRepository(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteRepository on legacy db: %v", err)
	}
	defer repo.Close()

	doc, err := repo.GetDocumentByPath(context.Background(), "/vault/A.md")
	if err != nil || doc == nil {
		t.Fatalf("GetDocumentByPath after migration: %v, %v", doc, err)
	}
	if doc.HasMarkdown {
		t.Errorf("Expected legacy row without Markdown to report HasMarkdown=false")
	}
}

func TestSQLiteRepository_RekeyEmbeddings(t *testing.T) {
	repo, err := NewSQLiteRepository(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	for _, id := range []string{"old-overview", "old-Setup#2", "older-Setup", "x-old-Setup"} {
		if _, err := repo.GetDB().Exec(`INSERT INTO section_embeddings (section_id, embedding, dimensions, model, content_hash, created_at)
			VALUES (?, X'00', 1, 'bge-m3', 'h', CURRENT_TIMESTAMP)`, id); err != nil {
			t.Fatal(err)
		}
	}

	n, err := repo.RekeyEmbeddings(ctx, "old", "new")
	if err != nil || n != 2 {
		t.Fatalf("RekeyEmbeddings: n=%d err=%v", n, err)
	}
	rows, err := repo.GetDB().Query(`SELECT section_id FROM section_embeddings ORDER BY section_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id string
		rows.Scan(&id)
		got = append(got, id)
	}
	want := []string{"new-Setup#2", "new-overview", "older-Setup", "x-old-Setup"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSQLiteRepository_UpsertAndRemoveRollBackOnFailure(t *testing.T) {
	repo, err := NewSQLiteRepository(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	doc := &entities.Document{ID: "d1", Path: "/vault/A.md", Title: "A", Hash: "h1",
		Sections: []entities.Section{{ID: "d1-overview", Heading: "Overview", Content: "original"}}}
	if err := repo.UpsertDocument(ctx, doc); err != nil {
		t.Fatalf("initial upsert: %v", err)
	}

	// Any failing statement must abort the whole upsert and keep the previous state.
	if _, err := repo.GetDB().Exec(`CREATE TRIGGER fail_metadata BEFORE INSERT ON metadata BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	changed := *doc
	changed.Hash = "h2"
	changed.Metadata = map[string]interface{}{"status": "draft"}
	changed.Sections = []entities.Section{{ID: "d1-overview", Heading: "Overview", Content: "changed"}}
	if err := repo.UpsertDocument(ctx, &changed); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected upsert error, got %v", err)
	}
	var hash, content string
	if err := repo.GetDB().QueryRow(`SELECT d.hash, s.content FROM documents d JOIN sections s ON s.document_id = d.id WHERE d.path = ?`, doc.Path).Scan(&hash, &content); err != nil {
		t.Fatalf("previous state lost: %v", err)
	}
	if hash != "h1" || content != "original" {
		t.Errorf("expected rollback to h1/original, got %s/%s", hash, content)
	}

	if _, err := repo.GetDB().Exec(`CREATE TRIGGER fail_delete BEFORE DELETE ON sections BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	if err := repo.RemoveDocument(ctx, doc.Path); err == nil {
		t.Fatal("expected remove error")
	}
	if d, _ := repo.GetDocumentByPath(ctx, doc.Path); d == nil {
		t.Error("document must survive a failed remove")
	}
}

func TestSQLiteRepository_EnsureIndexesOnlyOnRequest(t *testing.T) {
	ctx := context.Background()
	repo, err := NewSQLiteRepository(filepath.Join(t.TempDir(), "idx.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	indexes := func() map[string]bool {
		rows, err := repo.GetDB().Query(`SELECT name FROM sqlite_master WHERE type = 'index' AND name LIKE 'idx_%'`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]bool{}
		for rows.Next() {
			var n string
			rows.Scan(&n)
			out[n] = true
		}
		return out
	}
	// Readers (md-api, md-ai) open the database without creating the writer indexes.
	if got := indexes(); got["idx_sections_document"] || got["idx_section_embeddings_model_created"] {
		t.Fatalf("opening the repository must not create writer indexes: %v", got)
	}
	for i := 0; i < 2; i++ { // the second run is a no-op
		if err := repo.EnsureIndexes(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := indexes(); !got["idx_sections_document"] || !got["idx_section_embeddings_model_created"] {
		t.Fatalf("missing writer indexes: %v", got)
	}

	for query, index := range map[string]string{
		`SELECT count(*), max(created_at) FROM section_embeddings WHERE model = 'm'`:                   "idx_section_embeddings_model_created",
		`SELECT section_id, embedding FROM section_embeddings WHERE model = 'm' AND created_at >= 'x'`: "idx_section_embeddings_model_created",
		`SELECT rowid FROM sections WHERE document_id IN ('a', 'b') AND length(content) > 0`:           "idx_sections_document",
	} {
		var plan strings.Builder
		rows, err := repo.GetDB().Query("EXPLAIN QUERY PLAN " + query)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id, parent, unused int
			var detail string
			rows.Scan(&id, &parent, &unused, &detail)
			plan.WriteString(detail + "\n")
		}
		rows.Close()
		if !strings.Contains(plan.String(), index) {
			t.Errorf("%s does not use %s:\n%s", query, index, plan.String())
		}
	}
}
