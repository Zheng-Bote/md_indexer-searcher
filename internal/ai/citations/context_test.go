// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package citations

import (
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/model"
)

func TestContextResolve(t *testing.T) {
	c := NewContext()
	c.Add("/vault/arch/Ingestion Pipeline.md", "Setup & Run")
	c.Add("/vault/arch/Ingestion Pipeline.md", "")
	c.Add("/vault/adr/001-sqlite.md", "Decision")
	c.Add("/vault/a/README.md", "")
	c.Add("/vault/b/README.md", "")

	tests := []struct {
		name, path, section   string
		wantPath, wantSection string
		wantStatus            model.CitationStatus
		wantOK                bool
	}{
		{"exact path and section", "/vault/adr/001-sqlite.md", "Decision", "/vault/adr/001-sqlite.md", "Decision", model.CitationVerified, true},
		{"path without section", "/vault/adr/001-sqlite.md", "", "/vault/adr/001-sqlite.md", "", model.CitationVerified, true},
		{"case, ./ and slug", "./VAULT/ADR/001-sqlite.md/", "## decision", "/vault/adr/001-sqlite.md", "Decision", model.CitationVerified, true},
		{"heading slug", "/vault/arch/Ingestion Pipeline.md", "setup-run", "/vault/arch/Ingestion Pipeline.md", "Setup & Run", model.CitationVerified, true},
		{"relative path suffix", "arch/Ingestion Pipeline.md", "", "/vault/arch/Ingestion Pipeline.md", "", model.CitationVerified, true},
		{"section not delivered", "/vault/adr/001-sqlite.md", "Consequences", "/vault/adr/001-sqlite.md", "Consequences", model.CitationPathOnly, true},
		{"ambiguous suffix", "README.md", "", "", "", "", false},
		{"unknown path", "/vault/hallucinated.md", "Fake", "", "", "", false},
		{"empty path", " ", "", "", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, s, st, ok := c.Resolve(tt.path, tt.section)
			if p != tt.wantPath || s != tt.wantSection || st != tt.wantStatus || ok != tt.wantOK {
				t.Errorf("Resolve(%q, %q) = %q, %q, %q, %v", tt.path, tt.section, p, s, st, ok)
			}
		})
	}
}

func TestSectionKey(t *testing.T) {
	for in, want := range map[string]string{
		"## Setup & Run":  "setup-run",
		"setup-run":       "setup-run",
		"  Setup   Run  ": "setup-run",
		"Ärger über APIs": "ärger-über-apis",
		"":                "",
		"---":             "",
	} {
		if got := SectionKey(in); got != want {
			t.Errorf("SectionKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContextResolve_TitleAndSectionLists(t *testing.T) {
	c := NewContext()
	c.Add("/books/Rust - Konzepte und Praxis (German Edition).md", "15.1.1 Move, Copy, Clone, Borrow")
	c.Add("/books/Rust - Konzepte und Praxis (German Edition).md", "15.1.1.1 Copy")
	c.Add("/books/a/README.md", "")
	c.Add("/books/b/README.md", "")

	p, s, st, ok := c.Resolve("Rust - Konzepte und Praxis (German Edition)", "15.1.1.1 Copy")
	if !ok || p != "/books/Rust - Konzepte und Praxis (German Edition).md" || st != model.CitationVerified || s != "15.1.1.1 Copy" {
		t.Errorf("title citation: %q %q %q %v", p, s, st, ok)
	}
	if _, _, _, ok := c.Resolve("README", ""); ok {
		t.Error("ambiguous title must not resolve")
	}
	// A heading that contains commas matches as a whole and is not split.
	if _, s, st, _ := c.Resolve("/books/Rust - Konzepte und Praxis (German Edition).md", "15.1.1 Move, Copy, Clone, Borrow"); st != model.CitationVerified || s != "15.1.1 Move, Copy, Clone, Borrow" {
		t.Errorf("comma heading: %q %q", s, st)
	}
}

func TestSplitSections(t *testing.T) {
	for in, want := range map[string]string{
		"Chapter 1, Chapter 4, Chapter 7": "Chapter 1|Chapter 4|Chapter 7",
		"1.2; 1.3":                        "1.2|1.3",
		"Setup":                           "",
		"":                                "",
	} {
		if got := strings.Join(SplitSections(in), "|"); got != want {
			t.Errorf("SplitSections(%q) = %q, want %q", in, got, want)
		}
	}
}
