// SPDX-License-Identifier: Apache-2.0

package repository

import (
	"context"
	"database/sql"
	"path/filepath"
	"sort"
	"strings"

	"github.com/md-indexer/internal/docsource"
	"github.com/md-indexer/internal/entities"
)

type SearchRepository struct {
	db *sql.DB
}

func NewSearchRepository(repo *SQLiteRepository) *SearchRepository {
	return &SearchRepository{db: repo.GetDB()}
}

func (r *SearchRepository) FindEntityByName(ctx context.Context, name string) (*entities.Entity, error) {
	var ent entities.Entity
	var typeID string
	err := r.db.QueryRowContext(ctx, "SELECT id, type_id, name FROM entities WHERE name = ?", name).Scan(&ent.ID, &typeID, &ent.Name)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	err = r.db.QueryRowContext(ctx, "SELECT name FROM entity_types WHERE id = ?", typeID).Scan(&ent.Type)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, "SELECT property_key, property_value FROM entity_properties WHERE entity_id = ?", ent.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ent.Properties = make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err == nil {
			ent.Properties[k] = v
		}
	}
	return &ent, nil
}

func (r *SearchRepository) FindDocumentByTitle(ctx context.Context, title string) (*entities.Document, error) {
	row := r.db.QueryRowContext(ctx, "SELECT id, path, title FROM documents WHERE title = ?", title)
	var doc entities.Document
	err := row.Scan(&doc.ID, &doc.Path, &doc.Title)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &doc, nil
}

func (r *SearchRepository) GetBacklinks(ctx context.Context, targetDocID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT d.title 
		FROM links l 
		JOIN documents d ON l.source_document_id = d.id 
		WHERE l.target_document_id = ? OR l.target_document_id = (SELECT title FROM documents WHERE id = ?)`, targetDocID, targetDocID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var links []string
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err == nil {
			links = append(links, title)
		}
	}
	return links, nil
}

// DocumentByPath returns the indexed document stored at exactly path, or nil when it is not indexed.
func (r *SearchRepository) DocumentByPath(ctx context.Context, path string) (*entities.DocumentView, error) {
	var doc entities.DocumentView
	var markdown sql.NullString
	err := r.db.QueryRowContext(ctx, "SELECT id, path, title, markdown FROM documents WHERE path = ?", path).
		Scan(&doc.ID, &doc.Path, &doc.Title, &markdown)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	doc.Markdown = markdown.String
	if doc.Links, err = r.resolveLinks(ctx, doc.ID, doc.Path); err != nil {
		return nil, err
	}
	var source string
	err = r.db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE document_id = ? AND key = ? LIMIT 1", doc.ID, docsource.Key).Scan(&source)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	doc.Source = docsource.Resolve(doc.Path, source)
	return &doc, nil
}

// DocumentByTitle resolves a wikilink title case-insensitively as seen from the document at from.
func (r *SearchRepository) DocumentByTitle(ctx context.Context, title, from string) (*entities.DocumentView, error) {
	path, err := r.resolveTitle(ctx, title, from)
	if err != nil || path == "" {
		return nil, err
	}
	return r.DocumentByPath(ctx, path)
}

// resolveTitle picks the document path for title: same folder as from, then shortest path, then alphabetical.
func (r *SearchRepository) resolveTitle(ctx context.Context, title, from string) (string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT path FROM documents WHERE title = ? COLLATE NOCASE", title)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return "", err
		}
		paths = append(paths, p)
	}
	if err := rows.Err(); err != nil || len(paths) == 0 {
		return "", err
	}

	fromDir := filepath.Dir(from)
	sort.Slice(paths, func(i, j int) bool {
		si, sj := filepath.Dir(paths[i]) == fromDir, filepath.Dir(paths[j]) == fromDir
		if si != sj {
			return si
		}
		if len(paths[i]) != len(paths[j]) {
			return len(paths[i]) < len(paths[j])
		}
		return paths[i] < paths[j]
	})
	return paths[0], nil
}

// resolveLinks returns the outgoing wikilink targets of a document that resolve to an indexed document.
func (r *SearchRepository) resolveLinks(ctx context.Context, docID, from string) ([]entities.ResolvedLink, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT DISTINCT target_document_id FROM links WHERE source_document_id = ? ORDER BY target_document_id", docID)
	if err != nil {
		return nil, err
	}
	var targets []string
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			rows.Close()
			return nil, err
		}
		targets = append(targets, target)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	links := []entities.ResolvedLink{}
	for _, target := range targets {
		path, err := r.resolveTitle(ctx, target, from)
		if err != nil {
			return nil, err
		}
		if path != "" {
			links = append(links, entities.ResolvedLink{Target: target, Path: path})
		}
	}
	return links, nil
}

// Stats returns counts of indexed documents, sections, resolved entities, links, and section
// embeddings for embeddingModel (or all embeddings when embeddingModel is empty).
// Note: EmbeddableSections only embeds non-empty sections (WHERE content != ''), so Sections
// counts only non-empty embeddable sections to match EmbeddedSections.
func (r *SearchRepository) Stats(ctx context.Context, embeddingModel string) (*entities.VaultStats, error) {
	var st entities.VaultStats
	st.EmbeddingModel = embeddingModel
	queries := []struct {
		query string
		dest  *int
	}{
		{"SELECT COUNT(*) FROM documents", &st.Documents},
		{"SELECT COUNT(*) FROM sections s JOIN documents d ON d.id = s.document_id WHERE s.content != ''", &st.Sections},
		{"SELECT COUNT(*) FROM entities WHERE type_id != 'unresolved'", &st.Entities},
		{"SELECT COUNT(*) FROM links", &st.Links},
	}
	for _, q := range queries {
		if err := r.db.QueryRowContext(ctx, q.query).Scan(q.dest); err != nil {
			return nil, err
		}
	}
	if embeddingModel != "" {
		base := strings.TrimSuffix(embeddingModel, ":latest")
		err := r.db.QueryRowContext(
			ctx,
			`SELECT COUNT(*) FROM section_embeddings se
			 JOIN sections s ON s.id = se.section_id
			 JOIN documents d ON d.id = s.document_id
			 WHERE s.content != '' AND (se.model = ? OR se.model = ?)`,
			base,
			base+":latest",
		).Scan(&st.EmbeddedSections)
		if err != nil {
			return nil, err
		}
	} else {
		if err := r.db.QueryRowContext(
			ctx,
			`SELECT COUNT(*) FROM section_embeddings se
			 JOIN sections s ON s.id = se.section_id
			 JOIN documents d ON d.id = s.document_id
			 WHERE s.content != ''`,
		).Scan(&st.EmbeddedSections); err != nil {
			return nil, err
		}
	}
	return &st, nil
}

// Folders returns every folder that contains indexed documents (at any depth), relative to the vault
// root, with the number of documents below it, sorted by path. The vault root is the deepest folder
// containing all documents, so no root needs to be configured.
func (r *SearchRepository) Folders(ctx context.Context) ([]entities.FolderCount, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT path FROM documents")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var dirs [][]string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		dir := filepath.ToSlash(filepath.Dir(p))
		dirs = append(dirs, strings.Split(strings.TrimPrefix(dir, "/"), "/"))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(dirs) == 0 {
		return []entities.FolderCount{}, nil
	}

	root := dirs[0]
	for _, d := range dirs[1:] {
		n := 0
		for n < len(root) && n < len(d) && root[n] == d[n] {
			n++
		}
		root = root[:n]
	}
	counts := make(map[string]int)
	for _, d := range dirs {
		for i := len(root) + 1; i <= len(d); i++ {
			counts[strings.Join(d[len(root):i], "/")]++
		}
	}
	out := make([]entities.FolderCount, 0, len(counts))
	for p, n := range counts {
		out = append(out, entities.FolderCount{Path: p, Documents: n})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Path) < strings.ToLower(out[j].Path) })
	return out, nil
}

// Tags returns the tags carried by at least minDocuments documents, most used first. Purely numeric
// tags stem from headings or code, not from tagging, and are left out.
func (r *SearchRepository) Tags(ctx context.Context, minDocuments int) ([]entities.TagCount, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT tag_id, count(*) AS n
		FROM document_tags
		GROUP BY tag_id
		HAVING n >= ?
		ORDER BY n DESC, tag_id COLLATE NOCASE`, max(minDocuments, 1))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []entities.TagCount{}
	for rows.Next() {
		var t entities.TagCount
		if err := rows.Scan(&t.Name, &t.Documents); err != nil {
			return nil, err
		}
		if strings.Trim(t.Name, "0123456789") == "" {
			continue
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
