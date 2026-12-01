// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"gopkg.in/yaml.v2"
)

// Config encapsulates configuration parameters for md-ai.
type Config struct {
	DBPath           string  `json:"db_path" yaml:"db_path"`
	OllamaHost       string  `json:"ollama_host" yaml:"ollama_host"`
	Model            string  `json:"model" yaml:"model"`
	Temperature      float64 `json:"temperature" yaml:"temperature"`
	MaxTokens        int     `json:"max_tokens" yaml:"max_tokens"`
	MaxContextTokens int     `json:"max_context_tokens" yaml:"max_context_tokens"`
	// MaxContextTokensConfigured is true when max_context_tokens was set explicitly (config file,
	// MD_AI_MAX_CONTEXT_TOKENS or flag); clients may then not override the local context budget.
	MaxContextTokensConfigured bool `json:"-" yaml:"-"`
	GraphDepth                 int  `json:"graph_depth" yaml:"graph_depth"`
	TimeoutSeconds             int  `json:"timeout_seconds" yaml:"timeout_seconds"`
	JSONOutput                 bool `json:"json_output" yaml:"json_output"`

	// Retriever selects the retrieval implementation: RetrieverHybrid or RetrieverClassic.
	Retriever          string  `json:"retriever" yaml:"retriever"`
	TopKFTS            int     `json:"top_k_fts" yaml:"top_k_fts"`
	FusionFTSWeight    float64 `json:"fusion_fts_weight" yaml:"fusion_fts_weight"`
	FusionGraphWeight  float64 `json:"fusion_graph_weight" yaml:"fusion_graph_weight"`
	FusionEntityWeight float64 `json:"fusion_entity_weight" yaml:"fusion_entity_weight"`

	// Vector retrieval uses section embeddings written by the indexer (-embed-model) with the same model.
	EnableVectors      bool    `json:"enable_vectors" yaml:"enable_vectors"`
	EmbeddingModel     string  `json:"embedding_model" yaml:"embedding_model"`
	TopKVector         int     `json:"top_k_vector" yaml:"top_k_vector"`
	MinVectorScore     float64 `json:"min_vector_score" yaml:"min_vector_score"`
	FusionVectorWeight float64 `json:"fusion_vector_weight" yaml:"fusion_vector_weight"`

	// Cloud models (providers configured in the .env file, see envfile.go) get their own budgets,
	// because MaxContextTokens/MaxTokens/TimeoutSeconds are tuned for local CPU inference.
	EnvFile               string            `json:"env_file" yaml:"env_file"`
	CloudMaxContextTokens int               `json:"cloud_max_context_tokens" yaml:"cloud_max_context_tokens"`
	CloudMaxTokens        int               `json:"cloud_max_tokens" yaml:"cloud_max_tokens"`
	CloudTimeoutSeconds   int               `json:"cloud_timeout_seconds" yaml:"cloud_timeout_seconds"`
	ClaudeEffort          string            `json:"claude_effort" yaml:"claude_effort"`
	ClaudeEffortByModel   map[string]string `json:"claude_effort_by_model" yaml:"claude_effort_by_model"`

	// PromptsFile is the prompt collection (modes and question templates); empty uses
	// ~/.config/md-indexer/prompts.yaml. A missing file means no presets.
	PromptsFile string `json:"prompts_file" yaml:"prompts_file"`

	// Pricing maps cloud model names to their prices; answers of listed models report an estimated cost.
	Pricing map[string]ModelPrice `json:"pricing" yaml:"pricing"`
}

// ModelPrice is the price of a cloud model per one million tokens.
type ModelPrice struct {
	Input  float64 `json:"input" yaml:"input"`
	Output float64 `json:"output" yaml:"output"`
	// Currency is an ISO 4217 code; empty means USD.
	Currency string `json:"currency" yaml:"currency"`
}

// Retriever implementations.
const (
	RetrieverHybrid  = "hybrid"
	RetrieverClassic = "classic"
)

// DefaultConfig returns the default configuration.
func DefaultConfig() *Config {
	return &Config{
		// Empty: the tools resolve the vault's index database (see internal/vaultdb).
		DBPath:           "",
		OllamaHost:       "http://localhost:11434",
		Model:            "qwen3:14b",
		Temperature:      0.2,
		MaxTokens:        2048,
		MaxContextTokens: 4000,
		GraphDepth:       3,
		TimeoutSeconds:   600,
		JSONOutput:       false,

		Retriever:          RetrieverHybrid,
		TopKFTS:            25,
		FusionFTSWeight:    0.35,
		FusionGraphWeight:  0.20,
		FusionEntityWeight: 0.10,

		EnableVectors:      true,
		EmbeddingModel:     "bge-m3",
		TopKVector:         25,
		MinVectorScore:     0.55,
		FusionVectorWeight: 0.35,

		CloudMaxContextTokens: 16000,
		CloudMaxTokens:        16000,
		CloudTimeoutSeconds:   180,
		ClaudeEffort:          "medium",
	}
}

// LoadFromFile reads YAML configuration from path and merges non-empty values into c.
func (c *Config) LoadFromFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(data, c); err != nil {
		return err
	}
	var explicit struct {
		MaxContextTokens *int `yaml:"max_context_tokens"`
	}
	if yaml.Unmarshal(data, &explicit) == nil && explicit.MaxContextTokens != nil {
		c.MaxContextTokensConfigured = true
	}
	return nil
}

// LoadDefaultFiles loads ~/.config/md-indexer/ai.yaml and ./md-ai.yaml if they exist,
// and then applies MD_AI_CONFIG if set.
func (c *Config) LoadDefaultFiles() error {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		userCfg := filepath.Join(home, ".config", "md-indexer", "ai.yaml")
		if _, err := os.Stat(userCfg); err == nil {
			if err := c.LoadFromFile(userCfg); err != nil {
				return fmt.Errorf("failed to load %s: %w", userCfg, err)
			}
		}
	}
	if _, err := os.Stat("md-ai.yaml"); err == nil {
		if err := c.LoadFromFile("md-ai.yaml"); err != nil {
			return fmt.Errorf("failed to load md-ai.yaml: %w", err)
		}
	}
	if envPath := os.Getenv("MD_AI_CONFIG"); envPath != "" {
		if err := c.LoadFromFile(envPath); err != nil {
			return fmt.Errorf("failed to load %s: %w", envPath, err)
		}
	}
	return nil
}

// LoadFromEnv overrides configuration values with environment variables if present.
func (c *Config) LoadFromEnv() {
	if val := os.Getenv("MD_AI_DB_PATH"); val != "" {
		c.DBPath = val
	}
	if val := os.Getenv("MD_AI_OLLAMA_HOST"); val != "" {
		c.OllamaHost = val
	}
	if val := os.Getenv("MD_AI_MODEL"); val != "" {
		c.Model = val
	}
	if val := os.Getenv("MD_AI_TEMPERATURE"); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			c.Temperature = f
		}
	}
	if val := os.Getenv("MD_AI_MAX_TOKENS"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.MaxTokens = i
		}
	}
	if val := os.Getenv("MD_AI_MAX_CONTEXT_TOKENS"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.MaxContextTokens = i
			c.MaxContextTokensConfigured = true
		}
	}
	if val := os.Getenv("MD_AI_GRAPH_DEPTH"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.GraphDepth = i
		}
	}
	if val := os.Getenv("MD_AI_TIMEOUT"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.TimeoutSeconds = i
		}
	}
	if val := os.Getenv("MD_AI_RETRIEVER"); val != "" {
		c.Retriever = val
	}
	if val := os.Getenv("MD_AI_TOP_K_FTS"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.TopKFTS = i
		}
	}
	if val := os.Getenv("MD_AI_ENABLE_VECTORS"); val != "" {
		c.EnableVectors = val == "true" || val == "1"
	}
	if val := os.Getenv("MD_AI_EMBEDDING_MODEL"); val != "" {
		c.EmbeddingModel = val
	}
	if val := os.Getenv("MD_AI_TOP_K_VECTOR"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.TopKVector = i
		}
	}
	if val := os.Getenv("MD_AI_MIN_VECTOR_SCORE"); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			c.MinVectorScore = f
		}
	}
	if val := os.Getenv("MD_AI_FUSION_FTS_WEIGHT"); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			c.FusionFTSWeight = f
		}
	}
	if val := os.Getenv("MD_AI_FUSION_VECTOR_WEIGHT"); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			c.FusionVectorWeight = f
		}
	}
	if val := os.Getenv("MD_AI_FUSION_GRAPH_WEIGHT"); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			c.FusionGraphWeight = f
		}
	}
	if val := os.Getenv("MD_AI_FUSION_ENTITY_WEIGHT"); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			c.FusionEntityWeight = f
		}
	}
	if val := os.Getenv("MD_AI_JSON"); val != "" {
		c.JSONOutput = val == "true" || val == "1"
	}
	if val := os.Getenv("MD_AI_ENV_FILE"); val != "" {
		c.EnvFile = val
	}
	if val := os.Getenv("MD_AI_CLOUD_MAX_CONTEXT_TOKENS"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.CloudMaxContextTokens = i
		}
	}
	if val := os.Getenv("MD_AI_CLOUD_MAX_TOKENS"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.CloudMaxTokens = i
		}
	}
	if val := os.Getenv("MD_AI_CLOUD_TIMEOUT"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			c.CloudTimeoutSeconds = i
		}
	}
	if val := os.Getenv("MD_AI_CLAUDE_EFFORT"); val != "" {
		c.ClaudeEffort = val
	}
}

// Validate checks whether configuration values are within acceptable bounds.
func (c *Config) Validate() error {
	if c.DBPath == "" {
		return fmt.Errorf("database path must not be empty")
	}
	if c.OllamaHost == "" {
		return fmt.Errorf("ollama host must not be empty")
	}
	if c.Model == "" {
		return fmt.Errorf("model name must not be empty")
	}
	if c.GraphDepth < 1 {
		return fmt.Errorf("graph depth must be at least 1")
	}
	if c.MaxContextTokens < 100 {
		return fmt.Errorf("max context tokens must be at least 100")
	}
	if c.TimeoutSeconds < 1 {
		return fmt.Errorf("timeout must be at least 1 second")
	}
	if c.EnableVectors && c.EmbeddingModel == "" {
		return fmt.Errorf("embedding model must not be empty when vectors are enabled")
	}
	if c.CloudMaxContextTokens < 100 || c.CloudMaxTokens < 1 || c.CloudTimeoutSeconds < 1 {
		return fmt.Errorf("cloud budgets must be positive (context >= 100 tokens)")
	}
	for model, effort := range c.ClaudeEffortByModel {
		if !validEffort(effort) {
			return fmt.Errorf("invalid claude effort %q for model %s", effort, model)
		}
	}
	if !validEffort(c.ClaudeEffort) {
		return fmt.Errorf("invalid claude effort %q (low, medium, high, xhigh, max)", c.ClaudeEffort)
	}
	for model, price := range c.Pricing {
		if price.Input < 0 || price.Output < 0 {
			return fmt.Errorf("pricing for model %s must not be negative", model)
		}
		if price.Currency != "" && len(price.Currency) != 3 {
			return fmt.Errorf("pricing currency for model %s must be an ISO 4217 code like USD or EUR", model)
		}
	}
	if c.Retriever != RetrieverHybrid && c.Retriever != RetrieverClassic {
		return fmt.Errorf("retriever must be %q or %q, got %q", RetrieverHybrid, RetrieverClassic, c.Retriever)
	}
	return nil
}

// PromptsPath returns the prompt collection file: PromptsFile, or ~/.config/md-indexer/prompts.yaml.
func (c *Config) PromptsPath() string {
	if c.PromptsFile != "" {
		return c.PromptsFile
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "md-indexer", "prompts.yaml")
}

// PriceFor returns the configured price of model; the currency defaults to USD.
func (c *Config) PriceFor(model string) (ModelPrice, bool) {
	price, ok := c.Pricing[model]
	if ok && price.Currency == "" {
		price.Currency = "USD"
	}
	return price, ok
}

// EffortFor returns the configured Claude effort for model.
func (c *Config) EffortFor(model string) string {
	if effort, ok := c.ClaudeEffortByModel[model]; ok {
		return effort
	}
	return c.ClaudeEffort
}

func validEffort(e string) bool {
	switch e {
	case "low", "medium", "high", "xhigh", "max":
		return true
	}
	return false
}

// CloudTimeout returns the request timeout for cloud providers.
func (c *Config) CloudTimeout() time.Duration {
	return time.Duration(c.CloudTimeoutSeconds) * time.Second
}

// Timeout returns the LLM request timeout as a duration.
func (c *Config) Timeout() time.Duration {
	return time.Duration(c.TimeoutSeconds) * time.Second
}
