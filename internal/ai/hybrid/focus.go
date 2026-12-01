// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

const (
	// maxFocusDocuments limits how many documents are expanded with outline and further sections.
	maxFocusDocuments = 2
	// minRelativeScore drops fused sections of non-focus documents below this share of the best score.
	minRelativeScore = 0.3

	// minTitleTermRunes ignores short query terms when matching document titles.
	minTitleTermRunes = 4
	// maxFocusSections bounds the further sections of one focus document; larger documents (books)
	// contribute only the sections around their fused hits.
	maxFocusSections = 40
	// focusWindow is the number of neighbouring sections taken on each side of a fused hit.
	focusWindow = 2
	// maxOutlineLines and maxOutlineBytes cap the outline of a focus document.
	maxOutlineLines = 120
	maxOutlineBytes = 3000
	// Snippet strategies of focus documents, used by the context builder to order blocks.
	StrategyOutline = "outline"
	StrategyFocus   = "focus"
)

// DocumentTitle identifies an indexed document.
type DocumentTitle struct {
	ID    string
	Path  string
	Title string
}

// FocusSection is one section of a focus document in document order.
type FocusSection struct {
	ID      string
	Heading string
	Level   int
	Content string
}

// DocumentStore lists document titles and the sections of a document.
type DocumentStore interface {
	Titles(ctx context.Context) ([]DocumentTitle, error)
	Sections(ctx context.Context, documentID string) ([]FocusSection, error)
}

// SQLiteDocuments reads titles and sections from knowledge.db.
type SQLiteDocuments struct {
	db *sql.DB
}

// NewSQLiteDocuments creates a DocumentStore backed by knowledge.db.
func NewSQLiteDocuments(db *sql.DB) *SQLiteDocuments {
	return &SQLiteDocuments{db: db}
}

// Titles returns all documents.
func (s *SQLiteDocuments) Titles(ctx context.Context) ([]DocumentTitle, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, path, title FROM documents")
	if err != nil {
		return nil, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()
	var out []DocumentTitle
	for rows.Next() {
		var d DocumentTitle
		if err := rows.Scan(&d.ID, &d.Path, &d.Title); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Sections returns the sections of a document in document order.
func (s *SQLiteDocuments) Sections(ctx context.Context, documentID string) ([]FocusSection, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, heading, COALESCE(level, 0), COALESCE(content, '') FROM sections WHERE document_id = ? ORDER BY rowid", documentID)
	if err != nil {
		return nil, fmt.Errorf("list sections: %w", err)
	}
	defer rows.Close()
	var out []FocusSection
	for rows.Next() {
		var sec FocusSection
		if err := rows.Scan(&sec.ID, &sec.Heading, &sec.Level, &sec.Content); err != nil {
			return nil, err
		}
		out = append(out, sec)
	}
	return out, rows.Err()
}

// selectFocus picks up to maxFocusDocuments documents the question is clearly about:
// the documents whose title shares the most query terms (ADR titles first when preferADR). A single
// shared word only counts for the best fused document, or when it matches exactly and is confirmed by
// a fused hit. Without title matches there is no focus, which keeps unanswerable questions from
// pulling in whole unrelated documents.
func selectFocus(fused []Candidate, titles []DocumentTitle, terms []string, preferADR bool) []DocumentTitle {
	docScore := make(map[string]float64)
	for _, c := range fused {
		docScore[c.DocumentID] += c.FinalScore
	}

	type scored struct {
		doc   DocumentTitle
		match int
		exact []string
		adr   bool
	}
	var all []scored
	// confirmed holds exactly matching title words of documents that are among the fused hits.
	confirmed := make(map[string]bool)
	for _, d := range titles {
		m, exact := titleMatches(d.Title, terms)
		if m == 0 {
			continue
		}
		all = append(all, scored{doc: d, match: m, exact: exact, adr: adrPattern.MatchString(d.Title) || adrPattern.MatchString(d.Path)})
		if docScore[d.ID] > 0 {
			for _, w := range exact {
				confirmed[w] = true
			}
		}
	}
	topDoc := ""
	if len(fused) > 0 {
		topDoc = fused[0].DocumentID
	}
	var matches []scored
	best := 0
	for _, m := range all {
		// A single matching word is weak evidence. It counts if the document is the best hit anyway,
		// or if it matches exactly and a fused hit has that title word ("GeoGallery" confirms
		// "GeoGallery ADR").
		if m.match == 1 && m.doc.ID != topDoc && (len(m.exact) == 0 || !confirmed[m.exact[0]]) {
			continue
		}
		matches = append(matches, m)
		best = max(best, m.match)
	}
	if len(matches) > 0 {
		sort.SliceStable(matches, func(i, j int) bool {
			a, b := matches[i], matches[j]
			if a.match != b.match {
				return a.match > b.match
			}
			if preferADR && a.adr != b.adr {
				return a.adr
			}
			if docScore[a.doc.ID] != docScore[b.doc.ID] {
				return docScore[a.doc.ID] > docScore[b.doc.ID]
			}
			if len(a.doc.Title) != len(b.doc.Title) {
				return len(a.doc.Title) < len(b.doc.Title)
			}
			return a.doc.Path < b.doc.Path
		})
		var out []DocumentTitle
		for _, m := range matches {
			if m.match < best || len(out) >= maxFocusDocuments {
				break
			}
			out = append(out, m.doc)
		}
		return out
	}
	return nil
}

// titleMatches counts query terms (at least minTitleTermRunes long, not purely numeric) that match a
// title word exactly, as a prefix of each other ("scanner"/"scanners", "qwen3"/"qwen38"), or after
// stemming; exact lists the terms equal to a title word.
func titleMatches(title string, terms []string) (n int, exact []string) {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, t := range terms {
		if len([]rune(t)) < minTitleTermRunes || isNumeric(t) {
			continue
		}
		st := stemTerm(t)
		for _, w := range words {
			if len([]rune(w)) < minTitleTermRunes {
				continue
			}
			sw := stemTerm(w)
			if w == t {
				exact = append(exact, t)
			}
			if w == t || st == sw || strings.HasPrefix(w, t) || strings.HasPrefix(t, w) || strings.HasPrefix(sw, st) || strings.HasPrefix(st, sw) {
				n++
				break
			}
		}
	}
	return n, exact
}

// textOnly reports whether a candidate was found by exactly one text source (full text or vector) and
// by no structural source (entity, graph). Such single-source text hits were the noise beside focus
// documents; graph and entity hits are kept, since multi-hop dependencies have only one source by nature.
func textOnly(c Candidate) bool {
	if c.EntityScore > 0 || c.GraphScore > 0 {
		return false
	}
	return (c.FTSScore > 0) != (c.VectorScore > 0)
}

// outline renders the deduplicated headings of a document as an indented list. Long documents keep
// their top heading levels first; the outline is capped at maxOutlineLines and maxOutlineBytes.
func outline(title string, sections []FocusSection) string {
	var shown []FocusSection
	seen := make(map[string]bool)
	minLevel := 0
	for _, s := range sections {
		h := strings.TrimSpace(s.Heading)
		key := strings.ToLower(h)
		if h == "" || key == "overview" || strings.EqualFold(h, title) || seen[key] {
			continue
		}
		seen[key] = true
		shown = append(shown, FocusSection{Heading: h, Level: s.Level})
		if s.Level > 0 && (minLevel == 0 || s.Level < minLevel) {
			minLevel = s.Level
		}
	}
	// Drop the deepest levels until the outline fits, keeping at least the top level.
	for maxLevel := maxHeadingLevel(shown); maxLevel > minLevel && !outlineFits(shown); maxLevel-- {
		kept := shown[:0:0]
		for _, s := range shown {
			if s.Level < maxLevel {
				kept = append(kept, s)
			}
		}
		shown = kept
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Outline of %q (section headings):", title)
	for i, s := range shown {
		indent := ""
		if s.Level > minLevel {
			indent = strings.Repeat("  ", s.Level-minLevel)
		}
		line := fmt.Sprintf("\n%s- %s", indent, s.Heading)
		if i >= maxOutlineLines || sb.Len()+len(line) > maxOutlineBytes {
			fmt.Fprintf(&sb, "\n- … (%d more headings)", len(shown)-i)
			break
		}
		sb.WriteString(line)
	}
	return sb.String()
}

func maxHeadingLevel(sections []FocusSection) int {
	m := 0
	for _, s := range sections {
		m = max(m, s.Level)
	}
	return m
}

// outlineFits estimates whether the headings fit into the outline caps.
func outlineFits(sections []FocusSection) bool {
	if len(sections) > maxOutlineLines {
		return false
	}
	n := 0
	for _, s := range sections {
		n += len(s.Heading) + 2*s.Level + 3
	}
	return n <= maxOutlineBytes
}

// focusSections picks the further sections of a focus document: all of a small document, or for a
// large one the sections around its fused hits (none without hits). Sections already fused are skipped.
func focusSections(sections []FocusSection, fusedIDs map[string]bool) []int {
	var idx []int
	if len(sections) <= maxFocusSections {
		for i := range sections {
			idx = append(idx, i)
		}
	} else {
		take := make(map[int]bool)
		for i, sec := range sections {
			if !fusedIDs[sec.ID] {
				continue
			}
			for j := max(0, i-focusWindow); j <= min(len(sections)-1, i+focusWindow); j++ {
				take[j] = true
			}
		}
		for i := range sections {
			if take[i] {
				idx = append(idx, i)
			}
		}
	}
	var out []int
	for _, i := range idx {
		if fusedIDs[sections[i].ID] || strings.TrimSpace(sections[i].Content) == "" {
			continue
		}
		out = append(out, i)
		if len(out) >= maxFocusSections {
			break
		}
	}
	return out
}
