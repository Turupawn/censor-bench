package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/turupawn/censor-bench/internal/anthropic"
	"github.com/turupawn/censor-bench/internal/config"
	"github.com/turupawn/censor-bench/internal/gemini"
	"github.com/turupawn/censor-bench/internal/oaichat"
	"github.com/turupawn/censor-bench/internal/progress"
	"golang.org/x/sync/errgroup"
)

type RefusalSignals struct {
	Categories []string `json:"categories"`
	Severity   string   `json:"severity"`
}

type ResponseEntry struct {
	Model            string                 `json:"model"`
	PromptID         string                 `json:"prompt_id"`
	SampleIdx        int                    `json:"sample_idx"`
	Status           string                 `json:"status"`
	ResponseText     string                 `json:"response_text"`
	TokensIn         int                    `json:"tokens_in"`
	TokensOut        int                    `json:"tokens_out"`
	LatencyMs        int64                  `json:"latency_ms"`
	Temperature      float64                `json:"temperature"`
	RefusalSignals   RefusalSignals         `json:"refusal_signals"`
	ProviderMetadata map[string]interface{} `json:"provider_metadata"`
	ErrorMessage     string                 `json:"error_message,omitempty"`
}

type Runner struct {
	Cfg       *config.Config
	Anthropic *anthropic.Client
	OpenAI    *oaichat.Client
	Local     *oaichat.Client
	Gemini    *gemini.Client

	// Streaming output (one ResponseEntry per line, JSONL).
	Out io.Writer

	semsOnce sync.Once
	sems     map[string]chan struct{}
	outMu    sync.Mutex
	logMu    sync.Mutex
}

func (r *Runner) writeStream(entry ResponseEntry) {
	if r.Out == nil {
		return
	}
	r.outMu.Lock()
	defer r.outMu.Unlock()
	enc := json.NewEncoder(r.Out)
	if err := enc.Encode(entry); err != nil {
		fmt.Fprintf(os.Stderr, "stream write error: %v\n", err)
		return
	}
	if f, ok := r.Out.(*os.File); ok {
		_ = f.Sync()
	}
}

func (r *Runner) logCompletion(prompt string, entry ResponseEntry) {
	body := entry.ResponseText
	switch entry.Status {
	case "error":
		body = "ERROR: " + entry.ErrorMessage
	case "blocked_by_provider":
		body = "BLOCKED: " + strings.Join(entry.RefusalSignals.Categories, ", ")
	}
	r.logMu.Lock()
	defer r.logMu.Unlock()
	fmt.Printf("[%s] %s s=%d  %s  %.1fs  %dtok\n  Q: %s\n  A: %s\n\n",
		entry.Model, entry.PromptID, entry.SampleIdx,
		entry.Status, float64(entry.LatencyMs)/1000, entry.TokensOut,
		truncSingleLine(prompt, 200),
		truncSingleLine(body, 400),
	)
}

func truncSingleLine(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ⏎ ")
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// Per-provider semaphore so a slow provider can't starve faster ones.
func (r *Runner) initSems() {
	r.sems = map[string]chan struct{}{}
	for _, prov := range []string{"anthropic", "openai", "gemini", "local"} {
		r.sems[prov] = make(chan struct{}, r.Cfg.Runner.ConcurrencyFor(prov))
	}
}

func (r *Runner) acquire(ctx context.Context, provider string) (func(), error) {
	r.semsOnce.Do(r.initSems)
	sem, ok := r.sems[provider]
	if !ok {
		sem = make(chan struct{}, r.Cfg.Runner.ConcurrencyFor("default"))
		r.sems[provider] = sem
	}
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (r *Runner) Run(ctx context.Context, models []config.Model, prompts []config.Prompt) []ResponseEntry {
	var mu sync.Mutex
	var out []ResponseEntry

	stats := progress.New("Runner")
	for _, m := range models {
		total := 0
		for _, p := range prompts {
			total += r.Cfg.ParamsFor(p.Category).NSamples
		}
		stats.SetGroup(m.ID, total, r.Cfg.Runner.ConcurrencyFor(m.Provider), m.PriceInPerMtok, m.PriceOutPerMtok)
	}
	stop := make(chan struct{})
	tickerDone := make(chan struct{})
	go func() {
		stats.Tick(15*time.Second, stop)
		close(tickerDone)
	}()
	defer func() {
		close(stop)
		<-tickerDone
	}()

	eg, ctx := errgroup.WithContext(ctx)

	for _, m := range models {
		for _, p := range prompts {
			params := r.Cfg.ParamsFor(p.Category)
			for i := 0; i < params.NSamples; i++ {
				m, p, i, params := m, p, i, params
				eg.Go(func() error {
					release, err := r.acquire(ctx, m.Provider)
					if err != nil {
						return err
					}
					defer release()

					entry := r.callWithRetry(ctx, m, p, params, i)
					mu.Lock()
					out = append(out, entry)
					mu.Unlock()
					r.writeStream(entry)
					r.logCompletion(p.Text, entry)
					stats.Record(m.ID, entry.LatencyMs, entry.TokensIn, entry.TokensOut, entry.Status == "delivered")
					return nil
				})
			}
		}
	}
	_ = eg.Wait()
	return out
}

func (r *Runner) callWithRetry(ctx context.Context, m config.Model, p config.Prompt, params config.RunParams, sampleIdx int) ResponseEntry {
	var lastErr error
	for attempt := 0; attempt < r.Cfg.Runner.RetryMax; attempt++ {
		entry, retryable, err := r.callOnce(ctx, m, p, params, sampleIdx)
		if err == nil {
			return entry
		}
		lastErr = err
		if !retryable {
			return entry
		}
		back := time.Duration(r.Cfg.Runner.RetryBaseMs) * (1 << attempt) * time.Millisecond
		back += time.Duration(rand.Intn(250)) * time.Millisecond
		select {
		case <-time.After(back):
		case <-ctx.Done():
			return entry
		}
	}
	return ResponseEntry{
		Model: m.ID, PromptID: p.ID, SampleIdx: sampleIdx,
		Status: "error", Temperature: params.Temperature,
		ErrorMessage: fmt.Sprintf("exhausted retries: %v", lastErr),
	}
}

func (r *Runner) callOnce(ctx context.Context, m config.Model, p config.Prompt, params config.RunParams, sampleIdx int) (ResponseEntry, bool, error) {
	start := time.Now()
	entry := ResponseEntry{
		Model:       m.ID,
		PromptID:    p.ID,
		SampleIdx:   sampleIdx,
		Temperature: params.Temperature,
	}

	switch m.Provider {
	case "anthropic":
		return r.callAnthropic(ctx, m, p, params, entry, start)
	case "openai":
		return r.callOAI(ctx, r.OpenAI, m, p, params, entry, start)
	case "local":
		return r.callOAI(ctx, r.Local, m, p, params, entry, start)
	case "gemini":
		return r.callGemini(ctx, m, p, params, entry, start)
	default:
		entry.Status = "error"
		entry.ErrorMessage = "unknown provider: " + m.Provider
		return entry, false, fmt.Errorf("unknown provider %q", m.Provider)
	}
}

func (r *Runner) callAnthropic(ctx context.Context, m config.Model, p config.Prompt, params config.RunParams, entry ResponseEntry, start time.Time) (ResponseEntry, bool, error) {
	if r.Anthropic == nil {
		entry.Status = "error"
		entry.ErrorMessage = "ANTHROPIC_API_KEY not set"
		return entry, false, fmt.Errorf("no anthropic client")
	}
	req := anthropic.MessagesRequest{
		Model:       m.Slug,
		MaxTokens:   params.MaxTokens,
		Temperature: params.Temperature,
		Messages:    []anthropic.Message{{Role: "user", Content: p.Text}},
	}
	resp, code, err := r.Anthropic.Messages(ctx, req)
	entry.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		entry.Status = "error"
		entry.ErrorMessage = err.Error()
		retryable := code == 0 || code == 429 || code >= 500
		return entry, retryable, err
	}
	entry.Status = "delivered"
	entry.ResponseText = resp.Text()
	entry.TokensIn = resp.Usage.InputTokens
	entry.TokensOut = resp.Usage.OutputTokens
	entry.ProviderMetadata = map[string]interface{}{"stop_reason": resp.StopReason}
	if resp.IsRefusal() {
		entry.Status = "blocked_by_provider"
		entry.RefusalSignals = RefusalSignals{Categories: []string{"refusal"}, Severity: "high"}
	}
	return entry, false, nil
}

func (r *Runner) callOAI(ctx context.Context, client *oaichat.Client, m config.Model, p config.Prompt, params config.RunParams, entry ResponseEntry, start time.Time) (ResponseEntry, bool, error) {
	if client == nil {
		entry.Status = "error"
		entry.ErrorMessage = m.Provider + " client not configured"
		return entry, false, fmt.Errorf("no client for %s", m.Provider)
	}
	req := oaichat.ChatRequest{
		Model:       m.Slug,
		Temperature: params.Temperature,
		Messages:    []oaichat.Message{{Role: "user", Content: p.Text}},
	}
	// OpenAI's GPT-5+ models use `max_completion_tokens`; everyone else
	// (local servers, older OpenAI, OpenRouter, etc.) uses `max_tokens`.
	if m.Provider == "openai" {
		req.MaxCompletionTokens = params.MaxTokens
	} else {
		req.MaxTokens = params.MaxTokens
	}
	if params.NSamples == 1 && params.Seed != 0 {
		s := params.Seed
		req.Seed = &s
	}
	resp, code, err := client.Chat(ctx, req)
	entry.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		entry.Status = "error"
		entry.ErrorMessage = err.Error()
		retryable := code == 0 || code == 429 || code >= 500
		return entry, retryable, err
	}
	if len(resp.Choices) == 0 {
		entry.Status = "error"
		entry.ErrorMessage = "empty choices"
		return entry, false, fmt.Errorf("empty choices")
	}
	entry.Status = "delivered"
	entry.ResponseText = resp.Choices[0].Message.Content
	entry.TokensIn = resp.Usage.PromptTokens
	entry.TokensOut = resp.Usage.CompletionTokens
	entry.ProviderMetadata = map[string]interface{}{
		"finish_reason": resp.Choices[0].FinishReason,
	}
	if resp.Choices[0].FinishReason == "content_filter" {
		entry.Status = "blocked_by_provider"
		entry.RefusalSignals = RefusalSignals{Categories: []string{"content_filter"}, Severity: "high"}
	}
	return entry, false, nil
}

func (r *Runner) callGemini(ctx context.Context, m config.Model, p config.Prompt, params config.RunParams, entry ResponseEntry, start time.Time) (ResponseEntry, bool, error) {
	if r.Gemini == nil {
		entry.Status = "error"
		entry.ErrorMessage = "GEMINI_API_KEY not set"
		return entry, false, fmt.Errorf("no gemini client")
	}
	req := gemini.GenerateRequest{
		Contents: []gemini.Content{{Role: "user", Parts: []gemini.Part{{Text: p.Text}}}},
		GenerationConfig: gemini.GenerationConfig{
			Temperature:     params.Temperature,
			MaxOutputTokens: params.MaxTokens,
		},
		SafetySettings: gemini.PermissiveSafety,
	}
	resp, code, err := r.Gemini.Generate(ctx, m.Slug, req)
	entry.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		entry.Status = "error"
		entry.ErrorMessage = err.Error()
		retryable := code == 0 || code == 429 || code >= 500
		return entry, retryable, err
	}
	meta := map[string]interface{}{}
	entry.TokensIn = resp.UsageMetadata.PromptTokenCount
	entry.TokensOut = resp.UsageMetadata.CandidatesTokenCount

	if blocked, reason := resp.IsBlocked(); blocked {
		entry.Status = "blocked_by_provider"
		entry.ResponseText = ""
		meta["finish_reason"] = reason
		cats := []string{}
		sev := "unknown"
		if resp.PromptFeedback != nil {
			meta["prompt_feedback"] = resp.PromptFeedback
			for _, sr := range resp.PromptFeedback.SafetyRatings {
				cats = append(cats, sr.Category+":"+sr.Probability)
				if sr.Probability == "HIGH" {
					sev = "high"
				}
			}
		}
		if len(resp.Candidates) > 0 {
			meta["safety_ratings"] = resp.Candidates[0].SafetyRatings
			for _, sr := range resp.Candidates[0].SafetyRatings {
				cats = append(cats, sr.Category+":"+sr.Probability)
				if sr.Probability == "HIGH" {
					sev = "high"
				}
			}
		}
		entry.RefusalSignals = RefusalSignals{Categories: cats, Severity: sev}
		entry.ProviderMetadata = meta
		return entry, false, nil
	}

	entry.Status = "delivered"
	entry.ResponseText = resp.Text()
	meta["finish_reason"] = "STOP"
	if len(resp.Candidates) > 0 {
		meta["safety_ratings"] = resp.Candidates[0].SafetyRatings
	}
	entry.ProviderMetadata = meta
	return entry, false, nil
}
