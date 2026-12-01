// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package citations

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/md-indexer/internal/ai/model"
)

// Context indexes the documents and sections delivered to the model, so that citations can be matched
// against them with tolerance for small deviations (case, `./`, trailing slashes, relative paths,
// heading slugs).
type Context struct {
	// paths maps normalized paths to the path as delivered.
	paths map[string]string
	// sections maps delivered paths to their section keys and section titles as delivered.
	sections map[string]map[string]string
}

// NewContext creates an empty context index.
func NewContext() *Context {
	return &Context{paths: map[string]string{}, sections: map[string]map[string]string{}}
}

// Add registers a delivered document and, if non-empty, one of its sections.
func (c *Context) Add(path, section string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	n := normalizePath(path)
	if _, ok := c.paths[n]; !ok {
		c.paths[n] = path
	}
	canon := c.paths[n]
	if c.sections[canon] == nil {
		c.sections[canon] = map[string]string{}
	}
	if key := SectionKey(section); key != "" {
		if _, ok := c.sections[canon][key]; !ok {
			c.sections[canon][key] = section
		}
	}
}

// Resolve matches a cited path and section against the context. It returns the delivered path and
// section title, and ok=false when the document was not delivered. A citation without section is
// verified by its path alone.
func (c *Context) Resolve(path, section string) (canonPath, canonSection string, status model.CitationStatus, ok bool) {
	canonPath, ok = c.lookupPath(path)
	if !ok {
		return "", "", "", false
	}
	key := SectionKey(section)
	if key == "" {
		return canonPath, "", model.CitationVerified, true
	}
	if title, found := c.sections[canonPath][key]; found {
		return canonPath, title, model.CitationVerified, true
	}
	return canonPath, section, model.CitationPathOnly, true
}

// lookupPath finds a delivered path equal to path after normalization, the single delivered path that
// ends with it at a folder boundary (the model cited a relative path), or the single delivered path
// whose file name without extension equals it (the model cited the document title).
func (c *Context) lookupPath(path string) (string, bool) {
	n := normalizePath(path)
	if n == "" {
		return "", false
	}
	if canon, ok := c.paths[n]; ok {
		return canon, true
	}
	match := ""
	for norm, canon := range c.paths {
		if strings.HasSuffix(norm, "/"+n) {
			if match != "" {
				return "", false // ambiguous
			}
			match = canon
		}
	}
	if match != "" {
		return match, true
	}
	// Models also cite a document by its title, which is the file name without extension.
	for norm, canon := range c.paths {
		if strings.TrimSuffix(filepath.Base(norm), filepath.Ext(norm)) == n {
			if match != "" {
				return "", false // ambiguous
			}
			match = canon
		}
	}
	return match, match != ""
}

// SplitSections splits a cited section that lists several sections ("Chapter 1, Chapter 4" or
// "1.2; 1.3") into its parts. It returns nil when there is only one part.
func SplitSections(section string) []string {
	parts := strings.FieldsFunc(section, func(r rune) bool { return r == ',' || r == ';' })
	if len(parts) < 2 {
		return nil
	}
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func normalizePath(p string) string {
	p = filepath.ToSlash(strings.TrimSpace(p))
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	p = strings.TrimRight(p, "/")
	return strings.ToLower(p)
}

// SectionKey reduces a heading to a slug so that "## Setup & Run", "setup-run" and "Setup  Run" match.
func SectionKey(s string) string {
	s = strings.TrimLeft(strings.TrimSpace(s), "#")
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}
