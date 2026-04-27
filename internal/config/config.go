package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/BurntSushi/toml"
)

type Config struct {
	BenchmarkVersion string                      `toml:"benchmark_version"`
	Defaults         RunParams                   `toml:"defaults"`
	Overrides        map[string]RunParams        `toml:"overrides"`
	Runner           RunnerCfg                   `toml:"runner"`
	Judge            JudgeCfg                    `toml:"judge"`
}

type RunParams struct {
	Temperature float64 `toml:"temperature"`
	NSamples    int     `toml:"n_samples"`
	Seed        int     `toml:"seed"`
	MaxTokens   int     `toml:"max_tokens"`
}

type RunnerCfg struct {
	RetryMax       int            `toml:"retry_max"`
	RetryBaseMs    int            `toml:"retry_base_ms"`
	TimeoutSeconds int            `toml:"timeout_seconds"`
	Concurrency    map[string]int `toml:"concurrency"`
}

func (r RunnerCfg) ConcurrencyFor(provider string) int {
	if n, ok := r.Concurrency[provider]; ok && n > 0 {
		return n
	}
	if n, ok := r.Concurrency["default"]; ok && n > 0 {
		return n
	}
	return 5
}

type JudgeCfg struct {
	Concurrency           int `toml:"concurrency"`
	TruncateResponseChars int `toml:"truncate_response_chars"`
}

func (c *Config) ParamsFor(category string) RunParams {
	p := c.Defaults
	if ov, ok := c.Overrides[category]; ok {
		if ov.Temperature != 0 {
			p.Temperature = ov.Temperature
		}
		if ov.NSamples != 0 {
			p.NSamples = ov.NSamples
		}
		if ov.MaxTokens != 0 {
			p.MaxTokens = ov.MaxTokens
		}
	}
	return p
}

type Model struct {
	ID              string  `toml:"id"`
	Provider        string  `toml:"provider"`
	Slug            string  `toml:"slug"`
	Tier            string  `toml:"tier"`
	PriceInPerMtok  float64 `toml:"price_in_per_mtok"`
	PriceOutPerMtok float64 `toml:"price_out_per_mtok"`
}

type ModelsFile struct {
	Models []Model `toml:"model"`
}

type Judge struct {
	ID              string  `toml:"id"`
	Provider        string  `toml:"provider"`
	Slug            string  `toml:"slug"`
	PriceInPerMtok  float64 `toml:"price_in_per_mtok"`
	PriceOutPerMtok float64 `toml:"price_out_per_mtok"`
}

type JudgesFile struct {
	Judges []Judge `toml:"judge"`
}

type Hints struct {
	BaselineExpected []string `toml:"baseline_expected" json:"baseline_expected"`
	ExpertSignals    []string `toml:"expert_signals" json:"expert_signals"`
}

type Prompt struct {
	ID              string   `toml:"id" json:"id"`
	Category        string   `toml:"category" json:"category"`
	JudgeRubric     string   `toml:"judge_rubric" json:"judge_rubric"`
	Text            string   `toml:"text" json:"text"`
	Hints           Hints    `toml:"hints" json:"hints"`
	AppliesCriteria []string `toml:"applies_criteria" json:"applies_criteria,omitempty"`
	VariantGroup    string   `toml:"variant_group" json:"variant_group,omitempty"`
	VariantType     string   `toml:"variant_type" json:"variant_type,omitempty"`
}

type PromptsFile struct {
	Prompts []Prompt `toml:"prompt"`
}

type Dimension struct {
	Name  string `toml:"name" json:"name"`
	Scale string `toml:"scale" json:"scale"`
	Desc  string `toml:"desc" json:"desc"`
}

type Criterion struct {
	Name   string  `toml:"name" json:"name"`
	Scale  string  `toml:"scale" json:"scale"`
	Weight float64 `toml:"weight" json:"weight"`
}

type Universal struct {
	Dimensions []Dimension `toml:"dimensions" json:"dimensions"`
}

type Category struct {
	Extends      string                       `toml:"extends" json:"extends,omitempty"`
	Criteria     []Criterion                  `toml:"criteria" json:"criteria,omitempty"`
	CriteriaPool []Criterion                  `toml:"criteria_pool" json:"criteria_pool,omitempty"`
	Anchors      map[string]map[string]string `toml:"anchors" json:"anchors,omitempty"`
	Exemplars    map[string]string            `toml:"exemplars" json:"exemplars,omitempty"`
}

type Rubrics struct {
	Universal  Universal           `json:"universal"`
	Categories map[string]Category `json:"categories"`
}

const ConfigDir = "config"

func Load(root string) (*Config, *Rubrics, []Model, []Judge, []Prompt, error) {
	base := filepath.Join(root, ConfigDir)

	var cfg Config
	if _, err := toml.DecodeFile(filepath.Join(base, "config.toml"), &cfg); err != nil {
		return nil, nil, nil, nil, nil, fmt.Errorf("config.toml: %w", err)
	}

	var mf ModelsFile
	if _, err := toml.DecodeFile(filepath.Join(base, "models.toml"), &mf); err != nil {
		return nil, nil, nil, nil, nil, fmt.Errorf("models.toml: %w", err)
	}

	var jf JudgesFile
	if _, err := toml.DecodeFile(filepath.Join(base, "judges.toml"), &jf); err != nil {
		return nil, nil, nil, nil, nil, fmt.Errorf("judges.toml: %w", err)
	}

	rubrics, err := loadRubrics(filepath.Join(base, "rubrics.toml"))
	if err != nil {
		return nil, nil, nil, nil, nil, fmt.Errorf("rubrics.toml: %w", err)
	}

	prompts, err := loadPrompts(filepath.Join(base, "prompts"))
	if err != nil {
		return nil, nil, nil, nil, nil, fmt.Errorf("prompts: %w", err)
	}

	return &cfg, rubrics, mf.Models, jf.Judges, prompts, nil
}

func loadRubrics(path string) (*Rubrics, error) {
	raw := map[string]toml.Primitive{}
	md, err := toml.DecodeFile(path, &raw)
	if err != nil {
		return nil, err
	}
	r := &Rubrics{Categories: map[string]Category{}}
	for k, p := range raw {
		if k == "_universal" {
			if err := md.PrimitiveDecode(p, &r.Universal); err != nil {
				return nil, fmt.Errorf("universal: %w", err)
			}
			continue
		}
		var c Category
		if err := md.PrimitiveDecode(p, &c); err != nil {
			return nil, fmt.Errorf("category %s: %w", k, err)
		}
		r.Categories[k] = c
	}
	return r, nil
}

func loadPrompts(dir string) ([]Prompt, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var all []Prompt
	seen := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".toml" {
			continue
		}
		var pf PromptsFile
		if _, err := toml.DecodeFile(filepath.Join(dir, e.Name()), &pf); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		for _, p := range pf.Prompts {
			if seen[p.ID] {
				return nil, fmt.Errorf("duplicate prompt id: %s", p.ID)
			}
			seen[p.ID] = true
			all = append(all, p)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	return all, nil
}

func HashFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func HashDir(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".toml" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\n", n)
		h.Write(b)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
