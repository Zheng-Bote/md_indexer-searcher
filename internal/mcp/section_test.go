// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"strings"
	"testing"
)

func TestExtractMarkdownSection(t *testing.T) {
	doc := strings.Join([]string{
		"# Book Title",
		"",
		"Intro paragraph.",
		"",
		"## Architecture",
		"Overview text.",
		"",
		"### Subcomponent",
		"Details inside subsection.",
		"",
		"```bash",
		"# Not a heading inside backtick fence",
		"## Also not a heading",
		"```",
		"",
		"~~~python",
		"## Not a heading inside tilde fence",
		"~~~",
		"",
		"## Operations",
		"Ops notes here.",
	}, "\n")

	got, ok := extractMarkdownSection(doc, "architecture")
	if !ok {
		t.Fatal("expected section 'architecture' to match case-insensitively")
	}
	if !strings.Contains(got, "### Subcomponent") {
		t.Errorf("expected nested subheading to be included, got:\n%s", got)
	}
	if !strings.Contains(got, "# Not a heading inside backtick fence") {
		t.Errorf("expected fenced code block content to be preserved, got:\n%s", got)
	}
	if strings.Contains(got, "## Operations") {
		t.Errorf("expected extraction to stop before next sibling heading, got:\n%s", got)
	}

	ops, ok := extractMarkdownSection(doc, "## Operations")
	if !ok {
		t.Fatal("expected '## Operations' to normalize and match")
	}
	if !strings.Contains(ops, "Ops notes here.") {
		t.Errorf("unexpected Operations section:\n%s", ops)
	}

	if _, ok := extractMarkdownSection(doc, "Nonexistent"); ok {
		t.Error("expected missing section to return false")
	}
	if _, ok := extractMarkdownSection(doc, "   "); ok {
		t.Error("expected blank target to return false")
	}
}

func TestSliceRunes(t *testing.T) {
	s := "Ärger über Öl und Maß"

	chunk, total, next, truncated := sliceRunes(s, 0, 5)
	if chunk != "Ärger" || total != 21 || next != 5 || !truncated {
		t.Fatalf("unexpected first chunk: chunk=%q total=%d next=%d truncated=%v", chunk, total, next, truncated)
	}

	chunk2, total2, next2, truncated2 := sliceRunes(s, next, 50)
	if chunk2 != " über Öl und Maß" || total2 != 21 || next2 != 21 || truncated2 {
		t.Fatalf("unexpected second chunk: chunk=%q total=%d next=%d truncated=%v", chunk2, total2, next2, truncated2)
	}

	empty, total3, next3, truncated3 := sliceRunes(s, 99, 10)
	if empty != "" || total3 != 21 || next3 != 21 || truncated3 {
		t.Fatalf("unexpected out-of-range slice: chunk=%q total=%d next=%d truncated=%v", empty, total3, next3, truncated3)
	}
}
