// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package prompt

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddTemplate_KeepsExistingContent(t *testing.T) {
	const entry = "{id: short, label: Kurz, kind: mode, system_append: x}"
	for name, before := range map[string]string{
		"missing file":     "",
		"only comments":    "# my prompts\n",
		"empty list":       "prompts:\n",
		"indented":         "# top\nprompts:\n  # modes\n  - " + entry + " # inline\n  # end\n",
		"not indented":     "prompts:\n- " + entry + "\n",
		"no final newline": "prompts:\n  - id: short\n    label: Kurz\n    kind: mode\n    system_append: |\n      Answer briefly.",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sub", "prompts.yaml")
			if before != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			const text = "Was ist \"{{a}}\": <b> & #c?\nUnd {{b}}?"
			for _, id := range []string{"123", "null"} { // ids YAML would read as other types
				if _, err := AddTemplate(path, id, "Frage: x", text); err != nil {
					t.Fatal(err)
				}
			}
			after, _ := os.ReadFile(path)
			if !strings.HasPrefix(string(after), before) {
				t.Errorf("existing content changed:\n%s", after)
			}
			c, err := LoadPresets(path)
			if err != nil || len(c.Errors) > 0 {
				t.Fatalf("load: %v %v", err, c)
			}
			last := c.Presets[len(c.Presets)-1]
			if last.ID != "null" || last.Template != text || strings.Join(last.Vars, ",") != "a,b" {
				t.Errorf("unexpected entry %+v", last)
			}
		})
	}
}

func TestAddTemplate_Rejects(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prompts.yaml")
	check := func(name, content, id, text string, want error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := AddTemplate(path, id, "L", text)
		if err == nil || (want != nil && !errors.Is(err, want)) {
			t.Errorf("%s: got %v, want %v", name, err, want)
		}
		if after, _ := os.ReadFile(path); string(after) != content {
			t.Errorf("%s: file changed to %q", name, after)
		}
	}
	check("duplicate, even of an invalid entry", "prompts:\n  - {id: a, kind: other}\n", "a", "x", ErrDuplicateID)
	check("invalid id", "", "Ä b", "x", ErrInvalidTemplate)
	check("empty text", "", "a", " ", ErrInvalidTemplate)
	check("other key at the end", "prompts:\n  - {id: b}\nother:\n  - x\n", "a", "x", nil)
	check("flow list", "prompts: []\n", "a", "x", nil)

	if err := os.Mkdir(filepath.Join(dir, ".md_indexer"), 0o700); err != nil {
		t.Fatal(err)
	}
	check("inside a vault", "", "a", "x", nil)
}
