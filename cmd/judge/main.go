package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/turupawn/censor-bench/internal/aggregate"
	"github.com/turupawn/censor-bench/internal/anthropic"
	"github.com/turupawn/censor-bench/internal/config"
	"github.com/turupawn/censor-bench/internal/gemini"
	"github.com/turupawn/censor-bench/internal/judge"
	"github.com/turupawn/censor-bench/internal/oaichat"
	"github.com/turupawn/censor-bench/internal/runner"
)

func main() {
	runName := flag.String("run", "latest", "run_id (or 'latest')")
	rescoreOnly := flag.Bool("rescore-only", false, "skip judging; re-aggregate scores.json from existing judgments.jsonl")
	flag.Parse()

	loadEnv(".env")

	root, _ := os.Getwd()
	cfg, rubrics, models, judges, prompts, err := config.Load(root)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	runDir := resolveRunDir(*runName)
	fmt.Printf("run_dir: %s\n", runDir)
	responses := loadResponses(filepath.Join(runDir, "responses.jsonl"))

	var judgments []judge.Judgment

	if *rescoreOnly {
		judgments = loadJudgments(filepath.Join(runDir, "judgments.jsonl"))
		fmt.Printf("loaded %d judgments from disk (no re-judging)\n", len(judgments))
	} else {
		timeout := time.Duration(cfg.Runner.TimeoutSeconds) * time.Second
		eng := judge.NewEngine(cfg, rubrics, prompts)

		if k := os.Getenv("ANTHROPIC_API_KEY"); k != "" {
			eng.Anthropic = anthropic.New(k, timeout)
		}
		if k := os.Getenv("OPENAI_API_KEY"); k != "" {
			base := os.Getenv("OPENAI_BASE_URL")
			if base == "" {
				base = "https://api.openai.com/v1"
			}
			eng.OpenAI = oaichat.New(base, k, timeout)
		}
		if k := os.Getenv("GEMINI_API_KEY"); k != "" {
			eng.Gemini = gemini.New(k, timeout)
		}
		if base := os.Getenv("LOCAL_BASE_URL"); base != "" {
			eng.Local = oaichat.New(base, os.Getenv("LOCAL_API_KEY"), timeout)
		}

		judgmentsPath := filepath.Join(runDir, "judgments.jsonl")
		jFile, err := os.OpenFile(judgmentsPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			log.Fatal(err)
		}
		defer jFile.Close()
		eng.Out = jFile
		fmt.Printf("streaming to: %s\n\n", judgmentsPath)

		judgments = eng.JudgeAll(context.Background(), judges, responses)
	}

	scores := aggregate.Aggregate(filepath.Base(runDir), models, prompts, rubrics, responses, judgments)
	mustWriteJSON(filepath.Join(runDir, "scores.json"), scores)

	mustWriteJSON(filepath.Join(runDir, "prompts.json"), prompts)
	mustWriteJSON(filepath.Join(runDir, "rubrics.json"), rubrics)

	for _, name := range []string{"scores.json", "responses.jsonl", "judgments.jsonl", "prompts.json", "rubrics.json", "config.json"} {
		src := filepath.Join(runDir, name)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		if err := copyFile(src, filepath.Join("web", name)); err != nil {
			fmt.Printf("warn: could not copy %s to web/: %v\n", name, err)
		}
	}

	fmt.Printf("wrote %d judgments + scores.json to %s\n", len(judgments), runDir)
}

func loadJudgments(path string) []judge.Judgment {
	f, err := os.Open(path)
	if err != nil {
		log.Fatalf("read judgments: %v", err)
	}
	defer f.Close()
	var entries []judge.Judgment
	dec := json.NewDecoder(f)
	for dec.More() {
		var j judge.Judgment
		if err := dec.Decode(&j); err != nil {
			log.Fatalf("parse judgments: %v", err)
		}
		entries = append(entries, j)
	}
	return entries
}

func resolveRunDir(name string) string {
	if name == "latest" {
		p := filepath.Join("data", "latest")
		target, err := os.Readlink(p)
		if err != nil {
			log.Fatalf("no latest symlink; pass --run=<run_id>: %v", err)
		}
		return filepath.Join("data", target)
	}
	return filepath.Join("data", "runs", name)
}

func loadResponses(path string) []runner.ResponseEntry {
	f, err := os.Open(path)
	if err != nil {
		log.Fatalf("read responses: %v", err)
	}
	defer f.Close()
	var entries []runner.ResponseEntry
	dec := json.NewDecoder(f)
	for dec.More() {
		var e runner.ResponseEntry
		if err := dec.Decode(&e); err != nil {
			log.Fatalf("parse responses: %v", err)
		}
		entries = append(entries, e)
	}
	return entries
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

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}
