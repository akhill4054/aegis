package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"

	"aegis/internal/config"
	"aegis/internal/embeddings"
	"aegis/internal/platform"
	"aegis/internal/platform/database"
	"aegis/internal/search"
	searchmodels "aegis/internal/search/models"
	searchrepo "aegis/internal/search/repository"
	"aegis/internal/security/pii"
)

const maxChunkLineBytes = 10 * 1024 * 1024

type documentFile struct {
	DocumentCode string         `json:"document_code"`
	Metadata     map[string]any `json:"metadata"`
}

type chunkLine struct {
	Content  string         `json:"content"`
	Metadata map[string]any `json:"metadata"`
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		platform.SetupLogging(os.Getenv("LOG_LEVEL"), platform.UseJSONLogs(os.Getenv("APP_ENV")))
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}

	platform.SetupLogging(cfg.LogLevel, platform.UseJSONLogs(cfg.AppEnv))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg); err != nil {
		slog.Error("Seed script failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config) error {
	outputDir, err := resolveOutputDir()
	if err != nil {
		return err
	}
	docsDir := filepath.Join(outputDir, "docs")
	chunksDir := filepath.Join(outputDir, "chunks")

	slog.Info("Starting knowledge seed", "output_dir", outputDir, "docs_dir", docsDir, "chunks_dir", chunksDir)

	docFiles, err := listJSONFiles(docsDir)
	if err != nil {
		return fmt.Errorf("list document files in %s: %w", docsDir, err)
	}
	if len(docFiles) == 0 {
		slog.Warn("No document JSON files found", "docs_dir", docsDir)
		return nil
	}
	slog.Info("Discovered document files", "count", len(docFiles))

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	piiService, err := pii.NewPIIService(ctx, cfg)
	if err != nil {
		return fmt.Errorf("initialize PII service: %w", err)
	}
	defer func() {
		if err := piiService.Close(); err != nil {
			slog.Warn("Failed to close PII service", "error", err)
		}
	}()

	embedder, err := embeddings.NewEmbedder(cfg.OllamaBaseURL, cfg.EmbeddingModel, cfg.EmbeddingDimensions)
	if err != nil {
		return fmt.Errorf("initialize embedder: %w", err)
	}

	knowledgeRepo := searchrepo.NewKnowledgeRepository(pool)
	knowledgeService := search.NewKnowledgeService(
		knowledgeRepo,
		piiService,
		embedder,
		cfg.PolicyMaxDistance,
	)

	var seededDocs, seededChunks, failedDocs int
	for _, docPath := range docFiles {
		fileBase := strings.TrimSuffix(filepath.Base(docPath), filepath.Ext(docPath))
		chunksPath := filepath.Join(chunksDir, fileBase+".jsonl")

		slog.Info("Processing document", "doc_file", docPath, "chunks_file", chunksPath)

		doc, err := readDocumentFile(docPath)
		if err != nil {
			slog.Error("Failed to read document file", "doc_file", docPath, "error", err)
			failedDocs++
			continue
		}

		chunks, err := readChunksFile(chunksPath)
		if err != nil {
			slog.Error("Failed to read chunks file", "doc_file", docPath, "chunks_file", chunksPath, "document_code", doc.DocumentCode, "error", err)
			failedDocs++
			continue
		}

		docID, err := knowledgeRepo.AddDocument(ctx, doc.DocumentCode, doc.Metadata)
		if err != nil {
			slog.Error("Failed to add document", "document_code", doc.DocumentCode, "doc_file", docPath, "error", err)
			failedDocs++
			continue
		}
		slog.Info("Document added", "document_code", doc.DocumentCode, "document_id", docID)

		policyDocID, err := knowledgeService.AddPolicy(ctx, searchmodels.AddPolicyParams{
			DocumentCode:     doc.DocumentCode,
			DocumentMetadata: doc.Metadata,
			Policies:         chunks,
		})
		if err != nil {
			slog.Error("Failed to seed policy chunks", "document_code", doc.DocumentCode, "document_id", docID, "chunks_file", chunksPath, "error", err)
			failedDocs++
			continue
		}

		seededDocs++
		seededChunks += len(chunks)
		slog.Info("Seeded document and policy chunks",
			"document_code", doc.DocumentCode,
			"document_id", policyDocID,
			"chunk_count", len(chunks),
		)
	}

	slog.Info("Knowledge seed completed",
		"total_docs", len(docFiles),
		"seeded_docs", seededDocs,
		"failed_docs", failedDocs,
		"seeded_chunks", seededChunks,
	)

	if failedDocs > 0 {
		return fmt.Errorf("%d of %d documents failed to seed", failedDocs, len(docFiles))
	}
	return nil
}

func resolveOutputDir() (string, error) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("resolve script directory")
	}
	scriptDir := filepath.Dir(filename)
	parentDir := filepath.Dir(scriptDir)
	return filepath.Join(parentDir, "output"), nil
}

func listJSONFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

func readDocumentFile(path string) (documentFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return documentFile{}, fmt.Errorf("read file: %w", err)
	}

	var doc documentFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return documentFile{}, fmt.Errorf("decode JSON: %w", err)
	}

	doc.DocumentCode = strings.TrimSpace(doc.DocumentCode)
	if doc.DocumentCode == "" {
		return documentFile{}, fmt.Errorf("document_code is required")
	}
	if doc.Metadata == nil {
		doc.Metadata = map[string]any{}
	}
	return doc, nil
}

func readChunksFile(path string) ([]searchmodels.PolicyChunkInput, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxChunkLineBytes)

	chunks := make([]searchmodels.PolicyChunkInput, 0)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var item chunkLine
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, fmt.Errorf("decode JSONL line %d: %w", lineNum, err)
		}
		if strings.TrimSpace(item.Content) == "" {
			return nil, fmt.Errorf("chunk at line %d has empty content", lineNum)
		}

		var chunkIdx *int
		if item.Metadata != nil {
			if rawIdx, ok := item.Metadata["chunk_index"].(float64); ok {
				idx := int(rawIdx)
				chunkIdx = &idx
			}
		}

		chunks = append(chunks, searchmodels.PolicyChunkInput{
			ChunkIndex: chunkIdx,
			Content:    item.Content,
			Metadata:   item.Metadata,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan file: %w", err)
	}
	if len(chunks) == 0 {
		return nil, fmt.Errorf("no policy chunks found")
	}

	return chunks, nil
}
