package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const maxLineBytes = 10 * 1024 * 1024

type datasetItem struct {
	ID           string `json:"id"`
	DocumentCode string `json:"document_code"`
	Question     string `json:"question"`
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

func modeOutputPath(basePath, mode string, multi bool) string {
	if !multi {
		return basePath
	}
	ext := filepath.Ext(basePath)
	stem := strings.TrimSuffix(basePath, ext)
	if ext == "" {
		ext = ".jsonl"
	}
	return fmt.Sprintf("%s.%s%s", stem, mode, ext)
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
