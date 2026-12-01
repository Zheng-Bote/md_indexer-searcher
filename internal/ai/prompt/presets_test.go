// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package prompt

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/model"
)

func writePresets(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "prompts.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadPresets(t *testing.T) {
	path := writePresets(t, `
prompts:
  - {id: adr-review, label: "ADR prüfen", kind: mode, system_append: "Highlight rationale."}
  - {id: depends-on, label: "Abhängig", kind: template, template: "Was hängt von {{topic}} ab?", vars: [topic]}
  - {id: adr-review, label: "Duplikat", kind: mode, system_append: "x"}
  - {id: "Bad ID", label: "x", kind: mode, system_append: "x"}
  - {id: no-text, label: "x", kind: mode}
  - {id: missing-var, label: "x", kind: template, template: "{{a}} und {{b}}", vars: [a]}
  - {id: unused-var, label: "x", kind: template, template: "{{a}}", vars: [a, b]}
  - {id: weird, label: "x", kind: other}
`)
	c, err := LoadPresets(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Presets) != 2 || c.Presets[0].ID != "adr-review" || c.Presets[1].ID != "depends-on" {
		t.Fatalf("expected the two valid presets, got %+v", c.Presets)
	}
	if c.Presets[0].Source != "global" {
		t.Errorf("source = %q", c.Presets[0].Source)
	}
	if len(c.Errors) != 6 {
		t.Fatalf("expected 6 errors, got %d: %v", len(c.Errors), c.Errors)
	}
	for _, want := range []string{"duplicate id", "id must be", "system_append", "{{b}} is not listed", `var "b" is not used`, "unknown kind"} {
		if !strings.Contains(strings.Join(c.Errors, "\n"), want) {
			t.Errorf("errors do not mention %q: %v", want, c.Errors)
		}
	}
	if _, ok := c.Mode("adr-review"); !ok {
		t.Error("adr-review should be a mode")
	}
	if _, ok := c.Mode("depends-on"); ok {
		t.Error("a template is not a mode")
	}
}

func TestLoadPresets_MissingAndInvalidFile(t *testing.T) {
	c, err := LoadPresets(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil || len(c.Presets) != 0 {
		t.Errorf("missing file: %+v, %v", c, err)
	}
	if _, err := LoadPresets(writePresets(t, "prompts: [unclosed")); err == nil {
		t.Error("expected an error for invalid YAML")
	}
}

func TestLoadPresets_ShippedExample(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	c, err := LoadPresets(filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "prompts.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Errors) != 0 || len(c.Presets) < 3 {
		t.Errorf("example must be valid: %d presets, errors %v", len(c.Presets), c.Errors)
	}
}

func TestPlaceholders(t *testing.T) {
	if got := strings.Join(Placeholders("{{a}} vs {{ b }} and {{a}}"), ","); got != "a,b" {
		t.Errorf("Placeholders = %q", got)
	}
}

func TestBuildPromptWithMode(t *testing.T) {
	sys, _ := BuildPromptWith("Q?", "ctx", model.IntentADR, Options{ModeInstructions: "Answer as a table."})
	base, _ := BuildPrompt("Q?", "ctx", model.IntentADR)
	if !strings.HasPrefix(sys, base) {
		t.Error("mode instructions must only be appended to the unchanged base prompt and intent note")
	}
	if !strings.HasSuffix(sys, "Answer as a table.") || !strings.Contains(sys, "rules above always take precedence") {
		t.Errorf("unexpected system prompt tail: %q", sys[len(base):])
	}
	if same, _ := BuildPromptWith("Q?", "ctx", model.IntentADR, Options{ModeInstructions: "  "}); same != base {
		t.Error("an empty mode must not change the prompt")
	}
}

func TestLoadPresets_Scope(t *testing.T) {
	path := writePresets(t, `
prompts:
  - id: adr-review
    label: "ADR prüfen"
    kind: mode
    system_append: "Highlight rationale."
    scope:
      paths: ["docs/adr/**"]
      tags: [security]
  - {id: empty-scope, label: "x", kind: mode, system_append: "x", scope: {paths: []}}
  - {id: bad-glob, label: "x", kind: mode, system_append: "x", scope: {paths: ["docs/[ab]"]}}
  - {id: template-scope, label: "x", kind: template, template: "x", scope: {tags: [a]}}
`)
	c, err := LoadPresets(path)
	if err != nil {
		t.Fatal(err)
	}
	mode, ok := c.Mode("adr-review")
	if !ok || mode.Scope == nil || mode.Scope.Paths[0] != "docs/adr/**" || mode.Scope.Tags[0] != "security" {
		t.Fatalf("scope not loaded: %+v", mode)
	}
	if len(c.Presets) != 1 || len(c.Errors) != 3 {
		t.Fatalf("expected 1 valid preset and 3 errors, got %+v / %v", c.Presets, c.Errors)
	}
	for _, want := range []string{"scope needs paths or tags", "only *, ** and ?", "only supported for modes"} {
		if !strings.Contains(strings.Join(c.Errors, "\n"), want) {
			t.Errorf("errors do not mention %q: %v", want, c.Errors)
		}
	}
}
