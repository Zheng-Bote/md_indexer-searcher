// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package docsource

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	root := t.TempDir()
	vault := filepath.Join(root, "vault")
	if err := os.MkdirAll(filepath.Join(vault, "books"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"All_about_Microservices.pdf", "vault/books/local.epub", "tool.sh"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc := filepath.Join(vault, "books", "Microservices.md")

	tests := []struct {
		name         string
		raw          string
		wantName     string
		wantPath     string
		wantURL      string
		wantExists   bool
		wantOpenable bool
	}{
		{"relative outside vault", "../../All_about_Microservices.pdf", "All_about_Microservices.pdf", filepath.Join(root, "All_about_Microservices.pdf"), "", true, true},
		{"same folder", "local.epub", "local.epub", filepath.Join(vault, "books", "local.epub"), "", true, true},
		{"absolute", filepath.Join(root, "All_about_Microservices.pdf"), "All_about_Microservices.pdf", filepath.Join(root, "All_about_Microservices.pdf"), "", true, true},
		{"missing file", "../missing.pdf", "missing.pdf", filepath.Join(vault, "missing.pdf"), "", false, false},
		{"not allowlisted", "../../tool.sh", "tool.sh", filepath.Join(root, "tool.sh"), "", true, false},
		{"directory", "..", "vault", vault, "", false, false},
		{"url", "https://example.org/books/ms.pdf", "ms.pdf", "", "https://example.org/books/ms.pdf", true, true},
		{"url without path", "https://example.org", "example.org", "", "https://example.org", true, true},
		{"quoted inside value (Obsidian)", `"../../All_about_Microservices.pdf"`, "All_about_Microservices.pdf", filepath.Join(root, "All_about_Microservices.pdf"), "", true, true},
		{"single-quoted url", `'https://example.org/a.pdf'`, "a.pdf", "", "https://example.org/a.pdf", true, true},
		{"wikilink same folder", "[[local.epub]]", "local.epub", filepath.Join(vault, "books", "local.epub"), "", true, true},
		{"wikilink relative outside vault with alias", "[[../../All_about_Microservices.pdf|Manual]]", "All_about_Microservices.pdf", filepath.Join(root, "All_about_Microservices.pdf"), "", true, true},
		{"wikilink embed", "![[local.epub]]", "local.epub", filepath.Join(vault, "books", "local.epub"), "", true, true},
		{"wikilink heading", "[[local.epub#page=2]]", "local.epub", filepath.Join(vault, "books", "local.epub"), "", true, true},
		{"wikilink quoted inside value", `"[[../../All_about_Microservices.pdf]]"`, "All_about_Microservices.pdf", filepath.Join(root, "All_about_Microservices.pdf"), "", true, true},
		{"wikilink missing file", "[[missing.pdf]]", "missing.pdf", filepath.Join(vault, "books", "missing.pdf"), "", false, false},
		{"wikilink url", "[[https://example.org/books/ms.pdf]]", "ms.pdf", "", "https://example.org/books/ms.pdf", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Resolve(doc, tt.raw)
			if got == nil {
				t.Fatal("got nil")
			}
			if got.Raw != tt.raw || got.Name != tt.wantName || got.Path != tt.wantPath || got.URL != tt.wantURL ||
				got.Exists != tt.wantExists || got.Openable != tt.wantOpenable {
				t.Errorf("Resolve(%q) = %+v", tt.raw, got)
			}
		})
	}
}

func TestResolveEmpty(t *testing.T) {
	if got := Resolve("/vault/a.md", "  "); got != nil {
		t.Errorf("want nil, got %+v", got)
	}
}

func TestIsOpenableExt(t *testing.T) {
	for name, want := range map[string]bool{"a.PDF": true, "b.mobi": true, "c.exe": false, "d.app": false, "e": false} {
		if got := IsOpenableExt(name); got != want {
			t.Errorf("IsOpenableExt(%q) = %v, want %v", name, got, want)
		}
	}
}
