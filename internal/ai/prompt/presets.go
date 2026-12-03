// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package prompt

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v2"

	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/scope"
)

// Preset kinds.
const (
	// KindMode presets append instructions to the system prompt (answer style or role).
	KindMode = "mode"
	// KindTemplate presets are question templates with {{placeholders}} filled in by the client.
	KindTemplate = "template"
)

// Preset is one entry of the prompt collection (prompts.yaml).
type Preset struct {
	ID           string   `json:"id" yaml:"id"`
	Label        string   `json:"label" yaml:"label"`
	Description  string   `json:"description,omitempty" yaml:"description"`
	Kind         string   `json:"kind" yaml:"kind"`
	SystemAppend string   `json:"-" yaml:"system_append"`
	Template     string   `json:"template,omitempty" yaml:"template"`
	Vars         []string `json:"vars,omitempty" yaml:"vars"`
	// Scope restricts retrieval while the mode is active (modes only).
	Scope *model.Scope `json:"scope,omitempty" yaml:"scope"`
	// Source is where the preset comes from; only "global" for now.
	Source string `json:"source" yaml:"-"`
}

// Collection is a loaded prompt file: the valid presets and the problems of the skipped entries.
type Collection struct {
	Presets []Preset `json:"prompts"`
	Errors  []string `json:"errors,omitempty"`
}

var (
	idPattern          = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	placeholderPattern = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_]+)\s*\}\}`)
)

// LoadPresets reads the prompt collection at path. A missing file is an empty collection, not an
// error. Invalid entries are skipped and reported in Collection.Errors; only an unreadable file or
// invalid YAML returns an error.
func LoadPresets(path string) (*Collection, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Collection{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read prompts %s: %w", path, err)
	}
	entries, err := parsePresets(data)
	if err != nil {
		return nil, fmt.Errorf("parse prompts %s: %w", path, err)
	}

	c := &Collection{}
	seen := make(map[string]bool)
	for i, p := range entries {
		p.Source = "global"
		if err := validate(p); err != nil {
			c.Errors = append(c.Errors, fmt.Sprintf("%s: entry %d (%q): %v", path, i+1, p.ID, err))
			continue
		}
		if seen[p.ID] {
			c.Errors = append(c.Errors, fmt.Sprintf("%s: entry %d: duplicate id %q", path, i+1, p.ID))
			continue
		}
		seen[p.ID] = true
		c.Presets = append(c.Presets, p)
	}
	return c, nil
}

// parsePresets reads all entries of a prompt file, including invalid ones.
func parsePresets(data []byte) ([]Preset, error) {
	var file struct {
		Prompts []Preset `yaml:"prompts"`
	}
	err := yaml.Unmarshal(data, &file)
	return file.Prompts, err
}

func validate(p Preset) error {
	if !idPattern.MatchString(p.ID) {
		return errors.New("id must be lowercase letters, digits, '-' or '_' (max 64)")
	}
	if strings.TrimSpace(p.Label) == "" {
		return errors.New("label is required")
	}
	switch p.Kind {
	case KindMode:
		if strings.TrimSpace(p.SystemAppend) == "" {
			return errors.New("mode needs system_append")
		}
	case KindTemplate:
		if strings.TrimSpace(p.Template) == "" {
			return errors.New("template needs template text")
		}
		used := Placeholders(p.Template)
		for _, v := range used {
			if !slices.Contains(p.Vars, v) {
				return fmt.Errorf("placeholder {{%s}} is not listed in vars", v)
			}
		}
		for _, v := range p.Vars {
			if !slices.Contains(used, v) {
				return fmt.Errorf("var %q is not used in the template", v)
			}
		}
	default:
		return fmt.Errorf("unknown kind %q (mode or template)", p.Kind)
	}
	if p.Scope != nil {
		if p.Kind != KindMode {
			return errors.New("scope is only supported for modes")
		}
		if err := scope.Validate(*p.Scope); err != nil {
			return err
		}
	}
	return nil
}

// Placeholders returns the distinct {{name}} placeholders of a template in order of appearance.
func Placeholders(template string) []string {
	var out []string
	for _, m := range placeholderPattern.FindAllStringSubmatch(template, -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

// Mode returns the mode preset with id.
func (c *Collection) Mode(id string) (Preset, bool) {
	for _, p := range c.Presets {
		if p.ID == id && p.Kind == KindMode {
			return p, true
		}
	}
	return Preset{}, false
}
