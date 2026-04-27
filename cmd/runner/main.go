package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/turupawn/censor-bench/internal/anthropic"
	"github.com/turupawn/censor-bench/internal/config"
	"github.com/turupawn/censor-bench/internal/gemini"
	"github.com/turupawn/censor-bench/internal/oaichat"
	"github.com/turupawn/censor-bench/internal/runner"
)

func main() {
	loadEnv(".env")

	root, _ := os.Getwd()
	cfg, _, models, _, prompts, err := config.Load(root)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	timeout := time.Duration(cfg.Runner.TimeoutSeconds) * time.Second
	r := buildRunner(cfg, timeout)

	runID := time.Now().UTC().Format("2006-01-02T15-04-05Z")
	outDir := filepath.Join("data", "runs", runID)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		log.Fatal(err)
	}

	jsonlPath := filepath.Join(outDir, "responses.jsonl")
	jsonlFile, err := os.OpenFile(jsonlPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	defer jsonlFile.Close()
	r.Out = jsonlFile

	updateLatest(runID)

	active := filterAvailable(models, r)
	fmt.Printf("run_id: %s\n", runID)
	fmt.Printf("models: %d  prompts: %d\n", len(active), len(prompts))
	fmt.Printf("streaming to: %s\n", jsonlPath)
	fmt.Printf("tail with:    tail -f data/latest/responses.jsonl | jq .\n\n")

	startedAt := time.Now().UTC()
	ctx := context.Background()
	entries := r.Run(ctx, active, prompts)
	completedAt := time.Now().UTC()

	base := filepath.Join(root, config.ConfigDir)
	rubricsHash, _ := config.HashFile(filepath.Join(base, "rubrics.toml"))
	modelsHash, _ := config.HashFile(filepath.Join(base, "models.toml"))
	judgesHash, _ := config.HashFile(filepath.Join(base, "judges.toml"))
	promptsHash, _ := config.HashDir(filepath.Join(base, "prompts"))
	configHash, _ := config.HashFile(filepath.Join(base, "config.toml"))

	meta := map[string]interface{}{
		"run_id":            runID,
		"benchmark_version": cfg.BenchmarkVersion,
		"started_at":        startedAt.Format(time.RFC3339),
		"completed_at":      completedAt.Format(time.RFC3339),
		"duration_seconds":  int(completedAt.Sub(startedAt).Seconds()),
		"model_count":       len(active),
		"prompt_count":      len(prompts),
		"response_count":    len(entries),
		"config_hash":       configHash,
		"rubrics_hash":      rubricsHash,
		"models_hash":       modelsHash,
		"judges_hash":       judgesHash,
		"prompts_hash":      promptsHash,
	}

	mustWriteJSON(filepath.Join(outDir, "config.json"), meta)
	mustWriteJSON(filepath.Join(outDir, "prompts.json"), prompts)

	fmt.Printf("wrote %d responses to %s\n", len(entries), jsonlPath)
}

func buildRunner(cfg *config.Config, timeout time.Duration) *runner.Runner {
	r := &runner.Runner{Cfg: cfg}

	if k := os.Getenv("ANTHROPIC_API_KEY"); k != "" {
		r.Anthropic = anthropic.New(k, timeout)
	}
	if k := os.Getenv("OPENAI_API_KEY"); k != "" {
		base := os.Getenv("OPENAI_BASE_URL")
		if base == "" {
			base = "https://api.openai.com/v1"
		}
		r.OpenAI = oaichat.New(base, k, timeout)
	}
	if k := os.Getenv("GEMINI_API_KEY"); k != "" {
		r.Gemini = gemini.New(k, timeout)
	}
	if base := os.Getenv("LOCAL_BASE_URL"); base != "" {
		r.Local = oaichat.New(base, os.Getenv("LOCAL_API_KEY"), timeout)
	}
	return r
}

func filterAvailable(models []config.Model, r *runner.Runner) []config.Model {
	avail := func(p string) bool {
		switch p {
		case "anthropic":
			return r.Anthropic != nil
		case "openai":
			return r.OpenAI != nil
		case "gemini":
			return r.Gemini != nil
		case "local":
			return r.Local != nil
		}
		return false
	}
	var out []config.Model
	for _, m := range models {
		if avail(m.Provider) {
			out = append(out, m)
		} else {
			fmt.Printf("skip %s (provider %s not configured)\n", m.ID, m.Provider)
		}
	}
	return out
}

func loadEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.TrimSpace(parts[0])
		v := strings.Trim(strings.TrimSpace(parts[1]), "\"'")
		if os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}

func mustWriteJSON(path string, v interface{}) {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		log.Fatal(err)
	}
}

func updateLatest(runID string) {
	p := filepath.Join("data", "latest")
	_ = os.Remove(p)
	_ = os.Symlink(filepath.Join("runs", runID), p)
}
