// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/md-indexer/internal/ai/assistant"
	"github.com/md-indexer/internal/ai/classifier"
	"github.com/md-indexer/internal/ai/config"
	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/conversation"
	"github.com/md-indexer/internal/ai/eval"
	"github.com/md-indexer/internal/ai/export"
	"github.com/md-indexer/internal/ai/feedback"
	"github.com/md-indexer/internal/ai/gaps"
	"github.com/md-indexer/internal/ai/hybrid"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/prompt"
	"github.com/md-indexer/internal/ai/provider"
	"github.com/md-indexer/internal/entities"
	"github.com/md-indexer/internal/vaultdb"
	_ "modernc.org/sqlite"
)

var (
	cfgFile      string
	providerID   string
	vaultDir     string
	retrieveOnly bool
	streamOutput bool
	modeID       string
	scopePaths   []string
	scopeTags    []string
	outFile      string
	outInVault   bool
	gapsLimit    int
	gapsWithLLM  bool
	cfg          = config.DefaultConfig()
	rootCmd      = &cobra.Command{
		Use:   "md-ai",
		Short: "Grounded local AI assistant over Markdown knowledge bases",
		Long: `md-ai is a local, grounded AI retrieval-augmented generation (RAG) assistant
that queries Markdown notes indexed by md-indexer (SQLite) using local LLMs (Ollama).`,
	}
)

// Flags of the eval command.
var (
	evalModels, evalModes, evalOut, evalBaseline string
	evalRetrievalOnly                            bool
	evalMaxDrop                                  float64
)

func init() {
	_ = cfg.LoadDefaultFiles()
	cfg.LoadFromEnv()

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "Path to YAML configuration file (defaults to ~/.config/md-indexer/ai.yaml and ./md-ai.yaml)")
	rootCmd.PersistentFlags().StringVar(&cfg.DBPath, "db", cfg.DBPath, "Path to SQLite knowledge database (default: index database of --vault)")
	rootCmd.PersistentFlags().StringVar(&vaultDir, "vault", ".", "Vault whose index database is used when no database path is configured")
	rootCmd.PersistentFlags().StringVar(&cfg.OllamaHost, "ollama-host", cfg.OllamaHost, "Ollama API host URL")
	rootCmd.PersistentFlags().StringVarP(&cfg.Model, "model", "m", cfg.Model, "LLM model name")
	rootCmd.PersistentFlags().StringVar(&providerID, "provider", config.ProviderOllama, "Provider of --model: ollama, ollama-cloud, openrouter, nvidia, claude or gemini (cloud providers need a key in the .env)")
	rootCmd.PersistentFlags().StringVar(&cfg.EnvFile, "env-file", cfg.EnvFile, "Path to md_indexer's .env with cloud provider keys (default: MD_AI_ENV_FILE or ~/.config/md-indexer/.env)")
	rootCmd.PersistentFlags().Float64Var(&cfg.Temperature, "temperature", cfg.Temperature, "Generation temperature")
	rootCmd.PersistentFlags().IntVar(&cfg.MaxTokens, "max-tokens", cfg.MaxTokens, "Max generated tokens")
	rootCmd.PersistentFlags().IntVar(&cfg.MaxContextTokens, "max-context-tokens", cfg.MaxContextTokens, "Max context token budget")
	rootCmd.PersistentFlags().IntVar(&cfg.GraphDepth, "graph-depth", cfg.GraphDepth, "BFS graph traversal depth")
	rootCmd.PersistentFlags().StringVar(&cfg.Retriever, "retriever", cfg.Retriever, "Retrieval implementation: hybrid or classic")
	rootCmd.PersistentFlags().BoolVar(&cfg.EnableVectors, "vectors", cfg.EnableVectors, "Use section embeddings for retrieval (hybrid retriever)")
	rootCmd.PersistentFlags().StringVar(&cfg.EmbeddingModel, "embedding-model", cfg.EmbeddingModel, "Ollama embedding model; must match the indexer's -embed-model")
	rootCmd.PersistentFlags().IntVar(&cfg.TimeoutSeconds, "timeout", cfg.TimeoutSeconds, "LLM request timeout in seconds")
	rootCmd.PersistentFlags().BoolVar(&cfg.JSONOutput, "json", cfg.JSONOutput, "Output response in JSON format")
	rootCmd.PersistentFlags().BoolVar(&streamOutput, "stream", false, "Stream generated tokens incrementally in text mode")
	rootCmd.PersistentFlags().StringVar(&modeID, "mode", "", "Mode preset of the prompt collection to answer with (see 'md-ai prompts')")
	rootCmd.PersistentFlags().StringSliceVar(&scopePaths, "scope-path", nil, "Only use documents below these vault folders or matching these globs (*, ?, **; repeatable or comma-separated)")
	rootCmd.PersistentFlags().StringSliceVar(&scopeTags, "scope-tag", nil, "Only use documents with one of these tags (repeatable or comma-separated)")
	rootCmd.PersistentFlags().StringVar(&cfg.PromptsFile, "prompts-file", cfg.PromptsFile, "Prompt collection with modes and question templates (default: ~/.config/md-indexer/prompts.yaml)")

	askCmd.Flags().StringVar(&outFile, "out", "", "Also write the answer with question, sources and metadata as Markdown to this file")
	askCmd.Flags().BoolVar(&outInVault, "out-in-vault", false, "Allow --out inside the vault (the file is then indexed as a vault document)")
	askCmd.Flags().BoolVar(&retrieveOnly, "retrieve-only", false, "Execute query planning, retrieval, and context budgeting without calling the LLM")
	askCmd.MarkFlagsMutuallyExclusive("out", "retrieve-only")

	rootCmd.AddCommand(askCmd)
	rootCmd.AddCommand(chatCmd)
	rootCmd.AddCommand(gapsCmd)
	gapsCmd.AddCommand(gapsReportCmd)
	gapsReportCmd.Flags().IntVar(&gapsLimit, "limit", 50, "Findings listed per category (0 = all)")
	gapsReportCmd.Flags().BoolVar(&gapsWithLLM, "with-llm", false, "Also ask the model which aspects the largest folders may lack (sends the titles of their notes)")
	rootCmd.AddCommand(feedbackCmd)
	feedbackCmd.AddCommand(feedbackListCmd, feedbackDeleteCmd, feedbackExportCmd)
	rootCmd.AddCommand(promptsCmd)
	rootCmd.AddCommand(evalCmd)
	evalCmd.Flags().StringVar(&evalModels, "models", "", "Comma-separated models to compare (name, or provider/name for cloud models); default: --model")
	evalCmd.Flags().StringVar(&evalModes, "modes", "", "Comma-separated mode presets to compare; 'none' answers without a mode")
	evalCmd.Flags().BoolVar(&evalRetrievalOnly, "retrieval-only", false, "Measure retrieval only, without calling an LLM")
	evalCmd.Flags().StringVar(&evalOut, "out", "", "Write the JSON report to this file")
	evalCmd.Flags().StringVar(&evalBaseline, "baseline", "", "Compare with an earlier JSON report and fail on regressions")
	evalCmd.Flags().Float64Var(&evalMaxDrop, "max-drop", 0.05, "Largest allowed drop of a metric against the baseline (0.05 = 5 points)")
	rootCmd.AddCommand(versionCmd)
}

func initAssistant() (*assistant.Assistant, *sql.DB, error) {
	if cfgFile != "" {
		if err := cfg.LoadFromFile(cfgFile); err != nil {
			return nil, nil, fmt.Errorf("failed to load config %s: %w", cfgFile, err)
		}
	}
	if cfg.DBPath == "" {
		dataDir, err := vaultdb.UserDataDir()
		if err != nil {
			return nil, nil, err
		}
		if cfg.DBPath, err = vaultdb.ForReader(vaultDir, dataDir); err != nil {
			return nil, nil, err
		}
	}
	if err := cfg.Validate(); err != nil {
		return nil, nil, fmt.Errorf("invalid configuration: %w", err)
	}

	// Connect strictly read-only to SQLite
	db, err := sql.Open("sqlite", vaultdb.ReadOnlyDSN(cfg.DBPath))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open database: %w", err)
	}
	// sql.Open does not touch the file; a first read reports a missing or unreadable index right away.
	var tables int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&tables); err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("cannot read index %s (missing, or a read-only folder): %w", cfg.DBPath, err)
	}

	clf := classifier.NewRuleClassifier()
	ret := assistant.NewRetriever(db, cfg)
	cb := contextbuilder.NewContextBuilder(cfg.MaxContextTokens)
	prov := provider.NewOllamaProvider(cfg.OllamaHost, &http.Client{Timeout: cfg.Timeout()})

	asst := assistant.NewAssistant(cfg, clf, ret, cb, prov).WithSourceLookup(assistant.NewSourceLookup(db))
	envFile, err := config.LoadEnvFile(cfg.EnvFile)
	if err != nil {
		return nil, nil, err
	}
	if envFile.Insecure {
		fmt.Fprintf(os.Stderr, "Warning: %s is readable by other users; restrict it with chmod 600\n", envFile.Path)
	}
	registry := provider.NewRegistry(prov, envFile.Providers(), cfg.CloudTimeout(), cfg.EffortFor)
	asst.WithModels(registry, contextbuilder.NewContextBuilder(cfg.CloudMaxContextTokens))
	ref := model.ModelRef{Provider: providerID, Name: cfg.Model}
	_, locality, err := registry.Resolve(ref)
	if err != nil {
		return nil, nil, err
	}
	if locality == model.LocalityCloud {
		fmt.Fprintf(os.Stderr, "Note: %s (%s) is a cloud model; excerpts of your notes are sent to that provider.\n", cfg.Model, providerID)
	}
	asst.WithDefaultModel(ref)
	asst.WithPrompts(cfg.PromptsPath())
	if modeID != "" {
		presets, err := asst.Presets()
		if err != nil {
			return nil, nil, err
		}
		if _, ok := presets.Mode(modeID); !ok {
			return nil, nil, fmt.Errorf("unknown mode %q; list the available modes with 'md-ai prompts'", modeID)
		}
		asst.WithDefaultMode(modeID)
	}
	if len(scopePaths) > 0 || len(scopeTags) > 0 {
		s := &model.Scope{Paths: scopePaths, Tags: scopeTags}
		if err := assistant.ValidateScope(s); err != nil {
			return nil, nil, err
		}
		asst.WithDefaultScope(s)
	}
	return asst, db, nil
}

var askCmd = &cobra.Command{
	Use:   "ask <question>",
	Short: "Ask a grounded single-shot question against the knowledge base",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		question := strings.Join(args, " ")
		asst, db, err := initAssistant()
		if err != nil {
			return err
		}
		defer db.Close()

		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		if outFile != "" {
			if err := checkOutFile(outFile); err != nil {
				return err
			}
		}

		if retrieveOnly {
			ans, err := asst.RetrieveOnly(ctx, question)
			if err != nil {
				return fmt.Errorf("error retrieving context: %w", err)
			}
			if cfg.JSONOutput {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(ans)
			}
			printFormattedAnswer(ans)
			return nil
		}

		if streamOutput && !cfg.JSONOutput {
			ans, err := runStreamingAsk(ctx, asst, question, nil)
			if err != nil {
				return fmt.Errorf("error generating answer: %w", err)
			}
			printSourcesAndGaps(ans)
			return writeOutFile(ans)
		}

		ans, err := asst.Ask(ctx, question, nil)
		if err != nil {
			return fmt.Errorf("error generating answer: %w", err)
		}

		if cfg.JSONOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(ans); err != nil {
				return err
			}
		} else {
			printFormattedAnswer(ans)
		}
		return writeOutFile(ans)
	},
}

// exportVault returns the absolute vault directory when --vault names an indexed vault, else "".
func exportVault() string {
	abs, err := filepath.Abs(vaultDir)
	if err != nil {
		return ""
	}
	if info, err := os.Stat(filepath.Join(abs, vaultdb.DirName)); err != nil || !info.IsDir() {
		return ""
	}
	return abs
}

// checkOutFile rejects --out targets inside the vault unless --out-in-vault is set: md-indexer would
// index the exported answer as a vault document. Existing files in the vault are never overwritten.
func checkOutFile(path string) error {
	vault := exportVault()
	if vault == "" {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	vaultInfo, err := os.Stat(vault)
	if err != nil {
		return err
	}
	dir := filepath.Dir(abs)
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	// Compare folders by identity, so symlinks and case-insensitive file systems are covered.
	for {
		if info, err := os.Stat(dir); err == nil && os.SameFile(info, vaultInfo) {
			if _, err := os.Lstat(abs); err == nil {
				return fmt.Errorf("--out %s already exists in the vault %s and is not overwritten", path, vault)
			}
			if outInVault {
				return nil
			}
			return fmt.Errorf("--out %s is inside the vault %s and would be indexed as a vault document; choose another path or add --out-in-vault", path, vault)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}

// writeOutFile writes the answer as Markdown to --out, if given.
func writeOutFile(ans *model.Answer) error {
	if outFile == "" || ans == nil {
		return nil
	}
	md := export.Markdown(ans, export.Meta{Date: time.Now(), Vault: exportVault(), Mode: modeID})
	if err := os.WriteFile(outFile, []byte(md), 0o644); err != nil {
		return fmt.Errorf("write --out: %w", err)
	}
	fmt.Fprintf(os.Stderr, "Answer written to %s\n", outFile)
	return nil
}

var chatCmd = &cobra.Command{
	Use:   "chat",
	Short: "Start an interactive conversation session with your knowledge base",
	RunE: func(cmd *cobra.Command, args []string) error {
		asst, db, err := initAssistant()
		if err != nil {
			return err
		}
		defer db.Close()

		session := conversation.NewSession()
		reader := bufio.NewReader(os.Stdin)

		fmt.Printf("=== md-ai Interactive Chat ===\n")
		fmt.Printf("Model: %s | Database: %s\n", cfg.Model, cfg.DBPath)
		fmt.Println("Type 'exit', 'quit', or press Ctrl+C to stop.")
		fmt.Println()

		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}

		for {
			fmt.Print("You > ")
			line, err := reader.ReadString('\n')
			if err != nil {
				break
			}
			query := strings.TrimSpace(line)
			if query == "" {
				continue
			}
			if query == "exit" || query == "quit" {
				fmt.Println("Goodbye!")
				break
			}

			if streamOutput && !cfg.JSONOutput {
				fmt.Println()
				ans, err := runStreamingAsk(ctx, asst, query, session)
				if err != nil {
					fmt.Printf("[Error] %v\n\n", err)
					continue
				}
				printSourcesAndGaps(ans)
				fmt.Println()
				continue
			}

			ans, err := asst.Ask(ctx, query, session)
			if err != nil {
				fmt.Printf("[Error] %v\n\n", err)
				continue
			}

			fmt.Println()
			printFormattedAnswer(ans)
			fmt.Println()
		}
		return nil
	},
}

var evalCmd = &cobra.Command{
	Use:   "eval <cases.yaml>",
	Short: "Run reference questions and measure retrieval, citations, facts and gap handling",
	Long: `Runs every case of an evaluation file (see docs/eval.example.yaml) for each model and mode and
prints a summary table; --out writes the full JSON report, --baseline fails on regressions.
The index is opened read-only; nothing is written into the vault.`,
	Args: cobra.ExactArgs(1),
	// A failed baseline comparison is a result, not a usage error.
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		suite, err := eval.LoadSuite(args[0])
		if err != nil {
			return err
		}
		asst, db, err := initAssistant()
		if err != nil {
			return err
		}
		defer db.Close()

		targets := evalTargets(splitList(evalModels), splitList(evalModes))
		report := eval.Run(cmd.Context(), asst, suite, args[0], targets, evalRetrievalOnly)

		if cfg.JSONOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(report); err != nil {
				return err
			}
		} else {
			fmt.Print(eval.FormatTable(report))
			for _, run := range report.Runs {
				for _, c := range run.Cases {
					switch {
					case c.Error != "":
						fmt.Printf("  %s / %s: error: %s\n", run.Label, c.ID, c.Error)
					case len(c.MissingFacts) > 0:
						fmt.Printf("  %s / %s: missing facts: %s\n", run.Label, c.ID, strings.Join(c.MissingFacts, ", "))
					}
				}
			}
		}
		if evalOut != "" {
			data, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(evalOut, data, 0o644); err != nil {
				return fmt.Errorf("write report: %w", err)
			}
		}
		if evalBaseline != "" {
			data, err := os.ReadFile(evalBaseline)
			if err != nil {
				return fmt.Errorf("read baseline: %w", err)
			}
			var base eval.Report
			if err := json.Unmarshal(data, &base); err != nil {
				return fmt.Errorf("parse baseline: %w", err)
			}
			if regs := eval.Compare(&base, report, evalMaxDrop); len(regs) > 0 {
				for _, r := range regs {
					fmt.Fprintf(os.Stderr, "Regression: %s %s %.0f%% -> %.0f%%\n", r.Label, r.Metric, r.Baseline*100, r.Current*100)
				}
				return fmt.Errorf("%d metric(s) dropped by more than %.0f points against %s", len(regs), evalMaxDrop*100, evalBaseline)
			}
		}
		return nil
	},
}

// evalTargets builds the model × mode matrix. A model is "name" (local Ollama, e.g.
// "moophlo/Qwen3-Coder…") or "provider/name" for a known provider ID.
func evalTargets(models, modes []string) []eval.Target {
	if len(models) == 0 {
		models = []string{""}
	}
	if len(modes) == 0 {
		modes = []string{""}
	}
	providers := map[string]bool{config.ProviderOllama: true, config.ProviderOllamaCloud: true, config.ProviderOpenRouter: true,
		config.ProviderNVIDIA: true, config.ProviderClaude: true, config.ProviderGemini: true}
	var targets []eval.Target
	for _, m := range models {
		var ref *model.ModelRef
		if m != "" {
			ref = &model.ModelRef{Provider: config.ProviderOllama, Name: m}
			if p, name, ok := strings.Cut(m, "/"); ok && providers[p] {
				ref = &model.ModelRef{Provider: p, Name: name}
			}
		}
		for _, mode := range modes {
			if mode == "none" {
				mode = ""
			}
			targets = append(targets, eval.Target{Model: ref, Mode: mode})
		}
	}
	return targets
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

var promptsCmd = &cobra.Command{
	Use:   "prompts",
	Short: "List the modes and question templates of the prompt collection",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := cfg.PromptsPath()
		presets, err := prompt.LoadPresets(path)
		if err != nil {
			return err
		}
		if cfg.JSONOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(presets)
		}
		fmt.Printf("Prompt collection: %s\n", path)
		if len(presets.Presets) == 0 {
			fmt.Println("No presets (see prompts.example.yaml).")
		}
		for _, p := range presets.Presets {
			fmt.Printf("- %-24s %-8s %s\n", p.ID, p.Kind, p.Label)
			if p.Kind == prompt.KindTemplate {
				fmt.Printf("  %s\n", p.Template)
			}
		}
		for _, e := range presets.Errors {
			fmt.Fprintf(os.Stderr, "Warning: %s\n", e)
		}
		return nil
	},
}

var gapsCmd = &cobra.Command{
	Use:   "gaps",
	Short: "Audit the indexed knowledge base for entity documentation gaps",
	RunE: func(cmd *cobra.Command, args []string) error {
		_, db, err := initAssistant()
		if err != nil {
			return err
		}
		defer db.Close()

		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}

		gapsList, err := hybrid.AuditEntityGaps(ctx, db)
		if err != nil {
			return fmt.Errorf("failed to audit entity gaps: %w", err)
		}

		if cfg.JSONOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(gapsList)
		}

		if len(gapsList) == 0 {
			fmt.Println("No entity documentation gaps detected.")
			return nil
		}
		fmt.Printf("Detected %d entity documentation gap(s):\n", len(gapsList))
		for _, g := range gapsList {
			fmt.Printf("- [%s] %s\n", g.Entity, g.Reason)
		}
		return nil
	},
}

// maxGapTopics limits the model calls of `gaps report --with-llm`.
const maxGapTopics = 10

var gapsReportCmd = &cobra.Command{
	Use:   "report",
	Short: "Report missing documents, broken links, orphans, undecided ADRs and missing embeddings of the vault",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		asst, db, err := initAssistant()
		if err != nil {
			return err
		}
		defer db.Close()
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		embeddingModel := ""
		if cfg.EnableVectors {
			embeddingModel = cfg.EmbeddingModel
		}
		report, err := gaps.BuildReport(ctx, db, embeddingModel, gapsLimit)
		if err != nil {
			return err
		}
		if gapsWithLLM {
			topics, err := gaps.Topics(ctx, db, maxGapTopics)
			if err != nil {
				return err
			}
			var suggestions []gaps.Finding
			for _, t := range topics {
				aspects, err := asst.SuggestGaps(ctx, t.Name, t.Titles)
				if err != nil {
					return err
				}
				for _, aspect := range aspects {
					suggestions = append(suggestions, gaps.Finding{Name: t.Name, Note: aspect})
				}
			}
			report.AddSuggestions(suggestions)
		}
		if cfg.JSONOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(report)
		}
		fmt.Print(report.Markdown())
		return nil
	},
}

var feedbackCmd = &cobra.Command{
	Use:   "feedback",
	Short: "List, delete or export the ratings of AI answers",
	Long: `Ratings given in the desktop app are stored in the user data directory, one file per vault (--vault or
--db). They are never sent anywhere.`,
}

// openFeedback needs no index, so ratings stay accessible after it was deleted.
func openFeedback() (*feedback.Store, []feedback.Entry, error) {
	if cfgFile != "" {
		if err := cfg.LoadFromFile(cfgFile); err != nil {
			return nil, nil, fmt.Errorf("failed to load config %s: %w", cfgFile, err)
		}
	}
	store, err := feedback.Open(vaultDir, cfg.DBPath)
	if err != nil {
		return nil, nil, err
	}
	entries, err := store.List()
	return store, entries, err
}

var feedbackListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the rated answers of the vault",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		_, entries, err := openFeedback()
		if err != nil {
			return err
		}
		if cfg.JSONOutput {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(entries)
		}
		for _, e := range entries {
			fmt.Printf("%s  %s  %-4s  %s", e.ID, e.Time.Local().Format("2006-01-02 15:04"), e.Rating, strings.Join(strings.Fields(e.Question), " "))
			if e.Comment != "" {
				fmt.Printf("  (%s)", strings.Join(strings.Fields(e.Comment), " "))
			}
			fmt.Println()
		}
		return nil
	},
}

var feedbackDeleteCmd = &cobra.Command{
	Use:   "delete <id>...",
	Short: "Delete rated answers",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, _, err := openFeedback()
		if err != nil {
			return err
		}
		return store.Delete(args...)
	},
}

var feedbackExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Print the rated answers as cases for 'md-ai eval', for manual review",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		_, entries, err := openFeedback()
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			return fmt.Errorf("no rated answers for this vault")
		}
		text, err := feedback.ExportCases(entries)
		if err != nil {
			return err
		}
		fmt.Print(text)
		return nil
	},
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print md-ai version",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("md-ai v0.8.1 (grounded RAG assistant)")
	},
}

func runStreamingAsk(ctx context.Context, asst *assistant.Assistant, question string, session *conversation.Session) (*model.Answer, error) {
	ans, err := asst.AskStream(
		ctx,
		question,
		session,
		func(plan *model.RetrievalPlanInfo, blocks int) {
			if plan != nil {
				fmt.Printf("[Plan: %s | Context blocks: %d%s]\n\n", plan.QueryType, blocks, scopeSuffix(plan))
			}
		},
		func(token string) {
			fmt.Print(token)
		},
		func() {
			fmt.Print("\n\n[The text above was model reasoning and is not part of the answer.]\n\n")
		},
	)
	if err != nil {
		return nil, err
	}
	fmt.Println()
	return ans, nil
}

func printFormattedAnswer(ans *model.Answer) {
	fmt.Printf("%s\n", ans.Answer)
	printSourcesAndGaps(ans)
	if s := scopeSuffix(ans.Plan); s != "" {
		fmt.Printf("\n%s\n", strings.TrimPrefix(s, " | "))
	}
}

// scopeSuffix renders the active retrieval scope of a plan, e.g. " | Scope: docs/adr/** #security (12 documents)".
func scopeSuffix(plan *model.RetrievalPlanInfo) string {
	if plan == nil || len(plan.Scope) == 0 {
		return ""
	}
	var parts []string
	for _, sc := range plan.Scope {
		var items []string
		items = append(items, sc.Paths...)
		for _, t := range sc.Tags {
			items = append(items, "#"+t)
		}
		parts = append(parts, strings.Join(items, " "))
	}
	line := " | Scope: " + strings.Join(parts, " AND ")
	if plan.ScopeDocuments != nil {
		line += fmt.Sprintf(" (%d documents)", *plan.ScopeDocuments)
	}
	return line
}

// sourceSuffix renders the original source of a cited document as " (name)"; missing files are marked.
func sourceSuffix(src *entities.DocumentSource) string {
	if src == nil {
		return ""
	}
	if !src.Exists {
		return fmt.Sprintf(" (%s, not found)", src.Name)
	}
	return fmt.Sprintf(" (%s)", src.Name)
}

// usageLine renders token counts, context budget use and the estimated cost of an answer.
func usageLine(u *model.Usage) string {
	if u == nil {
		return ""
	}
	approx := ""
	if u.Estimated {
		approx = "~"
	}
	line := fmt.Sprintf("Usage: %s%d -> %s%d tokens", approx, u.PromptTokens, approx, u.OutputTokens)
	if u.ContextBudget > 0 {
		line += fmt.Sprintf(" | context %d%% of %d", u.ContextTokens*100/u.ContextBudget, u.ContextBudget)
	}
	if u.ContextTruncated {
		line += fmt.Sprintf(" (truncated, %d blocks left out)", u.DroppedBlocks)
	}
	if c := u.EstimatedCost; c != nil {
		line += fmt.Sprintf(" | ~%.4f %s", c.Amount, c.Currency)
	}
	return line
}

// statusSuffix marks sources that are not fully backed by a citation of the model.
func statusSuffix(status model.CitationStatus) string {
	switch status {
	case model.CitationPathOnly:
		return " [cited section not in context]"
	case model.CitationContext:
		return " [context, not cited]"
	}
	return ""
}

func printSourcesAndGaps(ans *model.Answer) {
	if len(ans.Sources) > 0 {
		fmt.Printf("\nSources:\n")
		for _, s := range ans.Sources {
			sec := ""
			if s.Section != "" {
				sec = "#" + s.Section
			}
			fmt.Printf("- %s%s%s%s\n", s.Path, sec, sourceSuffix(s.Source), statusSuffix(s.Status))
			if s.Snippet != "" {
				fmt.Printf("  %s\n", s.Snippet)
			}
		}
	}

	if chk := ans.CitationCheck; chk != nil && len(chk.Unverified) > 0 {
		fmt.Printf("\nWarning: %d citation(s) not found in the retrieved context (removed from sources):\n", len(chk.Unverified))
		for _, c := range chk.Unverified {
			sec := ""
			if c.Section != "" {
				sec = "#" + c.Section
			}
			fmt.Printf("- %s%s\n", c.Path, sec)
		}
	}

	if line := usageLine(ans.Usage); line != "" {
		fmt.Printf("\n%s\n", line)
	}

	if len(ans.Gaps) > 0 {
		fmt.Printf("\nKnowledge Gaps:\n")
		for _, g := range ans.Gaps {
			if g.Entity != "" && g.Entity != "general" {
				fmt.Printf("- [%s] %s\n", g.Entity, g.Reason)
			} else {
				fmt.Printf("- %s\n", g.Reason)
			}
		}
	}
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
