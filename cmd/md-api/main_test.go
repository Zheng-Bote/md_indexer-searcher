// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/md-indexer/internal/vaultdb"
)

func TestResolveDBOrMemory(t *testing.T) {
	dir := t.TempDir()

	// Without an index and allowUnindexed=false -> error
	if _, _, err := resolveDBOrMemory(dir, false); err == nil {
		t.Fatal("expected error for unindexed vault when allowUnindexed is false")
	}

	// Without an index and allowUnindexed=true -> :memory:, indexed=false
	path, indexed, err := resolveDBOrMemory(dir, true)
	if err != nil || path != ":memory:" || indexed {
		t.Fatalf("got path=%q indexed=%v err=%v, want :memory:, false, nil", path, indexed, err)
	}

	// Empty vault and allowUnindexed=true -> :memory:, indexed=false
	path, indexed, err = resolveDBOrMemory("", true)
	if err != nil || path != ":memory:" || indexed {
		t.Fatalf("got path=%q indexed=%v err=%v, want :memory:, false, nil", path, indexed, err)
	}

	// With an existing vault index -> resolved path, indexed=true
	dbDir := filepath.Join(dir, vaultdb.DirName)
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbFile := filepath.Join(dbDir, vaultdb.FileName)
	if err := os.WriteFile(dbFile, []byte("sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, indexed, err = resolveDBOrMemory(dir, true)
	if err != nil || !indexed || path == ":memory:" {
		t.Fatalf("got path=%q indexed=%v err=%v, want file path, true, nil", path, indexed, err)
	}
}
