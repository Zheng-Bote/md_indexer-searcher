// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/assistant"
	"github.com/md-indexer/internal/ai/conversation"
	"github.com/md-indexer/internal/ai/model"
)

const suiteYAML = `cases:
  - id: auth
    question: "Welche Komponenten nutzt der AuthService?"
    expect_sources: ["AuthService.md", "UserDatabase.md"]
    expect_facts: ["UserDatabase", "TokenSigner", "Ed25519"]
  - id: gap
    question: "Wie konfiguriere ich Kubernetes?"
    expect_gap: true
  - id: broken
    question: "Fehlerfall"
`

func writeSuite(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "eval.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// fakeAsker answers per question; it records the mode of each call.
type fakeAsker struct {
	modes []string
}

func (f *fakeAsker) AskModelWith(_ context.Context, q string, _ *conversation.Session, _ *model.ModelRef, opts assistant.AskOptions, _ func(string), _ func()) (*model.Answer, error) {
	f.modes = append(f.modes, opts.ModeID)
	switch {
	case strings.Contains(q, "AuthService"):
		return &model.Answer{
			Answer: "Der AuthService nutzt die UserDatabase und den TokenSigner [Doc: /v/AuthService.md].",
			Sources: []model.SourceCitation{
				{Path: "/v/AuthService.md", Status: model.CitationVerified},
				{Path: "/v/TokenSigner.md", Status: model.CitationVerified},
				{Path: "/v/UserDatabase.md", Status: model.CitationContext},
			},
			CitationCheck: &model.CitationCheck{Unverified: []model.CitationRef{{Path: "x.md"}}},
			Usage:         &model.Usage{OutputTokens: 42, ContextTokens: 900},
		}, nil
	case strings.Contains(q, "Kubernetes"):
		return &model.Answer{Answer: "Es gibt keine Informationen dazu im Wissenskontext."}, nil
	}
	return nil, errors.New("provider down")
}

func (f *fakeAsker) RetrieveOnly(_ context.Context, q string) (*model.Answer, error) {
	if strings.Contains(q, "AuthService") {
		return &model.Answer{Sources: []model.SourceCitation{{Path: "/v/AuthService.md", Status: model.CitationContext}}}, nil
	}
	return &model.Answer{}, nil
}

func TestRun(t *testing.T) {
	path := writeSuite(t, suiteYAML)
	s, err := LoadSuite(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &fakeAsker{}
	targets := []Target{{Model: &model.ModelRef{Provider: "ollama", Name: "m1"}}, {Model: &model.ModelRef{Provider: "ollama", Name: "m1"}, Mode: "short"}}
	rep := Run(context.Background(), a, s, path, targets, false)

	if len(rep.Runs) != 2 || rep.Runs[1].Label != "ollama/m1 +short" || len(a.modes) != 6 || a.modes[3] != "short" {
		t.Fatalf("unexpected runs %+v, modes %v", rep.Runs, a.modes)
	}
	auth, gap, broken := rep.Runs[0].Cases[0], rep.Runs[0].Cases[1], rep.Runs[0].Cases[2]
	if auth.RetrievalRecall != 1 || auth.CitationRecall != 0.5 || auth.CitationPrecision != 0.5 {
		t.Errorf("auth source metrics: %+v", auth)
	}
	if auth.FactCoverage < 0.66 || auth.FactCoverage > 0.67 || len(auth.MissingFacts) != 1 || auth.MissingFacts[0] != "Ed25519" {
		t.Errorf("auth facts: %v missing %v", auth.FactCoverage, auth.MissingFacts)
	}
	if auth.Unverified != 1 || auth.OutputTokens != 42 || auth.ContextTokens != 900 {
		t.Errorf("auth details: %+v", auth)
	}
	if gap.GapOK == nil || !*gap.GapOK || gap.RetrievalRecall != -1 {
		t.Errorf("gap case: %+v", gap)
	}
	if broken.Error != "provider down" {
		t.Errorf("errors must be recorded per case: %+v", broken)
	}

	sum := rep.Runs[0]
	if sum.Errors != 1 || sum.RetrievalRecall != 1 || sum.GapAccuracy != 1 || sum.Unverified != 1 {
		t.Errorf("summary: %+v", sum)
	}
	table := FormatTable(rep)
	if !strings.Contains(table, "| ollama/m1 | 100% | 50% | 50% | 67% | 100% | 1 | 1 |") {
		t.Errorf("unexpected table:\n%s", table)
	}
}

func TestRun_RetrievalOnly(t *testing.T) {
	path := writeSuite(t, suiteYAML)
	s, _ := LoadSuite(path)
	rep := Run(context.Background(), &fakeAsker{}, s, path, []Target{{Mode: "ignored"}}, true)
	if len(rep.Runs) != 1 || rep.Runs[0].Label != "retrieval-only" || rep.Runs[0].RetrievalRecall != 0.5 {
		t.Fatalf("unexpected retrieval-only report %+v", rep.Runs)
	}
	if c := rep.Runs[0].Cases[0]; c.FactCoverage != -1 || c.Answer != "" {
		t.Errorf("retrieval-only must not score answers: %+v", c)
	}
}

func TestCompare(t *testing.T) {
	base := &Report{Runs: []Summary{{Label: "a", FactCoverage: 0.9, RetrievalRecall: 1, CitationRecall: -1}}}
	cur := &Report{Runs: []Summary{{Label: "a", FactCoverage: 0.8, RetrievalRecall: 0.98, CitationRecall: 0.5}, {Label: "new", FactCoverage: 0}}}
	got := Compare(base, cur, 0.05)
	if len(got) != 1 || got[0].Metric != "fact_coverage" || got[0].Baseline != 0.9 {
		t.Errorf("expected only the fact coverage drop beyond 5 points, got %+v", got)
	}
}

func TestLoadSuite_Validation(t *testing.T) {
	for name, content := range map[string]string{
		"empty":     "cases: []",
		"no id":     "cases:\n  - question: x",
		"duplicate": "cases:\n  - {id: a, question: x}\n  - {id: a, question: y}",
		"bad regex": "cases:\n  - {id: a, question: x, expect_facts: ['(']}",
	} {
		if _, err := LoadSuite(writeSuite(t, content)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestLoadSuite_ShippedExample(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	if _, err := LoadSuite(filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "eval.example.yaml")); err != nil {
		t.Fatal(err)
	}
}

func TestMatches(t *testing.T) {
	for _, tc := range []struct {
		path, expected string
		want           bool
	}{
		{"/vault/docs/adr/001.md", "docs/adr/001.md", true},
		{"/vault/AuthService.md", "authservice.md", true},
		{"/vault/NotAuthService.md", "AuthService.md", false},
	} {
		if got := matches(tc.path, tc.expected); got != tc.want {
			t.Errorf("matches(%q, %q) = %v", tc.path, tc.expected, got)
		}
	}
}

func TestGapPattern(t *testing.T) {
	for _, a := range []string{
		"Es gibt keine ausreichende Information in der Wissensbasis.",
		"Die bereitgestellten Dokumente enthalten keine Informationen zur Konfiguration.",
		"Das wird nicht direkt in den bereitgestellten Quellen erwähnt.",
		"There is insufficient information in the knowledge base.",
	} {
		if !gapPattern.MatchString(a) {
			t.Errorf("not recognized as gap answer: %q", a)
		}
	}
	if gapPattern.MatchString("Der AuthService nutzt die UserDatabase.") {
		t.Error("regular answer recognized as gap")
	}
}
