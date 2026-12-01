// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseFile_SourceFrontmatter(t *testing.T) {
	for name, front := range map[string]string{
		"yaml":         `source: "../All_about_Microservices.pdf"`,
		"quoted key":   `"source": "../All_about_Microservices.pdf"`,
		"json object":  `{"source":"../All_about_Microservices.pdf"}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "Microservices.md")
			if err := os.WriteFile(path, []byte("---\n"+front+"\n---\n# Microservices\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			doc, err := NewParser().ParseFile(path, "doc-1")
			if err != nil {
				t.Fatalf("ParseFile: %v", err)
			}
			if got, _ := doc.Metadata["source"].(string); got != "../All_about_Microservices.pdf" {
				t.Errorf("source = %#v, metadata %+v", doc.Metadata["source"], doc.Metadata)
			}
		})
	}
}
