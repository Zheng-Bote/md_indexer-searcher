// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

// Package docsource resolves the `source` frontmatter attribute of a Markdown document, which points
// to the original file (PDF, EPUB, ...) or URL the document was converted from.
package docsource

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/md-indexer/internal/entities"
)

// Key is the frontmatter attribute holding the original source.
const Key = "source"

// openableExts lists the file types a client may open with the OS default application.
// Executables and scripts are deliberately absent.
var openableExts = map[string]bool{
	".pdf": true, ".epub": true, ".mobi": true, ".azw": true, ".azw3": true, ".djvu": true,
	".doc": true, ".docx": true, ".odt": true, ".rtf": true,
	".ppt": true, ".pptx": true, ".odp": true,
	".html": true, ".htm": true, ".txt": true,
}

// IsOpenableExt reports whether name has a file extension on the open allowlist.
func IsOpenableExt(name string) bool {
	return openableExts[strings.ToLower(filepath.Ext(name))]
}

// Resolve resolves raw as seen from the Markdown document at docPath. Relative paths are resolved
// against the document's folder and may point outside the vault. The file is only stat'ed, never read.
// It returns nil when raw is empty.
func Resolve(docPath, raw string) *entities.DocumentSource {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	src := &entities.DocumentSource{Raw: raw}
	raw = stripWikilink(unquote(raw))

	if u, err := url.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		src.URL = raw
		src.Name = path.Base(u.Path)
		if src.Name == "." || src.Name == "/" {
			src.Name = u.Host
		}
		src.Exists = true
		src.Openable = true
		return src
	}

	p := raw
	if !filepath.IsAbs(p) {
		p = filepath.Join(filepath.Dir(docPath), p)
	}
	src.Path = filepath.Clean(p)
	src.Name = filepath.Base(src.Path)
	if info, err := os.Stat(src.Path); err == nil && info.Mode().IsRegular() {
		src.Exists = true
		src.Openable = IsOpenableExt(src.Path)
	}
	return src
}

// unquote strips one pair of surrounding quotes left inside the YAML value, e.g. when Obsidian's property
// editor stores a typed "path" as '"path"'.
func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// stripWikilink extracts the target from an Obsidian wikilink such as "[[book.epub|Alias]]" or
// "![[books/book.pdf#page=2]]". Plain values are returned unchanged.
func stripWikilink(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(s, "![[") && strings.HasSuffix(s, "]]"):
		s = s[3 : len(s)-2]
	case strings.HasPrefix(s, "[[") && strings.HasSuffix(s, "]]"):
		s = s[2 : len(s)-2]
	default:
		return s
	}
	if idx := strings.Index(s, "|"); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.Index(s, "#"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}
