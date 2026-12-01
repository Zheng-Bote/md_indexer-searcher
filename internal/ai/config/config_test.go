// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Model != "qwen3:14b" {
		t.Fatalf("expected default model qwen3:14b, got %s", cfg.Model)
	}
	if cfg.MaxContextTokens != 4000 {
		t.Fatalf("expected default max_context_tokens 4000, got %d", cfg.MaxContextTokens)
	}
	if cfg.Retriever != RetrieverHybrid {
		t.Fatalf("expected default retriever hybrid, got %s", cfg.Retriever)
	}
	if cfg.DBPath != "" {
		t.Fatalf("expected empty default db_path (resolved from the vault by the tools), got %s", cfg.DBPath)
	}
	cfg.DBPath = "/vault/.md_indexer/md_indexer.db"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config with a resolved database should be valid, got: %v", err)
	}
}

func TestConfig_ExplicitDBPathFromEnv(t *testing.T) {
	t.Setenv("MD_AI_DB_PATH", "/data/explicit.db")
	cfg := DefaultConfig()
	cfg.LoadFromEnv()
	if cfg.DBPath != "/data/explicit.db" {
		t.Fatalf("expected MD_AI_DB_PATH to set db_path, got %q", cfg.DBPath)
	}
}

func TestConfig_LoadFromFile(t *testing.T) {
	tmp := t.TempDir() + "/ai.yaml"
	yamlContent := `model: "gemma3:12b"
max_context_tokens: 8000
enable_vectors: true
embedding_model: "bge-m3"
top_k_fts: 15
fusion_graph_weight: 0.40
`
	if err := os.WriteFile(tmp, []byte(yamlContent), 0600); err != nil {
		t.Fatalf("write temp yaml: %v", err)
	}

	cfg := DefaultConfig()
	if err := cfg.LoadFromFile(tmp); err != nil {
		t.Fatalf("LoadFromFile failed: %v", err)
	}
	if cfg.Model != "gemma3:12b" || cfg.MaxContextTokens != 8000 || cfg.TopKFTS != 15 || cfg.FusionGraphWeight != 0.40 {
		t.Errorf("unexpected loaded config: %+v", cfg)
	}
}

func TestConfig_LoadFromEnv(t *testing.T) {
	os.Setenv("MD_AI_MODEL", "llama3")
	os.Setenv("MD_AI_TEMPERATURE", "0.7")
	os.Setenv("MD_AI_GRAPH_DEPTH", "5")
	os.Setenv("MD_AI_JSON", "true")
	os.Setenv("MD_AI_TIMEOUT", "900")
	os.Setenv("MD_AI_ENABLE_VECTORS", "false")
	os.Setenv("MD_AI_EMBEDDING_MODEL", "nomic-embed-text")
	os.Setenv("MD_AI_TOP_K_FTS", "20")
	os.Setenv("MD_AI_FUSION_GRAPH_WEIGHT", "0.45")
	defer func() {
		os.Unsetenv("MD_AI_MODEL")
		os.Unsetenv("MD_AI_TEMPERATURE")
		os.Unsetenv("MD_AI_GRAPH_DEPTH")
		os.Unsetenv("MD_AI_JSON")
		os.Unsetenv("MD_AI_TIMEOUT")
		os.Unsetenv("MD_AI_ENABLE_VECTORS")
		os.Unsetenv("MD_AI_EMBEDDING_MODEL")
		os.Unsetenv("MD_AI_TOP_K_FTS")
		os.Unsetenv("MD_AI_FUSION_GRAPH_WEIGHT")
	}()

	cfg := DefaultConfig()
	cfg.LoadFromEnv()

	if cfg.Model != "llama3" {
		t.Errorf("expected model llama3, got %s", cfg.Model)
	}
	if cfg.Temperature != 0.7 {
		t.Errorf("expected temp 0.7, got %f", cfg.Temperature)
	}
	if cfg.GraphDepth != 5 {
		t.Errorf("expected graph depth 5, got %d", cfg.GraphDepth)
	}
	if !cfg.JSONOutput {
		t.Errorf("expected JSON output true")
	}
	if cfg.Timeout() != 900*time.Second {
		t.Errorf("expected timeout 900s, got %s", cfg.Timeout())
	}
	if cfg.EnableVectors || cfg.EmbeddingModel != "nomic-embed-text" {
		t.Errorf("expected vectors disabled with nomic-embed-text, got %v/%s", cfg.EnableVectors, cfg.EmbeddingModel)
	}
	if cfg.TopKFTS != 20 || cfg.FusionGraphWeight != 0.45 {
		t.Errorf("expected TopKFTS=20 and FusionGraphWeight=0.45, got %d/%f", cfg.TopKFTS, cfg.FusionGraphWeight)
	}
}

func TestConfig_Validate(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DBPath = ""
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error for empty db path")
	}

	cfg = DefaultConfig()
	cfg.OllamaHost = ""
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error for empty host")
	}

	cfg = DefaultConfig()
	cfg.Model = ""
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error for empty model")
	}

	cfg = DefaultConfig()
	cfg.GraphDepth = 0
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error for graph depth 0")
	}

	cfg = DefaultConfig()
	cfg.MaxContextTokens = 50
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error for max context tokens < 100")
	}

	cfg = DefaultConfig()
	cfg.TimeoutSeconds = 0
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error for timeout 0")
	}

	cfg = DefaultConfig()
	cfg.EmbeddingModel = ""
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error for empty embedding model with vectors enabled")
	}

	cfg = DefaultConfig()
	cfg.Retriever = "vector-only"
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error for unknown retriever")
	}
}

func TestConfig_Pricing(t *testing.T) {
	c := DefaultConfig()
	c.DBPath = "x.db"
	c.Pricing = map[string]ModelPrice{
		"claude-opus-5-5": {Input: 5, Output: 25},
		"gemini-pro":      {Input: 1.25, Output: 10, Currency: "EUR"},
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if p, ok := c.PriceFor("claude-opus-5-5"); !ok || p.Currency != "USD" || p.Output != 25 {
		t.Errorf("expected USD default, got %+v %v", p, ok)
	}
	if p, ok := c.PriceFor("gemini-pro"); !ok || p.Currency != "EUR" {
		t.Errorf("expected EUR, got %+v %v", p, ok)
	}
	if _, ok := c.PriceFor("qwen3:14b"); ok {
		t.Error("expected no price for unlisted model")
	}

	c.Pricing["bad"] = ModelPrice{Input: -1}
	if err := c.Validate(); err == nil {
		t.Error("expected error for negative price")
	}
	c.Pricing["bad"] = ModelPrice{Currency: "Euro"}
	if err := c.Validate(); err == nil {
		t.Error("expected error for invalid currency")
	}
}

func TestConfig_MaxContextTokensConfigured(t *testing.T) {
	dir := t.TempDir()
	with := filepath.Join(dir, "with.yaml")
	without := filepath.Join(dir, "without.yaml")
	os.WriteFile(with, []byte("max_context_tokens: 8000\n"), 0o600)
	os.WriteFile(without, []byte("model: qwen3:14b\n"), 0o600)

	c := DefaultConfig()
	if err := c.LoadFromFile(without); err != nil || c.MaxContextTokensConfigured {
		t.Errorf("file without the key must not mark the budget as configured: %v %v", c.MaxContextTokensConfigured, err)
	}
	if err := c.LoadFromFile(with); err != nil || !c.MaxContextTokensConfigured || c.MaxContextTokens != 8000 {
		t.Errorf("file with the key: configured=%v tokens=%d err=%v", c.MaxContextTokensConfigured, c.MaxContextTokens, err)
	}

	c = DefaultConfig()
	t.Setenv("MD_AI_MAX_CONTEXT_TOKENS", "6000")
	c.LoadFromEnv()
	if !c.MaxContextTokensConfigured || c.MaxContextTokens != 6000 {
		t.Errorf("env: configured=%v tokens=%d", c.MaxContextTokensConfigured, c.MaxContextTokens)
	}
}
