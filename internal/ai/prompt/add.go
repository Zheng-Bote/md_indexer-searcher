// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package prompt

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/md-indexer/internal/vaultdb"
)

var (
	// ErrDuplicateID is returned when the prompt collection already has an entry with the id.
	ErrDuplicateID = errors.New("id already exists")
	// ErrInvalidTemplate is returned when a new question template fails validation.
	ErrInvalidTemplate = errors.New("invalid template")
)

var (
	promptsKey  = regexp.MustCompile(`(?m)^prompts:`)
	entryIndent = regexp.MustCompile(`(?m)^prompts:[^\n]*\n(?:[ \t]*(?:#[^\n]*)?\r?\n)*( *)- `)
)

// AddTemplate appends a question template to the prompt collection at path, creating the file if
// needed. Existing content is never rewritten, so comments and order are kept. The vars are the
// placeholders used in the template text. Files inside a vault are refused.
func AddTemplate(path, id, label, template string) (Preset, error) {
	p := Preset{ID: id, Label: strings.TrimSpace(label), Kind: KindTemplate, Template: strings.TrimSpace(template)}
	p.Vars = Placeholders(p.Template)
	if err := validate(p); err != nil {
		return Preset{}, fmt.Errorf("%w: %v", ErrInvalidTemplate, err)
	}
	if vault := enclosingVault(path); vault != "" {
		return Preset{}, fmt.Errorf("prompt file %s is inside the vault %s and is not written", path, vault)
	}

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Preset{}, fmt.Errorf("read prompts %s: %w", path, err)
	}
	var added string
	if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
		added = "\n"
	}
	old, err := parsePresets(append(slices.Clone(data), added...))
	if err != nil {
		return Preset{}, fmt.Errorf("parse prompts %s: %w", path, err)
	}
	if slices.ContainsFunc(old, func(o Preset) bool { return o.ID == id }) {
		return Preset{}, fmt.Errorf("%w: %q", ErrDuplicateID, id)
	}

	if !promptsKey.Match(data) {
		added += "prompts:\n"
	}
	indent := "  "
	if m := entryIndent.FindSubmatch(data); m != nil {
		indent = string(m[1])
	}
	added += entryYAML(p, indent)

	// The entry is appended as text; make sure the result reads as the old entries plus the new one.
	got, err := parsePresets(append(slices.Clone(data), added...))
	if err != nil || !reflect.DeepEqual(got, append(slices.Clone(old), p)) {
		return Preset{}, fmt.Errorf("cannot append to %s: `prompts` must be a block list at the end of the file", path)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return Preset{}, err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return Preset{}, err
	}
	_, err = f.WriteString(added)
	if err := errors.Join(err, f.Close()); err != nil {
		return Preset{}, fmt.Errorf("write prompts %s: %w", path, err)
	}
	p.Source = "global"
	return p, nil
}

// entryYAML renders p as a list entry. JSON strings and lists are valid YAML.
func entryYAML(p Preset, indent string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s- id: %s\n", indent, jsonText(p.ID))
	fmt.Fprintf(&b, "%s  label: %s\n", indent, jsonText(p.Label))
	fmt.Fprintf(&b, "%s  kind: %s\n", indent, p.Kind)
	fmt.Fprintf(&b, "%s  template: %s\n", indent, jsonText(p.Template))
	if len(p.Vars) > 0 {
		fmt.Fprintf(&b, "%s  vars: %s\n", indent, jsonText(p.Vars))
	}
	return b.String()
}

func jsonText(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}

// enclosingVault returns the closest folder above path that holds a vault index, or "".
func enclosingVault(path string) string {
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, vaultdb.DirName)); err == nil && info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
