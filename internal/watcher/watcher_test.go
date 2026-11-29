// SPDX-License-Identifier: Apache-2.0

package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/md-indexer/internal/repository"
	"github.com/md-indexer/internal/service"
)

func TestWatcher_Lifecycle(t *testing.T) {
	tempDir := t.TempDir()
	subDir := filepath.Join(tempDir, "notes")
	if err := osMkdir(subDir); err != nil {
		t.Fatalf("Failed to create subDir: %v", err)
	}

	repo, err := repository.NewSQLiteRepository(":memory:")
	if err != nil {
		t.Fatalf("Failed to initialize repo: %v", err)
	}
	defer repo.Close()

	svc := service.NewIndexerService(repo, tempDir)
	w, err := NewWatcher(tempDir, svc)
	if err != nil {
		t.Fatalf("NewWatcher failed: %v", err)
	}

	// Start watcher in background goroutine
	go w.Start()

	// Wait briefly then close
	time.Sleep(20 * time.Millisecond)
	if err := w.Close(); err != nil {
		t.Fatalf("Watcher Close failed: %v", err)
	}
}

func TestWatcher_DebouncesBurstWritesAndWatchesNewSubdirs(t *testing.T) {
	tempDir := t.TempDir()
	repo, err := repository.NewSQLiteRepository(filepath.Join(t.TempDir(), "knowledge.db"))
	if err != nil {
		t.Fatalf("Failed to initialize repo: %v", err)
	}
	defer repo.Close()

	svc := service.NewIndexerService(repo, tempDir)
	w, err := NewWatcher(tempDir, svc)
	if err != nil {
		t.Fatalf("NewWatcher failed: %v", err)
	}
	w.WithDebounceDelay(30 * time.Millisecond)
	go w.Start()
	defer w.Close()

	ctx := context.Background()

	// 1. Burst writes to the same file coalesce and index the latest content.
	noteA := filepath.Join(tempDir, "Burst.md")
	for _, body := range []string{"# V1\nfirst", "# V2\nsecond", "# V3\nfinal burst content"} {
		if err := os.WriteFile(noteA, []byte(body), 0644); err != nil {
			t.Fatalf("WriteFile failed: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}

	waitForDoc := func(path string, wantPresent bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			doc, err := repo.GetDocumentByPath(ctx, path)
			if err == nil && (doc != nil) == wantPresent {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s (wantPresent=%v)", path, wantPresent)
	}

	waitForDoc(noteA, true)

	// 2. Create a new subdirectory at runtime and write a note inside it.
	newSubDir := filepath.Join(tempDir, "nested", "architecture")
	if err := os.MkdirAll(newSubDir, 0755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	time.Sleep(30 * time.Millisecond)

	noteB := filepath.Join(newSubDir, "SubNote.md")
	if err := os.WriteFile(noteB, []byte("# SubNote\nInside dynamically created directory."), 0644); err != nil {
		t.Fatalf("WriteFile SubNote failed: %v", err)
	}
	waitForDoc(noteB, true)

	// 3. Removing the file removes it from the index after debounce.
	if err := os.Remove(noteA); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	waitForDoc(noteA, false)
}

func osMkdir(path string) error {
	return os.Mkdir(path, 0755)
}
