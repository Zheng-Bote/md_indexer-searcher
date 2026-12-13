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

func TestNewReadOnlySQLiteRepository(t *testing.T) {
	ctx := context.Background()
	dbFile := filepath.Join(t.TempDir(), "index.db")

	writer, err := NewSQLiteRepository(dbFile)
	if err != nil {
		t.Fatalf("NewSQLiteRepository: %v", err)
	}
	err = writer.UpsertDocument(ctx, &entities.Document{
		ID:       "doc-1",
		Path:     "notes/hello.md",
		Title:    "Hello Vault",
		Content:  "Read only verification content.",
		Markdown: "# Hello Vault\n\nRead only verification content.\n",
		Sections: []entities.Section{
			{ID: "doc-1-s1", Heading: "Hello Vault", Level: 1, Content: "Read only verification content."},
		},
	})
	if err != nil {
		t.Fatalf("UpsertDocument: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close writer: %v", err)
	}

	ro, err := NewReadOnlySQLiteRepository(dbFile)
	if err != nil {
		t.Fatalf("NewReadOnlySQLiteRepository: %v", err)
	}
	defer func() { _ = ro.Close() }()

	results, err := ro.Search(ctx, "verification")
	if err != nil {
		t.Fatalf("Search on read-only repo: %v", err)
	}
	if len(results) != 1 || results[0].Title != "Hello Vault" {
		t.Fatalf("unexpected search results: %+v", results)
	}

	if _, err := ro.GetDB().ExecContext(ctx, "CREATE TABLE should_fail (id INT)"); err == nil {
		t.Fatal("expected write statement on read-only repository to fail, got nil")
	}
}

func TestNewReadOnlySQLiteRepository_MissingFileDoesNotCreate(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.db")
	if _, err := NewReadOnlySQLiteRepository(missing); err == nil {
		t.Fatal("expected error for missing database file, got nil")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("expected missing file not to be created, stat err=%v", err)
	}
}
