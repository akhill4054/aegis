package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"aegis/internal/config"
	"aegis/internal/embeddings"
	"aegis/internal/platform"
	"aegis/internal/platform/database"
	"aegis/internal/search"
	searchmodels "aegis/internal/search/models"
	searchrepo "aegis/internal/search/repository"
)

const (
	defaultTopK = 3

	modeSemantic = "semantic"
	modeKeyword  = "keyword"
	modeHybrid   = "hybrid"
	modeAll      = "all"
)

type searchResultOutput struct {
	DocumentID       int64          `json:"document_id"`
	DocumentCode     string         `json:"document_code"`
	DocumentMetadata map[string]any `json:"document_metadata"`
	ChunkID          int64          `json:"chunk_id"`
	ChunkIndex       int            `json:"chunk_index"`
	Title            string         `json:"title,omitempty"`
	PolicyCode       string         `json:"policy_code,omitempty"`
	Content          string         `json:"content"`
	Metadata         map[string]any `json:"metadata"`
	Distance         float64        `json:"distance"`
	KeywordScore     float64        `json:"keyword_score,omitempty"`
	RRFScore         float64        `json:"rrf_score,omitempty"`
}

type searchOutputLine struct {
	MinTermCoverage *float64                     `json:"min_term_coverage,omitempty"`
	TopK            int                          `json:"top_k"`
	EmbeddingCached bool                         `json:"embedding_cached,omitempty"`
	EmbeddingMS     float64                      `json:"embedding_ms"`
	RetrievalMS     map[int]float64              `json:"retrieval_ms"`
	SmallerResults  map[int][]searchResultOutput `json:"smaller_results,omitempty"`
	EmbeddingModel  string                       `json:"embedding_model,omitempty"`
	MaxDistance     float64                      `json:"max_distance"`
	ID              string                       `json:"id"`
	Mode            string                       `json:"mode,omitempty"`
	Question        string                       `json:"question"`
	SearchResult    []searchResultOutput         `json:"search_result"`
}

func main() {
	var (
		datasetPath  string
		rawK         string
		outputPath   string
		filterIDsRaw string
		cacheDir     string
		minCoverage  float64
		mode         string
	)

	flag.StringVar(&datasetPath, "dataset", "", "path to input evaluation JSONL dataset")
	flag.StringVar(&rawK, "top-k", strconv.Itoa(defaultTopK), "comma-separated positive retrieval cutoffs")
	flag.StringVar(&outputPath, "output", "", "optional output JSONL path (default: <eval_dir>/output/<dataset_name>; for -mode all, mode suffix is inserted before extension)")
	flag.StringVar(&filterIDsRaw, "filter-ids-raw", "", "comma-separated question IDs to evaluate")
	flag.StringVar(&mode, "mode", modeHybrid, "retrieval mode: semantic, keyword, hybrid, or all")
	flag.Float64Var(&minCoverage, "min-term-coverage", 0, "override minimum query coverage for keyword and hybrid")
	flag.StringVar(&cacheDir, "embedding-cache", "", "directory for cached query embeddings")
	flag.Parse()
	if !(minCoverage >= 0 && minCoverage <= 1) {
		slog.Error("min-term-coverage must be between 0 and 1")
		os.Exit(2)
	}

	cfg, err := config.LoadForEmbeddings()
	if err != nil {
		platform.SetupLogging(os.Getenv("LOG_LEVEL"), platform.UseJSONLogs(os.Getenv("APP_ENV")))
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}

	platform.SetupLogging(cfg.LogLevel, platform.UseJSONLogs(cfg.AppEnv))
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "min-term-coverage" {
			cfg.PolicyMinTermCoverage = minCoverage
		}
	})
	mode = strings.ToLower(strings.TrimSpace(mode))
	modes, err := resolveModes(mode)
	if err != nil {
		slog.Error("Invalid -mode flag", "mode", mode, "error", err)
		flag.Usage()
		os.Exit(2)
	}

	if strings.TrimSpace(datasetPath) == "" {
		slog.Error("Missing required -dataset flag")
		flag.Usage()
		os.Exit(2)
	}
	var cutoffs []int
	for _, raw := range strings.Split(rawK, ",") {
		k, err := strconv.Atoi(raw)
		if err != nil || k <= 0 {
			slog.Error("Expected comma-separated positive cutoffs", "top_k", rawK)
			os.Exit(2)
		}
		cutoffs = append(cutoffs, k)
	}
	slices.Sort(cutoffs)
	cutoffs = slices.Compact(cutoffs)

	if strings.TrimSpace(outputPath) == "" {
		outputPath, err = defaultOutputPath(datasetPath)
		if err != nil {
			slog.Error("Failed to resolve default output path", "error", err)
			os.Exit(1)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	filterIDs := parseFilterIDs(filterIDsRaw)
	if err := run(ctx, cfg, datasetPath, outputPath, cutoffs, filterIDs, modes, cacheDir); err != nil {
		slog.Error("Evaluation search script failed", "error", err)
		os.Exit(1)
	}
}

func resolveModes(mode string) ([]string, error) {
	switch mode {
	case modeSemantic, modeKeyword, modeHybrid:
		return []string{mode}, nil
	case modeAll:
		return []string{modeSemantic, modeKeyword, modeHybrid}, nil
	default:
		return nil, fmt.Errorf("unknown retrieval mode %q", mode)
	}
}

func run(
	ctx context.Context,
	cfg config.Config,
	datasetPath string,
	outputPath string,
	cutoffs []int,
	filterIDs map[string]struct{},
	modes []string,
	cacheDir string,
) error {
	items, invalidLines, err := loadDataset(datasetPath)
	if err != nil {
		return fmt.Errorf("load dataset %q: %w", datasetPath, err)
	}
	if filterIDs != nil {
		filtered := make([]datasetItem, 0, len(items))
		for _, item := range items {
			if _, ok := filterIDs[item.ID]; ok {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	if len(items) == 0 {
		return fmt.Errorf("no valid dataset questions found in %q (invalid lines: %d)", datasetPath, invalidLines)
	}

	topK := cutoffs[len(cutoffs)-1]
	multiMode := len(modes) > 1
	slog.Info("Starting evaluation retrieval search",
		"dataset", datasetPath,
		"output", outputPath,
		"modes", modes,
		"question_count", len(items),
		"invalid_lines", invalidLines,
		"top_k", topK,
	)

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	repo := searchrepo.NewKnowledgeRepository(pool, cfg.PolicyMinTermCoverage)
	needsEmbedding := slices.Contains(modes, modeSemantic) || slices.Contains(modes, modeHybrid)
	var embedder search.TextEmbedder
	if needsEmbedding && cacheDir != "" {
		if err := os.MkdirAll(cacheDir, 0700); err != nil {
			return fmt.Errorf("create embedding cache: %w", err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	files := make(map[string]*os.File, len(modes))
	writers := make(map[string]*bufio.Writer, len(modes))
	defer func() {
		for _, f := range files {
			_ = f.Close()
		}
	}()

	for _, m := range modes {
		path := modeOutputPath(outputPath, m, multiMode)
		f, err := os.Create(path)
		if err != nil {
			return fmt.Errorf("create output file %q: %w", path, err)
		}
		files[m] = f
		writers[m] = bufio.NewWriter(f)
	}

	succeeded := 0
	failed := 0

	for i, item := range items {
		var embeddingMS float64

		var queryEmbedding []float64
		var cachePath string
		if needsEmbedding && cacheDir != "" {
			key := fmt.Sprintf("v1:%s:%s:%d:%s", cfg.EmbeddingProvider, cfg.EmbeddingModel, cfg.EmbeddingDimensions, item.Question)
			cachePath = filepath.Join(cacheDir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(key))))
			if data, readErr := os.ReadFile(cachePath); readErr == nil {
				var vector []float64
				if json.Unmarshal(data, &vector) == nil && len(vector) == cfg.EmbeddingDimensions {
					queryEmbedding = vector
				}
			}
		}
		cached := queryEmbedding != nil
		if needsEmbedding && !cached {
			if embedder == nil {
				embedder, err = embeddings.NewProviderWithContext(ctx, cfg)
				if err != nil {
					return fmt.Errorf("initialize embedder: %w", err)
				}
			}
			start := time.Now()
			queryEmbedding, err = embedder.EmbedText(ctx, item.Question)
			embeddingMS = milliseconds(start)
			if err != nil {
				failed++
				slog.Error("Failed to embed question",
					"question_id", item.ID,
					"index", i+1,
					"total", len(items),
					"error", err,
				)
				continue
			}
			if cachePath != "" {
				data, err := json.Marshal(queryEmbedding)
				if err == nil {
					err = os.WriteFile(cachePath, data, 0600)
				}
				if err != nil {
					slog.Warn("Cannot cache embedding", "error", err)
				}
			}
		}

		questionFailed := false
		for _, m := range modes {
			outLine := searchOutputLine{
				ID: item.ID, Mode: m, Question: item.Question, TopK: topK,
				RetrievalMS: make(map[int]float64), SmallerResults: make(map[int][]searchResultOutput),
			}
			if m == modeKeyword || m == modeHybrid {
				outLine.MinTermCoverage = &cfg.PolicyMinTermCoverage
			}
			if m == modeSemantic || m == modeHybrid {
				outLine.EmbeddingCached = cached
				outLine.EmbeddingMS = embeddingMS
				outLine.EmbeddingModel = cfg.EmbeddingModel
				outLine.MaxDistance = cfg.PolicyMaxDistance
			}
			// Hybrid candidate limits depend on K. Time each mode at the actual cutoff.
			for _, k := range cutoffs {
				opts := searchmodels.SearchOptions{TopK: k}
				var mapped []searchResultOutput
				start := time.Now()
				switch m {
				case modeSemantic:
					mapped, err = searchSemanticOnly(ctx, pool, queryEmbedding, cfg.PolicyMaxDistance, opts)
				case modeKeyword:
					var results []searchmodels.PolicySearchResult
					results, err = repo.SearchKeywords(ctx, item.Question, k)
					mapped = mapSearchResults(results)
				case modeHybrid:
					var results []searchmodels.PolicySearchResult
					results, err = repo.SearchPolicyChunks(ctx, item.Question, queryEmbedding, cfg.PolicyMaxDistance, opts)
					mapped = mapSearchResults(results)
				}
				if err != nil {
					return fmt.Errorf("search %s at k=%d for %q: %w", m, k, item.ID, err)
				}
				outLine.RetrievalMS[k] = milliseconds(start)
				if k == topK {
					outLine.SearchResult = mapped
				} else {
					outLine.SmallerResults[k] = mapped
				}
			}
			encoded, err := json.Marshal(outLine)
			if err != nil {
				questionFailed = true
				slog.Error("Failed to marshal search result", "mode", m, "question_id", item.ID, "error", err)
				continue
			}
			w := writers[m]
			if _, err := w.Write(encoded); err != nil {
				return fmt.Errorf("write output line for %q (%s): %w", item.ID, m, err)
			}
			if err := w.WriteByte('\n'); err != nil {
				return fmt.Errorf("write newline for %q (%s): %w", item.ID, m, err)
			}
		}

		if questionFailed {
			failed++
			continue
		}
		succeeded++
		slog.Debug("Searched question",
			"question_id", item.ID,
			"index", i+1,
			"total", len(items),
			"modes", modes,
		)
	}

	for _, m := range modes {
		if err := writers[m].Flush(); err != nil {
			return fmt.Errorf("flush output file for mode %q: %w", m, err)
		}
	}

	slog.Info("Evaluation retrieval search finished",
		"modes", modes,
		"output", outputPath,
		"succeeded", succeeded,
		"failed", failed,
		"invalid_lines", invalidLines,
	)

	if failed > 0 {
		return fmt.Errorf("%d of %d search queries failed", failed, len(items))
	}
	return nil
}

func milliseconds(start time.Time) float64 {
	return float64(time.Since(start)) / float64(time.Millisecond)
}
