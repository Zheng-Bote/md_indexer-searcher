// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/vaultdb"
)

func TestRun_Version(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run(context.Background(), []string{"--version"}, &stdout, &stderr); err != nil {
		t.Fatalf("run --version: %v", err)
	}
	if !strings.Contains(stdout.String(), "md-mcp v") {
		t.Errorf("expected version string on stdout, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("expected empty stderr on --version, got %q", stderr.String())
	}
}

func TestRun_UnindexedVaultDoesNotWrite(t *testing.T) {
	emptyVault := t.TempDir()
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"--vault", emptyVault}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for unindexed vault, got nil")
	}
	if _, statErr := os.Stat(filepath.Join(emptyVault, vaultdb.DirName)); !os.IsNotExist(statErr) {
		t.Fatalf("md-mcp must not create %s inside vault, stat err=%v", vaultdb.DirName, statErr)
	}
}

func TestApplyFlagOverrides_OnlyExplicitFlagsWin(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Model = "from-yaml"
	cfg.MaxContextTokens = 16000
	cfg.MaxContextTokensConfigured = false

	applyFlagOverrides(
		cfg,
		map[string]bool{"model": true},
		"/ignored.db",
		"http://ignored:11434",
		"from-flag",
		"classic",
		false,
		"other-embed",
		4000,
		99,
		"/ignored.env",
		"/ignored.yaml",
	)

	if cfg.Model != "from-flag" {
		t.Errorf("expected explicit --model to win, got %q", cfg.Model)
	}
	if cfg.MaxContextTokens != 16000 || cfg.MaxContextTokensConfigured {
		t.Errorf("expected unset --max-context-tokens not to override yaml, got %d (configured=%v)", cfg.MaxContextTokens, cfg.MaxContextTokensConfigured)
	}
	if cfg.DBPath != "" {
		t.Errorf("expected unset --db not to override empty DBPath, got %q", cfg.DBPath)
	}
}
