// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package citations

import (
	"testing"
)

func TestExtractCitations(t *testing.T) {
	text := `According to [Doc: docs/adr/001-sqlite.md#Context], we use SQLite.
Also see [Doc: docs/components/parser.md] for details.`

	citations := ExtractCitations(text)
	if len(citations) != 2 {
		t.Fatalf("expected 2 citations, got %d", len(citations))
	}

	if citations[0].Path != "docs/adr/001-sqlite.md" || citations[0].Section != "Context" {
		t.Errorf("unexpected citation 0: %+v", citations[0])
	}

	if citations[1].Path != "docs/components/parser.md" || citations[1].Section != "" {
		t.Errorf("unexpected citation 1: %+v", citations[1])
	}
}

func TestExtractCitations_Empty(t *testing.T) {
	citations := ExtractCitations("No citations here.")
	if len(citations) != 0 {
		t.Errorf("expected 0 citations, got %d", len(citations))
	}
}

func TestExtractCitations_ContextLabelForm(t *testing.T) {
	text := `Rootless needs care [Doc: /vault/podman.md > Rootless: funktioniert, aber ...].
Same section [Doc: /vault/podman.md#Rootless: funktioniert, aber ...], nested label [Doc: /vault/a.md > Setup > Run],
and a path with a plain ">" [Doc: /vault/a>b.md].`

	got := ExtractCitations(text)
	want := []struct{ path, section string }{
		{"/vault/podman.md", "Rootless: funktioniert, aber ..."},
		{"/vault/a.md", "Setup > Run"},
		{"/vault/a>b.md", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d deduplicated citations, got %+v", len(want), got)
	}
	for i, w := range want {
		if got[i].Path != w.path || got[i].Section != w.section {
			t.Errorf("citation %d = %+v, want %s # %s", i, got[i], w.path, w.section)
		}
	}
}

func TestExtractCitations_NumberedReferences(t *testing.T) {
	text := `A [Source: 5], B [Source 2], C [Source [3]], D [Doc: 1#Setup], E [Doc: docs/a.md#X], F [Source: 5].`

	got := ExtractCitations(text)
	want := []struct{ path, section string }{
		{"5", ""}, {"2", ""}, {"3", ""}, {"1", "Setup"}, {"docs/a.md", "X"},
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d citations in text order, got %+v", len(want), got)
	}
	for i, w := range want {
		if got[i].Path != w.path || got[i].Section != w.section {
			t.Errorf("citation %d = %+v, want %s # %s", i, got[i], w.path, w.section)
		}
	}
}

func TestExtractCitations_SeveralSourcesInOneBracket(t *testing.T) {
	text := `A [Source: 3, 5, 19], B [Sources: 1; 2], C [Source [7], Source [8]],
D [Doc: db.md#User Database, Doc: auth.md#Login, Logout & More; Doc: /v/x.md > Setup, Doc: y.md], E [Source: 3 apples].`

	got := ExtractCitations(text)
	want := []struct{ path, section string }{
		{"3", ""}, {"5", ""}, {"19", ""}, {"1", ""}, {"2", ""}, {"7", ""}, {"8", ""},
		{"db.md", "User Database"}, {"auth.md", "Login, Logout & More"}, {"/v/x.md", "Setup"}, {"y.md", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d citations, got %+v", len(want), got)
	}
	for i, w := range want {
		if got[i].Path != w.path || got[i].Section != w.section {
			t.Errorf("citation %d = %+v, want %s # %s", i, got[i], w.path, w.section)
		}
	}
}

func TestBlockNumber(t *testing.T) {
	for in, want := range map[string]int{"1": 1, "12": 12, "0": 0, "": 0, "a1": 0, "docs/1.md": 0, "12345": 0} {
		n, ok := BlockNumber(in)
		if n != want || ok != (want > 0) {
			t.Errorf("BlockNumber(%q) = %d, %v; want %d", in, n, ok, want)
		}
	}
}
