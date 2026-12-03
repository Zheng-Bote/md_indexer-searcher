// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package gaps

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/md-indexer/internal/ai/hybrid"
	"github.com/md-indexer/internal/parser"
)

const (
	// minMentions is the number of documents that must mention a missing document to list it as such;
	// otherwise it is a broken link.
	minMentions = 2
	// proposedDays is how long an ADR may stay "proposed" without a change.
	proposedDays = 90
	// maxFindingDocs caps the documents listed per finding.
	maxFindingDocs = 10
)

// Finding sources.
const (
	SourceIndex = "index"
	SourceLLM   = "llm"
)

// DocRef is an affected document.
type DocRef struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// Finding is one gap: a missing thing (Name) with the documents that mention it, or a document with a
// problem (Name empty).
type Finding struct {
	Name          string   `json:"name,omitempty"`
	Note          string   `json:"note,omitempty"`
	Documents     []DocRef `json:"documents"`
	DocumentCount int      `json:"document_count"`
	// Source is "index" for deterministic findings and "llm" for suggestions of a model.
	Source string `json:"source"`
}

// Category groups findings; Total also counts the findings cut off by the limit.
type Category struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	Total    int       `json:"total"`
	Findings []Finding `json:"findings"`
}

// Report is the knowledge gap report of a whole vault.
type Report struct {
	Documents  int        `json:"documents"`
	Categories []Category `json:"categories"`
}

// Topic is a folder with the titles of its documents.
type Topic struct {
	Name   string
	Titles []string
}

type document struct {
	DocRef
	id       string
	modified time.Time
	status   string
	links    []string
	linked   bool
}

var (
	attachmentPattern = regexp.MustCompile(`(?i)\.(png|jpe?g|gif|svg|webp|avif|bmp|ico|pdf|epub|mp3|mp4|m4a|wav|webm|mov|zip|canvas|base|html?|csv|xlsx?|docx?|pptx?)$`)
	// C++ attributes in text without code formatting look exactly like wikilinks.
	cppAttributes = []string{"nodiscard", "noreturn", "maybe_unused", "fallthrough", "likely", "unlikely", "deprecated", "no_unique_address", "carries_dependency"}
)

// BuildReport checks the index for knowledge gaps without an LLM and without writing anything.
// embeddingModel "" skips the embedding check; limit caps the findings per category (0 = all).
func BuildReport(ctx context.Context, db *sql.DB, embeddingModel string, limit int) (*Report, error) {
	docs, err := loadDocuments(ctx, db)
	if err != nil {
		return nil, err
	}
	missing, broken := resolveLinks(docs)

	var orphans, adrs []Finding
	for _, d := range docs {
		if !d.linked {
			orphans = append(orphans, docFinding(d.DocRef, ""))
		}
		if hybrid.IsADR(d.Title) || hybrid.IsADR(d.Path) {
			if note := adrNote(d); note != "" {
				adrs = append(adrs, docFinding(d.DocRef, note))
			}
		}
	}

	r := &Report{Documents: len(docs)}
	r.add("missing_documents", "Mehrfach erwähnt, aber ohne eigenes Dokument", missing, limit)
	r.add("broken_links", "Links ins Leere", broken, limit)
	r.add("adr_status", "ADRs ohne Entscheidung", adrs, limit)
	if embeddingModel != "" {
		unembedded, err := unembeddedDocuments(ctx, db, embeddingModel)
		if err != nil {
			return nil, err
		}
		r.add("missing_embeddings", "Dokumente mit fehlenden Embeddings", unembedded, limit)
	}
	r.add("orphans", "Dokumente ohne Verknüpfung", orphans, limit)
	return r, nil
}

func (r *Report) add(id, label string, findings []Finding, limit int) {
	c := Category{ID: id, Label: label, Total: len(findings), Findings: findings}
	if limit > 0 && len(findings) > limit {
		c.Findings = findings[:limit]
	}
	if c.Findings == nil {
		c.Findings = []Finding{}
	}
	r.Categories = append(r.Categories, c)
}

// AddSuggestions adds the aspects a model misses per topic, marked as LLM-based.
func (r *Report) AddSuggestions(suggestions []Finding) {
	for i := range suggestions {
		suggestions[i].Source = SourceLLM
		suggestions[i].Documents = []DocRef{}
	}
	r.add("llm", "Vorschläge der KI (nicht aus dem Index belegt)", suggestions, 0)
}

func docFinding(d DocRef, note string) Finding {
	return Finding{Note: note, Documents: []DocRef{d}, DocumentCount: 1, Source: SourceIndex}
}

func adrNote(d *document) string {
	switch strings.ToLower(strings.TrimSpace(d.status)) {
	case "":
		return "kein Status"
	case "proposed", "vorgeschlagen":
		if days := int(time.Since(d.modified).Hours() / 24); days >= proposedDays {
			return fmt.Sprintf("seit %d Tagen unverändert „%s“", days, d.status)
		}
	}
	return ""
}

// loadDocuments reads all documents, sorted by title, with the note titles they refer to in their text
// and in the relations of their front matter.
func loadDocuments(ctx context.Context, db *sql.DB) ([]*document, error) {
	var docs []*document
	byID := make(map[string]*document)
	err := query(ctx, db, func(rows *sql.Rows) error {
		d := &document{}
		var markdown string
		var modified sql.NullTime
		if err := rows.Scan(&d.id, &d.Path, &d.Title, &modified, &d.status, &markdown); err != nil {
			return err
		}
		d.modified = modified.Time
		d.links = parser.LinkTargets(markdown)
		docs = append(docs, d)
		byID[d.id] = d
		return nil
	}, `SELECT d.id, d.path, d.title, d.modified_at,
			COALESCE((SELECT m.value FROM metadata m WHERE m.document_id = d.id AND m.key = 'status' LIMIT 1), ''),
			CASE WHEN instr(d.markdown, '[[') > 0 OR instr(d.markdown, '.md') > 0 THEN d.markdown ELSE '' END
		FROM documents d ORDER BY d.title COLLATE NOCASE, d.path`)
	if err != nil {
		return nil, err
	}
	// LINKS_TO repeats the wikilinks of the text; the other excluded keys do not name notes. Targets
	// after a slash are the last part of a URL, or of a wikilink already found in the text.
	err = query(ctx, db, func(rows *sql.Rows) error {
		var docID, target string
		if err := rows.Scan(&docID, &target); err != nil {
			return err
		}
		if d := byID[docID]; d != nil {
			d.links = append(d.links, target)
		}
		return nil
	}, `SELECT e.document_id, r.target_entity_id FROM entity_relations r JOIN entities e ON e.id = r.source_entity_id
		JOIN documents d ON d.id = e.document_id
		WHERE r.relation_type NOT IN ('LINKS_TO', 'TAGS', 'ALIASES', 'CSSCLASSES', 'ATTACHMENTS')
			AND instr(d.markdown, '/' || r.target_entity_id) = 0`)
	return docs, err
}

// resolveLinks marks documents connected by links and returns the targets without a document:
// those mentioned by several documents, and the rest.
func resolveLinks(docs []*document) (missing, broken []Finding) {
	byTitle := make(map[string][]*document)
	for _, d := range docs {
		key := titleKey(d.Title)
		byTitle[key] = append(byTitle[key], d)
	}
	type mention struct {
		name string
		docs []DocRef
	}
	unresolved := make(map[string]*mention)
	for _, d := range docs {
		seen := make(map[string]bool)
		for _, target := range d.links {
			key := titleKey(target)
			if seen[key] {
				continue
			}
			seen[key] = true
			if targets := byTitle[key]; len(targets) > 0 {
				for _, t := range targets {
					if t != d {
						t.linked, d.linked = true, true
					}
				}
				continue
			}
			if strings.Trim(key, "0123456789") == "" || slices.Contains(cppAttributes, key) || attachmentPattern.MatchString(key) {
				continue
			}
			m := unresolved[key]
			if m == nil {
				m = &mention{name: target}
				unresolved[key] = m
			}
			m.docs = append(m.docs, d.DocRef)
		}
	}
	for _, m := range unresolved {
		f := Finding{Name: m.name, Documents: m.docs[:min(len(m.docs), maxFindingDocs)], DocumentCount: len(m.docs), Source: SourceIndex}
		if len(m.docs) >= minMentions {
			missing = append(missing, f)
		} else {
			broken = append(broken, f)
		}
	}
	order := func(a, b Finding) int {
		return cmp.Or(cmp.Compare(b.DocumentCount, a.DocumentCount), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	}
	slices.SortFunc(missing, order)
	slices.SortFunc(broken, order)
	return missing, broken
}

// titleKey compares titles case-insensitively; macOS file names may hold decomposed umlauts.
func titleKey(title string) string {
	return strings.ToLower(norm.NFC.String(title))
}

func unembeddedDocuments(ctx context.Context, db *sql.DB, embeddingModel string) ([]Finding, error) {
	base := strings.TrimSuffix(embeddingModel, ":latest")
	var out []Finding
	err := query(ctx, db, func(rows *sql.Rows) error {
		var d DocRef
		var n int
		if err := rows.Scan(&d.Path, &d.Title, &n); err != nil {
			return err
		}
		out = append(out, docFinding(d, fmt.Sprintf("%d Abschnitte ohne Embedding", n)))
		return nil
	}, `SELECT d.path, d.title, count(*) FROM sections s JOIN documents d ON d.id = s.document_id
		LEFT JOIN section_embeddings e ON e.section_id = s.id AND e.model IN (?, ?)
		WHERE s.content != '' AND e.section_id IS NULL
		GROUP BY d.id ORDER BY d.title COLLATE NOCASE, d.path`, base, base+":latest")
	return out, err
}

// Topics returns the folders with the most documents (at least three), for suggestions by a model.
func Topics(ctx context.Context, db *sql.DB, maxTopics int) ([]Topic, error) {
	byDir := make(map[string]*Topic)
	err := query(ctx, db, func(rows *sql.Rows) error {
		var path, title string
		if err := rows.Scan(&path, &title); err != nil {
			return err
		}
		dir := filepath.Dir(path)
		if byDir[dir] == nil {
			byDir[dir] = &Topic{Name: filepath.Base(dir)}
		}
		byDir[dir].Titles = append(byDir[dir].Titles, title)
		return nil
	}, "SELECT path, title FROM documents ORDER BY path")
	if err != nil {
		return nil, err
	}
	var out []Topic
	for _, t := range byDir {
		if len(t.Titles) >= 3 {
			out = append(out, *t)
		}
	}
	slices.SortFunc(out, func(a, b Topic) int {
		return cmp.Or(cmp.Compare(len(b.Titles), len(a.Titles)), cmp.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), maxTopics)], nil
}

func query(ctx context.Context, db *sql.DB, scan func(*sql.Rows) error, q string, args ...any) error {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("gap report: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return fmt.Errorf("gap report: %w", err)
		}
	}
	return rows.Err()
}

// Markdown renders the report.
func (r *Report) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Wissenslücken-Bericht\n\n%d Dokumente geprüft.\n", r.Documents)
	for _, c := range r.Categories {
		fmt.Fprintf(&b, "\n## %s (%d)\n\n", c.Label, c.Total)
		if c.Total == 0 {
			b.WriteString("Keine gefunden.\n")
		}
		for _, f := range c.Findings {
			b.WriteString("- " + f.line() + "\n")
		}
		if more := c.Total - len(c.Findings); more > 0 {
			fmt.Fprintf(&b, "- … und %d weitere\n", more)
		}
	}
	return b.String()
}

func (f Finding) line() string {
	var parts []string
	if f.Name != "" {
		parts = append(parts, "**"+f.Name+"**")
	}
	if f.Note != "" && f.Name != "" {
		parts = append(parts, f.Note)
	}
	if len(f.Documents) > 0 {
		docs := make([]string, len(f.Documents))
		for i, d := range f.Documents {
			docs[i] = d.Title
			if f.Name == "" {
				docs[i] += " (`" + d.Path + "`)"
			}
		}
		text := strings.Join(docs, ", ")
		if more := f.DocumentCount - len(f.Documents); more > 0 {
			text += fmt.Sprintf(" und %d weitere", more)
		}
		parts = append(parts, text)
	}
	if f.Note != "" && f.Name == "" {
		parts = append(parts, f.Note)
	}
	return strings.Join(parts, ": ")
}
