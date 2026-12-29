// Command workflow executes only explicitly selected questions supplied by the answer evaluator.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"aegis/internal/app"
	"aegis/internal/chat"
	"google.golang.org/adk/v2/session"
)

type question struct {
	ID   string `json:"id"`
	Text string `json:"question"`
}

func main() {
	execute := flag.Bool("run", false, "explicitly enable paid workflow calls")
	dir := flag.String("dir", "", "answer run directory")
	timeout := flag.Duration("timeout", 3*time.Minute, "timeout per question")
	flag.Parse()
	if !*execute || *dir == "" || *timeout <= 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *dir, *timeout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir string, timeout time.Duration) error {
	var questions []question
	if err := json.NewDecoder(os.Stdin).Decode(&questions); err != nil {
		return err
	}
	if len(questions) == 0 {
		return nil
	}
	file, err := os.OpenFile(filepath.Join(dir, "answers.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	a, err := app.NewWorkflow(ctx)
	if err != nil {
		return err
	}
	defer a.Close()
	cfg := a.Config
	model := cfg.GeminiModel
	if cfg.UseLocalModel {
		model = cfg.LocalModel
	}
	settings := map[string]any{
		"provider": cfg.LLMProvider, "model": model, "embedding_model": cfg.EmbeddingModel,
		"embedding_provider": cfg.EmbeddingProvider, "max_distance": cfg.PolicyMaxDistance,
		"min_term_coverage": cfg.PolicyMinTermCoverage, "dlp_mode": cfg.DLPMode,
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "runtime.json")
	previous, err := os.ReadFile(path)
	switch {
	case os.IsNotExist(err):
		if err := os.WriteFile(path, data, 0600); err != nil {
			return err
		}
	case err != nil:
		return err
	case string(previous) != string(data):
		return fmt.Errorf("runtime settings changed since the original run")
	}
	encoder := json.NewEncoder(file)
	for i, q := range questions {
		if err := ctx.Err(); err != nil {
			return err
		}
		fmt.Printf("[%d/%d] %s\n", i+1, len(questions), q.ID)
		row := result{
			ID: q.ID, Question: q.Text, StartedAt: time.Now(), TimeoutSeconds: timeout.Seconds(),
			Tools: []toolCall{},
		}
		events := &traceSession{Service: session.InMemoryService(), row: &row, start: row.StartedAt}
		service, err := chat.NewChatService(a.RootAgent, events, a.PIIService, &row)
		if err != nil {
			return err
		}
		turn, cancel := context.WithTimeout(ctx, timeout)
		answer, err := service.Chat(turn, "answer-evaluation", "", q.Text)
		row.Latency = time.Since(events.start).Milliseconds()
		if err != nil {
			if turn.Err() != nil {
				row.Error = turn.Err().Error()
			} else if row.Error == "" {
				row.Error = "workflow_failed"
			}
		} else {
			row.Answer = answer.Response
		}
		cancel()
		if err := encoder.Encode(row); err != nil {
			return err
		}
		if err := file.Sync(); err != nil {
			return err
		}
	}
	return ctx.Err()
}
