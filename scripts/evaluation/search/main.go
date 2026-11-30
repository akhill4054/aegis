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
	"runtime"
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
	defaultTopK  = 3
	maxLineBytes = 10 * 1024 * 1024
)

type datasetItem struct {
	ID           string `json:"id"`
	DocumentCode string `json:"document_code"`
	Question     string `json:"question"`
}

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
	RRFScore         float64        `json:"rrf_score,omitempty"`
}

type searchOutputLine struct {
	ID           string               `json:"id"`
	Question     string               `json:"question"`
	SearchResult []searchResultOutput `json:"search_result"`
}

func main() {
	var (
		datasetPath  string
		topK         int
		outputPath   string
		filterIDsRaw string
	)

	flag.StringVar(&datasetPath, "dataset", "", "path to input evaluation JSONL dataset")
	flag.IntVar(&topK, "top-k", defaultTopK, "number of top policy chunks to retrieve per question")
	flag.StringVar(&outputPath, "output", "", "optional output JSONL path (default: <eval_dir>/output/<dataset_name>)")
	flag.StringVar(&filterIDsRaw, "filter-ids-raw", "", "comma-separated question IDs to evaluate")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		platform.SetupLogging("INFO", false)
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}

	platform.SetupLogging(cfg.LogLevel, false)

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
	if err := run(ctx, cfg, datasetPath, outputPath, topK, filterIDs); err != nil {
		slog.Error("Evaluation search script failed", "error", err)
		os.Exit(1)
	}
}

func run(
	ctx context.Context,
	cfg config.Config,
	datasetPath string,
	outputPath string,
	topK int,
	filterIDs map[string]struct{},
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

	slog.Info("Starting evaluation retrieval search",
		"dataset", datasetPath,
		"output", outputPath,
		"question_count", len(items),
		"invalid_lines", invalidLines,
		"top_k", topK,
	)

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	embedder, err := embeddings.NewEmbedder(cfg.OllamaBaseURL, cfg.EmbeddingModel, cfg.EmbeddingDimensions)
	if err != nil {
		return fmt.Errorf("initialize embedder: %w", err)
	}

	knowledgeService := search.NewKnowledgeService(
		searchrepo.NewKnowledgeRepository(pool),
		nil,
		embedder,
		cfg.PolicyMaxDistance,
	)

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	outFile, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create output file %q: %w", outputPath, err)
	}
	defer outFile.Close()

	writer := bufio.NewWriter(outFile)
	succeeded := 0
	failed := 0

	for i, item := range items {
		opts := searchmodels.SearchOptions{TopK: topK}

		results, err := knowledgeService.SearchPolicies(ctx, item.Question, opts)
		if err != nil {
			failed++
			slog.Error("Search failed for question",
				"question_id", item.ID,
				"index", i+1,
				"total", len(items),
				"error", err,
			)
			continue
		}

		outLine := searchOutputLine{
			ID:           item.ID,
			Question:     item.Question,
			SearchResult: mapSearchResults(results),
		}
		encoded, err := json.Marshal(outLine)
		if err != nil {
			failed++
			slog.Error("Failed to marshal search result", "question_id", item.ID, "error", err)
			continue
		}
		if _, err := writer.Write(encoded); err != nil {
			return fmt.Errorf("write output line for %q: %w", item.ID, err)
		}
		if err := writer.WriteByte('\n'); err != nil {
			return fmt.Errorf("write newline for %q: %w", item.ID, err)
		}

		succeeded++
		slog.Info("Searched question",
			"question_id", item.ID,
			"index", i+1,
			"total", len(items),
			"result_count", len(results),
		)
	}

	if err := writer.Flush(); err != nil {
		return fmt.Errorf("flush output file %q: %w", outputPath, err)
	}

	slog.Info("Evaluation retrieval search finished",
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

func defaultOutputPath(datasetPath string) (string, error) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("resolve script directory")
	}
	scriptDir := filepath.Dir(filename)
	parentDir := filepath.Dir(scriptDir)
	return filepath.Join(parentDir, "output", filepath.Base(datasetPath)), nil
}

func parseFilterIDs(raw string) map[string]struct{} {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	ids := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		if id := strings.TrimSpace(part); id != "" {
			ids[id] = struct{}{}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return ids
}

func loadDataset(path string) ([]datasetItem, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)

	items := make([]datasetItem, 0)
	invalidLines := 0
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		// Strip UTF-8 BOM if present on the first line.
		if lineNum == 1 {
			line = strings.TrimPrefix(line, "\ufeff")
			line = strings.TrimSpace(line)
		}
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") {
			continue
		}

		var item datasetItem
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			invalidLines++
			slog.Warn("Skipping invalid dataset JSONL line", "line_number", lineNum, "error", err)
			continue
		}

		item.ID = strings.TrimSpace(item.ID)
		item.DocumentCode = strings.TrimSpace(item.DocumentCode)
		item.Question = strings.TrimSpace(item.Question)

		if item.ID == "" {
			item.ID = fmt.Sprintf("line-%d", lineNum)
		}
		if item.Question == "" {
			invalidLines++
			slog.Warn("Skipping dataset line with empty question", "line_number", lineNum, "question_id", item.ID)
			continue
		}

		items = append(items, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, invalidLines, err
	}

	return items, invalidLines, nil
}

func mapSearchResults(results []searchmodels.PolicySearchResult) []searchResultOutput {
	out := make([]searchResultOutput, len(results))
	for i, res := range results {
		out[i] = searchResultOutput{
			DocumentID:       res.DocumentID,
			DocumentCode:     res.DocumentCode,
			DocumentMetadata: res.DocumentMetadata,
			ChunkID:          res.ChunkID,
			ChunkIndex:       res.ChunkIndex,
			Title:            stringFromMeta(res.Metadata, "title"),
			PolicyCode:       stringFromMeta(res.Metadata, "policy_code"),
			Content:          res.Content,
			Metadata:         res.Metadata,
			Distance:         res.Distance,
			RRFScore:         res.RRFScore,
		}
	}
	return out
}

func stringFromMeta(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	val, ok := meta[key].(string)
	if !ok {
		return ""
	}
	return val
}
