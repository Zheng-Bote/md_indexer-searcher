// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

// Package scope matches documents against retrieval scopes (folder/file globs and tags).
package scope

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/md-indexer/internal/ai/model"
)

// Matcher decides whether a document lies inside all of a list of scopes.
type Matcher struct {
	scopes []compiled
}

type compiled struct {
	paths []*regexp.Regexp
	// absolute[i] is true when paths[i] came from a pattern starting with '/'.
	absolute []bool
	tags     map[string]bool
}

// Normalize trims patterns and tags, drops empty entries and leading '#' of tags.
func Normalize(s model.Scope) model.Scope {
	var out model.Scope
	for _, p := range s.Paths {
		if p = strings.TrimSpace(p); p != "" {
			out.Paths = append(out.Paths, p)
		}
	}
	for _, t := range s.Tags {
		if t = strings.TrimPrefix(strings.TrimSpace(t), "#"); t != "" {
			out.Tags = append(out.Tags, t)
		}
	}
	return out
}

// Validate reports a scope without conditions or with an invalid pattern.
func Validate(s model.Scope) error {
	s = Normalize(s)
	if s.Empty() {
		return errors.New("scope needs paths or tags")
	}
	for _, p := range s.Paths {
		if _, err := compilePattern(p); err != nil {
			return err
		}
	}
	return nil
}

// Compile builds a matcher for the scopes; a document must match every one of them.
func Compile(scopes []model.Scope) (*Matcher, error) {
	m := &Matcher{}
	for _, s := range scopes {
		s = Normalize(s)
		if s.Empty() {
			continue
		}
		c := compiled{tags: make(map[string]bool, len(s.Tags))}
		for _, p := range s.Paths {
			re, err := compilePattern(p)
			if err != nil {
				return nil, err
			}
			c.paths = append(c.paths, re)
			c.absolute = append(c.absolute, strings.HasPrefix(p, "/"))
		}
		for _, t := range s.Tags {
			c.tags[strings.ToLower(t)] = true
		}
		m.scopes = append(m.scopes, c)
	}
	return m, nil
}

// Active reports whether the matcher restricts anything.
func (m *Matcher) Active() bool {
	return m != nil && len(m.scopes) > 0
}

// Match reports whether a document with this path and these tags lies inside all scopes.
func (m *Matcher) Match(path string, tags []string) bool {
	if !m.Active() {
		return true
	}
	path = strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
	for _, c := range m.scopes {
		if len(c.paths) > 0 && !c.matchPath(path) {
			return false
		}
		if len(c.tags) > 0 && !c.matchTag(tags) {
			return false
		}
	}
	return true
}

// matchPath tries every pattern against every suffix of path that starts at a folder boundary, so
// vault-relative patterns work on absolute document paths without knowing the vault root.
func (c compiled) matchPath(path string) bool {
	for i, re := range c.paths {
		if c.absolute[i] {
			if re.MatchString(path) {
				return true
			}
			continue
		}
		for start := 0; ; {
			if re.MatchString(path[start:]) {
				return true
			}
			next := strings.IndexByte(path[start:], '/')
			if next < 0 {
				break
			}
			start += next + 1
		}
	}
	return false
}

func (c compiled) matchTag(tags []string) bool {
	for _, t := range tags {
		if c.tags[strings.ToLower(strings.TrimPrefix(t, "#"))] {
			return true
		}
	}
	return false
}

// compilePattern turns a glob into an anchored, case-insensitive regular expression:
// `**` matches across folders, `*` and `?` within one path element. A pattern without wildcards
// matches the named file or everything below the named folder.
func compilePattern(p string) (*regexp.Regexp, error) {
	p = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"))
	if p == "" || p == "/" {
		return nil, errors.New("empty path pattern")
	}
	if strings.ContainsAny(p, "[]{}") {
		return nil, fmt.Errorf("path pattern %q: only *, ** and ? are supported", p)
	}
	trimmed := strings.TrimSuffix(strings.TrimPrefix(p, "./"), "/")
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(trimmed); i++ {
		switch ch := trimmed[i]; {
		case ch == '*' && i+1 < len(trimmed) && trimmed[i+1] == '*':
			i++
			if i+1 < len(trimmed) && trimmed[i+1] == '/' {
				i++
				b.WriteString("(?:.*/)?")
			} else {
				b.WriteString(".*")
			}
		case ch == '*':
			b.WriteString("[^/]*")
		case ch == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(ch)))
		}
	}
	if !strings.ContainsAny(trimmed, "*?") {
		b.WriteString("(?:/.*)?")
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, fmt.Errorf("path pattern %q: %w", p, err)
	}
	return re, nil
}
