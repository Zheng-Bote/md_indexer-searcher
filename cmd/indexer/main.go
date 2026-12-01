// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"flag"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/md-indexer/internal/api"
	aiconfig "github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/config"
	"github.com/md-indexer/internal/embedding"
	"github.com/md-indexer/internal/netaddr"
	"github.com/md-indexer/internal/repository"
	"github.com/md-indexer/internal/service"
	"github.com/md-indexer/internal/vaultdb"
	"github.com/md-indexer/internal/watcher"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339})
	aiCfg := aiconfig.DefaultConfig()
	_ = aiCfg.LoadDefaultFiles()
	aiCfg.LoadFromEnv()

	dir := flag.String("dir", ".", "Directory to index")
	dbPath := flag.String("db", "", "Path to SQLite database (default: <dir>/.md_indexer/md_indexer.db, or the user data dir if the vault is not writable)")
	port := flag.String("port", "8080", "HTTP server port")
	host := flag.String("host", "127.0.0.1", "HTTP bind address; use 0.0.0.0 to listen on all interfaces (no authentication)")
	embedModel := flag.String("embed-model", "", "Ollama embedding model for vector retrieval, e.g. bge-m3 (empty disables embeddings)")
	ollamaHost := flag.String("ollama-host", aiCfg.OllamaHost, "Ollama API host URL for embeddings")
	force := flag.Bool("force", false, "Force re-parsing all Markdown files and purge skipped/deleted entries without dropping unchanged embeddings")
	migrateFrom := flag.String("migrate-from", "", "Legacy database to move to the resolved location once (with -wal/-shm), if that location has no database yet")
	flag.Parse()

	if *dbPath == "" {
		dataDir, err := vaultdb.UserDataDir()
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to determine user data directory")
		}
		path, fallback, err := vaultdb.ForWriter(*dir, dataDir)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to resolve database location")
		}
		if fallback {
			log.Warn().Str("db", path).Msg("Vault not writable, using fallback database")
		} else {
			log.Info().Str("db", path).Msg("Using vault-local database")
		}
		*dbPath = path
	}
	if *migrateFrom != "" {
		moved, err := vaultdb.MigrateLegacy(*migrateFrom, *dbPath)
		if err != nil {
			log.Fatal().Err(err).Str("from", *migrateFrom).Msg("Failed to migrate legacy database")
		}
		if moved {
			log.Info().Str("from", *migrateFrom).Str("db", *dbPath).Msg("Migrated legacy database")
		}
	}

	cfg := config.Config{
		Directory: *dir,
		DBPath:    *dbPath,
		Port:      *port,
	}

	repo, err := repository.NewSQLiteRepository(cfg.DBPath)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize repository")
	}
	defer repo.Close()

	start := time.Now()
	if err := repo.EnsureIndexes(context.Background()); err != nil {
		log.Fatal().Err(err).Msg("Failed to create indexes")
	}
	log.Info().Dur("took", time.Since(start)).Msg("Indexes ready")

	indexerService := service.NewIndexerService(repo, cfg.Directory).WithForce(*force)
	if *embedModel != "" {
		embedder := embedding.NewOllamaEmbedder(*ollamaHost, *embedModel, &http.Client{Timeout: 10 * time.Minute})
		indexerService.WithEmbeddings(service.NewEmbeddingService(repo, embedder))
		log.Info().Str("model", *embedModel).Msg("Section embeddings enabled")
	}

	log.Info().Msg("Starting full re-index...")
	if err := indexerService.IndexAll(context.Background()); err != nil {
		log.Fatal().Err(err).Msg("Failed to index directory")
	}

	fsWatcher, err := watcher.NewWatcher(cfg.Directory, indexerService)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize watcher")
	}
	defer fsWatcher.Close()
	go fsWatcher.Start()

	addr, exposed := netaddr.Listen(*host, cfg.Port)
	if exposed {
		log.Warn().Str("addr", addr).Msg("Listening on a non-loopback address: reachable from the network without authentication")
	}
	httpServer := &http.Server{
		Addr:    addr,
		Handler: api.NewServer().Handler(),
	}

	go func() {
		log.Info().Str("addr", addr).Msg("Starting HTTP server")
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("HTTP server failed")
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Info().Msg("Shutting down gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Fatal().Err(err).Msg("Server shutdown failed")
	}
}
