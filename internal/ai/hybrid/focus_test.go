// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"context"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/model"
)

func TestTitleMatches(t *testing.T) {
	tests := []struct {
		title     string
		query     string
		want      int
		wantExact []string
	}{
		{"Top 10 Container and Image Security Scanners", "Welche Container- und Image-Security-Scanner werden genannt?", 4, []string{"container", "image", "security"}},
		{"GeoGallery ADR", "Aus welchen Komponenten besteht die GeoGallery-Architektur?", 1, []string{"geogallery"}},
		{"Qwen38-27B läuft auf 17 GB bleibt aber zäh", "Wie groß ist Qwen3.8-27B in der 4-Bit-Fassung?", 1, nil},
		{"Desktop app to manage markdown knowledge bases", "Kubernetes-Ingress mit cert-manager", 1, nil},
		{"Linux Security checks", "Kubernetes Ingress", 0, nil},
	}
	for _, tt := range tests {
		n, exact := titleMatches(tt.title, Terms(tt.query))
		if n != tt.want || strings.Join(exact, ",") != strings.Join(tt.wantExact, ",") {
			t.Errorf("titleMatches(%q, %q) = %d, %v; want %d, %v", tt.title, tt.query, n, exact, tt.want, tt.wantExact)
		}
	}
}

func TestSelectFocus(t *testing.T) {
	titles := []DocumentTitle{
		{ID: "gg", Path: "/v/GeoGallery.md", Title: "GeoGallery"},
		{ID: "gg-adr", Path: "/v/GeoGallery ADR.md", Title: "GeoGallery ADR"},
		{ID: "scan", Path: "/v/Top 10 Container and Image Security Scanners.md", Title: "Top 10 Container and Image Security Scanners"},
		{ID: "podman", Path: "/v/podman.md", Title: "systemd in einem Podman-Container"},
		{ID: "desk", Path: "/v/desk.md", Title: "Desktop app to manage markdown knowledge bases"},
		{ID: "qwen", Path: "/v/qwen.md", Title: "Qwen38-27B läuft auf 17 GB bleibt aber zäh"},
	}
	hit := func(ids ...string) []Candidate {
		var out []Candidate
		for i, id := range ids {
			out = append(out, Candidate{DocumentID: id, FinalScore: 1 / float64(i+1)})
		}
		return out
	}
	ids := func(docs []DocumentTitle) string {
		var s []string
		for _, d := range docs {
			s = append(s, d.ID)
		}
		return strings.Join(s, ",")
	}

	tests := []struct {
		name      string
		query     string
		fused     []Candidate
		preferADR bool
		want      string
	}{
		{"most title words win over a single shared word", "Welche Container- und Image-Security-Scanner werden genannt?", hit("podman", "scan"), false, "scan"},
		{"exact word confirmed by a hit, ADR first", "Aus welchen Komponenten besteht die GeoGallery-Architektur?", hit("gg", "podman"), true, "gg-adr,gg"},
		{"without ADR preference the hit comes first", "Aus welchen Komponenten besteht die GeoGallery-Architektur?", hit("gg"), false, "gg,gg-adr"},
		{"single prefix match counts for the best hit", "Wie groß ist Qwen3.8-27B?", hit("qwen", "desk"), false, "qwen"},
		{"single prefix match of a weaker hit does not count", "Kubernetes-Ingress mit cert-manager", hit("podman", "desk"), false, ""},
		{"no title match, no focus", "Wie konfiguriere ich Let's Encrypt?", hit("desk", "desk", "desk"), false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ids(selectFocus(tt.fused, titles, Terms(tt.query), tt.preferADR)); got != tt.want {
				t.Errorf("selectFocus = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOutline(t *testing.T) {
	got := outline("Scanners", []FocusSection{
		{Heading: "Overview", Level: 1},
		{Heading: "Scanners", Level: 1},
		{Heading: "1. Trivy", Level: 2},
		{Heading: "Example", Level: 3},
		{Heading: "2. Grype", Level: 2},
	})
	want := "Outline of \"Scanners\" (all section headings):\n- 1. Trivy\n  - Example\n- 2. Grype"
	if got != want {
		t.Errorf("outline =\n%s\nwant\n%s", got, want)
	}
}

type fakeDocuments struct {
	titles   []DocumentTitle
	sections map[string][]FocusSection
}

func (f fakeDocuments) Titles(ctx context.Context) ([]DocumentTitle, error) { return f.titles, nil }
func (f fakeDocuments) Sections(ctx context.Context, id string) ([]FocusSection, error) {
	return f.sections[id], nil
}

func TestRetrieverFocus(t *testing.T) {
	docs := fakeDocuments{
		titles: []DocumentTitle{
			{ID: "scan", Path: "/v/scanners.md", Title: "Top 10 Container and Image Security Scanners"},
			{ID: "face", Path: "/v/face.md", Title: "Face detection"},
		},
		sections: map[string][]FocusSection{"scan": {
			{ID: "s1", Heading: "1. Trivy", Level: 2, Content: "Trivy scans images."},
			{ID: "s2", Heading: "2. Grype", Level: 2, Content: "Grype matches SBOMs."},
			{ID: "s3", Heading: "Empty", Level: 2},
		}},
	}
	fused := []Candidate{
		{SectionID: "s1", DocumentID: "scan", Path: "/v/scanners.md", FinalScore: 0.02, FTSScore: 3, VectorScore: 0.8},
		{SectionID: "f1", DocumentID: "face", Path: "/v/face.md", FinalScore: 0.015, VectorScore: 0.6},
		{SectionID: "f2", DocumentID: "face", Path: "/v/face.md", FinalScore: 0.014, FTSScore: 1, VectorScore: 0.6},
		{SectionID: "g1", DocumentID: "face", Path: "/v/face.md", FinalScore: 0.013, GraphScore: 1},
	}
	query := "Welche Container- und Image-Security-Scanner werden genannt?"
	plan := RetrievalPlan{QueryType: QueryExploration, UseVectors: true}

	for _, vectors := range []bool{true, false} {
		r := &Retriever{documents: docs}
		if vectors {
			r.vectors = fakeVectors{}
		}
		info := &model.RetrievalPlanInfo{}
		kept, extra, err := r.focus(context.Background(), fused, Terms(query), plan, model.IntentSearch, info)
		if err != nil {
			t.Fatal(err)
		}
		var keptIDs []string
		for _, c := range kept {
			keptIDs = append(keptIDs, c.SectionID)
		}
		// With vectors, the vector-only hit f1 of another document is dropped; f2 (both sources) and
		// g1 (graph) stay. Without vectors, agreement is impossible and nothing is dropped.
		wantKept, wantFiltered := "s1,f2,g1", 1
		if !vectors {
			wantKept, wantFiltered = "s1,f1,f2,g1", 0
		}
		if strings.Join(keptIDs, ",") != wantKept || info.Filtered != wantFiltered {
			t.Errorf("vectors=%v: kept %v, filtered %d; want %s, %d", vectors, keptIDs, info.Filtered, wantKept, wantFiltered)
		}
		if len(info.FocusDocuments) != 1 || info.FocusDocuments[0] != "/v/scanners.md" {
			t.Errorf("vectors=%v: focus documents %v", vectors, info.FocusDocuments)
		}
		// Outline first, then the not yet fused, non-empty section s2.
		if len(extra) != 2 || extra[0].Strategy != StrategyOutline || !strings.Contains(extra[0].Content, "2. Grype") ||
			extra[1].Strategy != StrategyFocus || extra[1].SectionTitle != "2. Grype" || extra[0].Score <= extra[1].Score {
			t.Errorf("vectors=%v: unexpected extra snippets %+v", vectors, extra)
		}
	}
}

type fakeVectors struct{}

func (fakeVectors) Search(ctx context.Context, query string, limit int) ([]Candidate, error) {
	return nil, nil
}
