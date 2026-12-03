package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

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
	ID           string               `json:"id"`
	Mode         string               `json:"mode,omitempty"`
	Question     string               `json:"question"`
	SearchResult []searchResultOutput `json:"search_result"`
}

func main() {
	var (
		datasetPath  string
		topK         int
		outputPath   string
		filterIDsRaw string
		mode         string
	)

	flag.StringVar(&datasetPath, "dataset", "", "path to input evaluation JSONL dataset")
	flag.IntVar(&topK, "top-k", defaultTopK, "number of top policy chunks to retrieve per question")
	flag.StringVar(&outputPath, "output", "", "optional output JSONL path (default: <eval_dir>/output/<dataset_name>; for -mode all, mode suffix is inserted before extension)")
	flag.StringVar(&filterIDsRaw, "filter-ids-raw", "", "comma-separated question IDs to evaluate")
	flag.StringVar(&mode, "mode", modeHybrid, "retrieval mode: semantic, keyword, hybrid, or all")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		platform.SetupLogging(os.Getenv("LOG_LEVEL"), platform.UseJSONLogs(os.Getenv("APP_ENV")))
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}

	platform.SetupLogging(cfg.LogLevel, platform.UseJSONLogs(cfg.AppEnv))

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
	if topK <= 0 {
		slog.Error("Invalid -top-k value; must be positive", "top_k", topK)
		os.Exit(2)
	}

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
	if err := run(ctx, cfg, datasetPath, outputPath, topK, filterIDs, modes); err != nil {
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
		return nil, fmt.Errorf("must be one of: %s, %s, %s, %s", modeSemantic, modeKeyword, modeHybrid, modeAll)
	}
}

func run(
	ctx context.Context,
	cfg config.Config,
	datasetPath string,
	outputPath string,
	topK int,
	filterIDs map[string]struct{},
	modes []string,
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

	needsSemantic := false
	needsHybrid := false
	for _, m := range modes {
		if m == modeSemantic {
			needsSemantic = true
		}
		if m == modeHybrid {
			needsHybrid = true
		}
	}

	var embedder *embeddings.Embedder
	var knowledgeService *search.KnowledgeService
	if needsSemantic || needsHybrid {
		embedder, err = embeddings.NewEmbedder(cfg.OllamaBaseURL, cfg.EmbeddingModel, cfg.EmbeddingDimensions)
		if err != nil {
			return fmt.Errorf("initialize embedder: %w", err)
		}
	}
	if needsHybrid {
		knowledgeService = search.NewKnowledgeService(
			searchrepo.NewKnowledgeRepository(pool),
			nil,
			embedder,
			cfg.PolicyMaxDistance,
		)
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
		opts := searchmodels.SearchOptions{TopK: topK}

		var queryEmbedding []float64
		if needsSemantic {
			queryEmbedding, err = embedder.EmbedText(ctx, item.Question)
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
		}

		questionFailed := false
		for _, m := range modes {
			var mapped []searchResultOutput
			switch m {
			case modeSemantic:
				mapped, err = searchSemanticOnly(ctx, pool, queryEmbedding, cfg.PolicyMaxDistance, opts)
			case modeKeyword:
				mapped, err = searchKeywordOnly(ctx, pool, item.Question, opts)
			case modeHybrid:
				var results []searchmodels.PolicySearchResult
				results, err = knowledgeService.SearchPolicies(ctx, item.Question, opts)
				if err == nil {
					mapped = mapSearchResults(results)
				}
			}
			if err != nil {
				questionFailed = true
				slog.Error("Search failed for question",
					"mode", m,
					"question_id", item.ID,
					"index", i+1,
					"total", len(items),
					"error", err,
				)
				continue
			}

			outLine := searchOutputLine{
				ID:           item.ID,
				Mode:         m,
				Question:     item.Question,
				SearchResult: mapped,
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
		slog.Info("Searched question",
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
