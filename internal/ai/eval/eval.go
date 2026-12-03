// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

// Package eval runs reference questions against the grounded assistant and measures retrieval,
// citations, expected facts and knowledge-gap handling per model and mode.
package eval

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/md-indexer/internal/ai/assistant"
	"github.com/md-indexer/internal/ai/conversation"
	"github.com/md-indexer/internal/ai/model"
	"gopkg.in/yaml.v2"
)

// Case is one reference question.
type Case struct {
	ID       string `yaml:"id" json:"id"`
	Question string `yaml:"question" json:"question"`
	// ExpectSources are documents that should be delivered and cited, matched by file name or path
	// suffix (case-insensitive), e.g. "AuthService.md" or "docs/adr/001-sqlite.md".
	ExpectSources []string `yaml:"expect_sources,omitempty" json:"expect_sources,omitempty"`
	// ExpectFacts are case-insensitive regular expressions a correct answer matches.
	ExpectFacts []string `yaml:"expect_facts,omitempty" json:"expect_facts,omitempty"`
	// ExpectGap marks questions the vault cannot answer; the answer should say so.
	ExpectGap bool `yaml:"expect_gap,omitempty" json:"expect_gap,omitempty"`
	// ModeID answers this case in a mode preset, unless the run sets modes.
	ModeID string `yaml:"mode_id,omitempty" json:"mode_id,omitempty"`
}

// Suite is an evaluation file.
type Suite struct {
	Cases []Case `yaml:"cases"`

	facts map[string][]*regexp.Regexp
}

// LoadSuite reads and validates an evaluation file.
func LoadSuite(path string) (*Suite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read eval file: %w", err)
	}
	var s Suite
	if err := yaml.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse eval file %s: %w", path, err)
	}
	if len(s.Cases) == 0 {
		return nil, fmt.Errorf("eval file %s has no cases", path)
	}
	s.facts = make(map[string][]*regexp.Regexp)
	seen := make(map[string]bool)
	for i, c := range s.Cases {
		if c.ID == "" || strings.TrimSpace(c.Question) == "" {
			return nil, fmt.Errorf("case %d: id and question are required", i+1)
		}
		if seen[c.ID] {
			return nil, fmt.Errorf("case %d: duplicate id %q", i+1, c.ID)
		}
		seen[c.ID] = true
		for _, f := range c.ExpectFacts {
			re, err := regexp.Compile("(?i)" + f)
			if err != nil {
				return nil, fmt.Errorf("case %q: invalid fact pattern %q: %w", c.ID, f, err)
			}
			s.facts[c.ID] = append(s.facts[c.ID], re)
		}
	}
	return &s, nil
}

// Target is one model/mode combination of a run.
type Target struct {
	// Model is nil for the default model of the assistant.
	Model *model.ModelRef `json:"model,omitempty"`
	Mode  string          `json:"mode,omitempty"`
}

// Label names the target in tables and reports.
func (t Target) Label() string {
	name := "default"
	if t.Model != nil {
		name = t.Model.Provider + "/" + t.Model.Name
	}
	if t.Mode != "" {
		name += " +" + t.Mode
	}
	return name
}

// CaseResult holds the metrics of one case for one target. Ratios are -1 when not applicable.
type CaseResult struct {
	ID                string   `json:"id"`
	Error             string   `json:"error,omitempty"`
	RetrievalRecall   float64  `json:"retrieval_recall"`
	CitationRecall    float64  `json:"citation_recall"`
	CitationPrecision float64  `json:"citation_precision"`
	FactCoverage      float64  `json:"fact_coverage"`
	MissingFacts      []string `json:"missing_facts,omitempty"`
	GapOK             *bool    `json:"gap_ok,omitempty"`
	Unverified        int      `json:"unverified_citations"`
	DurationMs        int64    `json:"duration_ms"`
	OutputTokens      int      `json:"output_tokens"`
	ContextTokens     int      `json:"context_tokens"`
	Answer            string   `json:"answer,omitempty"`
}

// Summary aggregates the cases of one target; means skip cases where a metric does not apply.
type Summary struct {
	Target            Target       `json:"target"`
	Label             string       `json:"label"`
	Cases             []CaseResult `json:"cases"`
	Errors            int          `json:"errors"`
	RetrievalRecall   float64      `json:"retrieval_recall"`
	CitationRecall    float64      `json:"citation_recall"`
	CitationPrecision float64      `json:"citation_precision"`
	FactCoverage      float64      `json:"fact_coverage"`
	GapAccuracy       float64      `json:"gap_accuracy"`
	Unverified        int          `json:"unverified_citations"`
	TotalMs           int64        `json:"total_ms"`
}

// Report is the result of a run.
type Report struct {
	Created       time.Time `json:"created"`
	File          string    `json:"file"`
	RetrievalOnly bool      `json:"retrieval_only"`
	Runs          []Summary `json:"runs"`
}

// Asker is the part of the assistant a run uses.
type Asker interface {
	AskModelWith(ctx context.Context, question string, session *conversation.Session, ref *model.ModelRef,
		opts assistant.AskOptions, onToken func(string), onReset func()) (*model.Answer, error)
	RetrieveOnly(ctx context.Context, question string) (*model.Answer, error)
}

// Run answers every case for every target. Failing cases are recorded and the run continues.
// retrievalOnly skips the LLM and measures retrieval only (one run, targets are ignored).
func Run(ctx context.Context, a Asker, s *Suite, file string, targets []Target, retrievalOnly bool) *Report {
	if len(targets) == 0 || retrievalOnly {
		targets = []Target{{}}
	}
	rep := &Report{Created: time.Now().UTC(), File: file, RetrievalOnly: retrievalOnly}
	for _, t := range targets {
		sum := Summary{Target: t, Label: t.Label()}
		if retrievalOnly {
			sum.Label = "retrieval-only"
		}
		for _, c := range s.Cases {
			mode := t.Mode
			if mode == "" {
				mode = c.ModeID
			}
			start := time.Now()
			var ans *model.Answer
			var err error
			if retrievalOnly {
				ans, err = a.RetrieveOnly(ctx, c.Question)
			} else {
				ans, err = a.AskModelWith(ctx, c.Question, nil, t.Model, assistant.AskOptions{ModeID: mode}, nil, nil)
			}
			res := score(c, s.facts[c.ID], ans, retrievalOnly)
			res.DurationMs = time.Since(start).Milliseconds()
			if err != nil {
				res = CaseResult{ID: c.ID, Error: err.Error(), RetrievalRecall: -1, CitationRecall: -1, CitationPrecision: -1, FactCoverage: -1, DurationMs: res.DurationMs}
			}
			sum.Cases = append(sum.Cases, res)
		}
		aggregate(&sum)
		rep.Runs = append(rep.Runs, sum)
	}
	return rep
}

// gapPattern recognizes answers saying that the knowledge base does not contain the answer.
var gapPattern = regexp.MustCompile(`(?i)keine (ausreichenden? |konkreten? |relevanten? )?information(en)?|nicht (direkt |explizit )?(in den|im|in der)[^.]{0,80}(enthalten|erwähnt|beschrieben|vorhanden)|insufficient information|no (relevant )?information|does not (contain|mention)`)

func score(c Case, facts []*regexp.Regexp, ans *model.Answer, retrievalOnly bool) CaseResult {
	res := CaseResult{ID: c.ID, RetrievalRecall: -1, CitationRecall: -1, CitationPrecision: -1, FactCoverage: -1}
	if ans == nil {
		return res
	}
	var delivered, cited []string
	for _, src := range ans.Sources {
		delivered = append(delivered, src.Path)
		if src.Status == model.CitationVerified || src.Status == model.CitationPathOnly {
			cited = append(cited, src.Path)
		}
	}
	if len(c.ExpectSources) > 0 {
		res.RetrievalRecall = coverage(c.ExpectSources, delivered)
	}
	if retrievalOnly {
		return res
	}
	res.Answer = ans.Answer
	if len(c.ExpectSources) > 0 {
		res.CitationRecall = coverage(c.ExpectSources, cited)
		if len(cited) > 0 {
			hits := 0
			for _, p := range cited {
				if matchesAny(p, c.ExpectSources) {
					hits++
				}
			}
			res.CitationPrecision = float64(hits) / float64(len(cited))
		}
	}
	if len(facts) > 0 {
		found := 0
		for i, re := range facts {
			if re.MatchString(ans.Answer) {
				found++
			} else {
				res.MissingFacts = append(res.MissingFacts, c.ExpectFacts[i])
			}
		}
		res.FactCoverage = float64(found) / float64(len(facts))
	}
	if c.ExpectGap {
		ok := gapPattern.MatchString(ans.Answer)
		res.GapOK = &ok
	}
	if ans.CitationCheck != nil {
		res.Unverified = len(ans.CitationCheck.Unverified)
	}
	if ans.Usage != nil {
		res.OutputTokens, res.ContextTokens = ans.Usage.OutputTokens, ans.Usage.ContextTokens
	}
	return res
}

// coverage is the share of expected documents found among paths.
func coverage(expected, paths []string) float64 {
	hits := 0
	for _, e := range expected {
		for _, p := range paths {
			if matches(p, e) {
				hits++
				break
			}
		}
	}
	return float64(hits) / float64(len(expected))
}

func matchesAny(path string, expected []string) bool {
	for _, e := range expected {
		if matches(path, e) {
			return true
		}
	}
	return false
}

// matches compares a delivered path with an expected document by path suffix, case-insensitively.
func matches(path, expected string) bool {
	p := strings.ToLower(filepath.ToSlash(path))
	e := strings.ToLower(filepath.ToSlash(strings.TrimPrefix(expected, "./")))
	return p == e || strings.HasSuffix(p, "/"+e)
}

func aggregate(s *Summary) {
	mean := func(get func(CaseResult) float64) float64 {
		sum, n := 0.0, 0
		for _, c := range s.Cases {
			if v := get(c); v >= 0 && c.Error == "" {
				sum += v
				n++
			}
		}
		if n == 0 {
			return -1
		}
		return sum / float64(n)
	}
	s.RetrievalRecall = mean(func(c CaseResult) float64 { return c.RetrievalRecall })
	s.CitationRecall = mean(func(c CaseResult) float64 { return c.CitationRecall })
	s.CitationPrecision = mean(func(c CaseResult) float64 { return c.CitationPrecision })
	s.FactCoverage = mean(func(c CaseResult) float64 { return c.FactCoverage })
	s.GapAccuracy = mean(func(c CaseResult) float64 {
		if c.GapOK == nil {
			return -1
		}
		if *c.GapOK {
			return 1
		}
		return 0
	})
	for _, c := range s.Cases {
		if c.Error != "" {
			s.Errors++
		}
		s.Unverified += c.Unverified
		s.TotalMs += c.DurationMs
	}
}

// FormatTable renders the summaries as a Markdown table; n/a marks metrics without applicable cases.
func FormatTable(r *Report) string {
	pct := func(v float64) string {
		if v < 0 {
			return "n/a"
		}
		return fmt.Sprintf("%.0f%%", v*100)
	}
	var sb strings.Builder
	sb.WriteString("| Target | Retrieval | Cit. recall | Cit. precision | Facts | Gaps | Unverified | Errors | Time |\n")
	sb.WriteString("|---|---|---|---|---|---|---|---|---|\n")
	for _, s := range r.Runs {
		fmt.Fprintf(&sb, "| %s | %s | %s | %s | %s | %s | %d | %d | %.1f s |\n", s.Label,
			pct(s.RetrievalRecall), pct(s.CitationRecall), pct(s.CitationPrecision), pct(s.FactCoverage),
			pct(s.GapAccuracy), s.Unverified, s.Errors, float64(s.TotalMs)/1000)
	}
	return sb.String()
}

// Regression is a metric of a target that dropped compared with a baseline report.
type Regression struct {
	Label    string  `json:"label"`
	Metric   string  `json:"metric"`
	Baseline float64 `json:"baseline"`
	Current  float64 `json:"current"`
}

// Compare reports metrics that dropped by more than maxDrop (absolute, e.g. 0.05 = 5 points)
// against the run with the same label in the baseline.
func Compare(baseline, current *Report, maxDrop float64) []Regression {
	base := make(map[string]Summary)
	for _, s := range baseline.Runs {
		base[s.Label] = s
	}
	var out []Regression
	for _, s := range current.Runs {
		b, ok := base[s.Label]
		if !ok {
			continue
		}
		for _, m := range []struct {
			name      string
			base, cur float64
		}{
			{"retrieval_recall", b.RetrievalRecall, s.RetrievalRecall},
			{"citation_recall", b.CitationRecall, s.CitationRecall},
			{"citation_precision", b.CitationPrecision, s.CitationPrecision},
			{"fact_coverage", b.FactCoverage, s.FactCoverage},
			{"gap_accuracy", b.GapAccuracy, s.GapAccuracy},
		} {
			if m.base >= 0 && m.cur >= 0 && m.base-m.cur > maxDrop {
				out = append(out, Regression{Label: s.Label, Metric: m.name, Baseline: m.base, Current: m.cur})
			}
		}
	}
	return out
}
