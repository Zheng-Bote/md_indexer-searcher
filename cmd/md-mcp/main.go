// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"github.com/md-indexer/internal/ai/assistant"
	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/provider"
	mcpserver "github.com/md-indexer/internal/mcp"
	"github.com/md-indexer/internal/netaddr"
	"github.com/md-indexer/internal/repository"
	"github.com/md-indexer/internal/search"
	"github.com/md-indexer/internal/vaultdb"
)

const version = "0.8.1"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "md-mcp: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	logger := zerolog.New(zerolog.ConsoleWriter{Out: stderr, TimeFormat: time.RFC3339}).With().Timestamp().Logger()

	aiCfg := config.DefaultConfig()
	if err := aiCfg.LoadDefaultFiles(); err != nil {
		logger.Warn().Err(err).Msg("Failed to load default AI config")
	}
	aiCfg.LoadFromEnv()

	fs := flag.NewFlagSet("md-mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)

	vaultDir := fs.String("vault", ".", "Vault whose index database is used when --db is not set")
	dbPath := fs.String("db", aiCfg.DBPath, "Path to SQLite index database (default: index database of --vault)")
	cfgFile := fs.String("config", "", "Optional path to YAML configuration file (defaults to ~/.config/md-indexer/ai.yaml and ./md-ai.yaml)")
	ollamaHost := fs.String("ollama-host", aiCfg.OllamaHost, "Ollama API host URL")
	modelName := fs.String("model", aiCfg.Model, "Default local LLM model name for vault_ask")
	retrieverMode := fs.String("retriever", aiCfg.Retriever, "Retrieval implementation: hybrid or classic")
	enableVectors := fs.Bool("vectors", aiCfg.EnableVectors, "Use section embeddings for hybrid retrieval")
	embeddingModel := fs.String("embedding-model", aiCfg.EmbeddingModel, "Ollama embedding model; must match the indexer's -embed-model")
	maxContextTokens := fs.Int("max-context-tokens", aiCfg.MaxContextTokens, "Max context token budget for local LLM")
	timeoutSec := fs.Int("timeout", aiCfg.TimeoutSeconds, "LLM/embedding request timeout in seconds")
	envFile := fs.String("env-file", aiCfg.EnvFile, "Path to md_indexer's .env with cloud provider keys")
	promptsFile := fs.String("prompts-file", aiCfg.PromptsFile, "Path to prompt collection YAML (default: ~/.config/md-indexer/prompts.yaml)")
	maxDocChars := fs.Int("max-doc-chars", 24000, "Default max characters returned by vault_document")
	httpMode := fs.Bool("http", false, "Serve MCP over Streamable HTTP instead of Stdio")
	host := fs.String("host", "127.0.0.1", "HTTP bind address for --http; non-loopback logs a warning (no authentication)")
	port := fs.String("port", "8082", "HTTP listen port for --http")
	showVersion := fs.Bool("version", false, "Print md-mcp version and exit")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *showVersion {
		_, err := fmt.Fprintf(stdout, "md-mcp v%s (Model Context Protocol JSON-RPC 2.0 server)\n", version)
		return err
	}

	if *cfgFile != "" {
		if err := aiCfg.LoadFromFile(*cfgFile); err != nil {
			return fmt.Errorf("load config %s: %w", *cfgFile, err)
		}
	}

	explicit := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	applyFlagOverrides(aiCfg, explicit, *dbPath, *ollamaHost, *modelName, *retrieverMode, *enableVectors, *embeddingModel, *maxContextTokens, *timeoutSec, *envFile, *promptsFile)

	resolvedDB, err := resolveIndexPath(aiCfg.DBPath, *vaultDir)
	if err != nil {
		return err
	}
	aiCfg.DBPath = resolvedDB

	if err := aiCfg.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	repo, err := repository.NewReadOnlySQLiteRepository(aiCfg.DBPath)
	if err != nil {
		return fmt.Errorf("open read-only index: %w", err)
	}
	defer func() { _ = repo.Close() }()

	searchEngine := search.NewSearchEngine(repo)
	asst, err := buildAssistant(aiCfg, repo, logger)
	if err != nil {
		return err
	}

	embedModel := ""
	if aiCfg.EnableVectors {
		embedModel = aiCfg.EmbeddingModel
	}
	srv := mcpserver.NewServer(searchEngine, asst, mcpserver.Config{
		Version:        version,
		EmbeddingModel: embedModel,
		MaxDocChars:    *maxDocChars,
	})

	if *httpMode {
		return serveHTTP(ctx, srv, *host, *port, logger)
	}

	logger.Info().
		Str("transport", "stdio").
		Str("db", aiCfg.DBPath).
		Str("embedding_model", embedModel).
		Msg("Starting md-mcp server")
	return srv.RunStdio(ctx)
}

func applyFlagOverrides(
	aiCfg *config.Config,
	explicit map[string]bool,
	dbPath, ollamaHost, modelName, retrieverMode string,
	enableVectors bool,
	embeddingModel string,
	maxContextTokens, timeoutSec int,
	envFile, promptsFile string,
) {
	if explicit["db"] {
		aiCfg.DBPath = dbPath
	}
	if explicit["ollama-host"] {
		aiCfg.OllamaHost = ollamaHost
	}
	if explicit["model"] {
		aiCfg.Model = modelName
	}
	if explicit["retriever"] {
		aiCfg.Retriever = retrieverMode
	}
	if explicit["vectors"] {
		aiCfg.EnableVectors = enableVectors
	}
	if explicit["embedding-model"] {
		aiCfg.EmbeddingModel = embeddingModel
	}
	if explicit["max-context-tokens"] {
		aiCfg.MaxContextTokens = maxContextTokens
		aiCfg.MaxContextTokensConfigured = true
	}
	if explicit["timeout"] {
		aiCfg.TimeoutSeconds = timeoutSec
	}
	if explicit["env-file"] {
		aiCfg.EnvFile = envFile
	}
	if explicit["prompts-file"] {
		aiCfg.PromptsFile = promptsFile
	}
}

func resolveIndexPath(dbPath, vaultDir string) (string, error) {
	if dbPath != "" {
		return dbPath, nil
	}
	dataDir, err := vaultdb.UserDataDir()
	if err != nil {
		return "", err
	}
	return vaultdb.ForReader(vaultDir, dataDir)
}

func buildAssistant(aiCfg *config.Config, repo *repository.SQLiteRepository, logger zerolog.Logger) (*assistant.Assistant, error) {
	clf := classifier.NewRuleClassifier()
	ret := assistant.NewRetriever(repo.GetDB(), aiCfg)
	cb := contextbuilder.NewContextBuilder(aiCfg.MaxContextTokens)
	ollamaProv := provider.NewOllamaProvider(aiCfg.OllamaHost, &http.Client{Timeout: aiCfg.Timeout()})

	envData, err := config.LoadEnvFile(aiCfg.EnvFile)
	if err != nil {
		return nil, fmt.Errorf("load cloud provider env: %w", err)
	}
	if envData.Insecure {
		logger.Warn().Str("file", envData.Path).Msg("Env file is readable by other users; restrict with chmod 600")
	}
	registry := provider.NewRegistry(ollamaProv, envData.Providers(), aiCfg.CloudTimeout(), aiCfg.EffortFor)

	asst := assistant.NewAssistant(aiCfg, clf, ret, cb, ollamaProv).
		WithModels(registry, contextbuilder.NewContextBuilder(aiCfg.CloudMaxContextTokens)).
		WithSourceLookup(assistant.NewSourceLookup(repo.GetDB())).
		WithPrompts(aiCfg.PromptsPath())
	return asst, nil
}

func serveHTTP(ctx context.Context, srv *mcpserver.Server, host, port string, logger zerolog.Logger) error {
	addr, exposed := netaddr.Listen(host, port)
	if exposed {
		logger.Warn().Str("addr", addr).Msg("Listening on a non-loopback address: reachable from the network without authentication")
	}
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.HTTPHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info().Str("transport", "streamable-http").Str("addr", addr).Str("endpoint", "/mcp").Msg("Starting md-mcp HTTP server")
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info().Msg("Shutting down md-mcp HTTP server...")
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutCtx)
	}
}
