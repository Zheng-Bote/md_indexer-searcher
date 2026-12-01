// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package citations

import (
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
