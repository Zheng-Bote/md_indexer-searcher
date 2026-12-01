// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// relationEdges resolves all entity relations (except TAGS and ATTACHMENTS) to document edges.
//
// An entity name resolves to the document of every entity with that ID and to every document with
// that title, both compared case-insensitively like SQLite's NOCASE (ASCII only). The resolution runs
// in Go on three narrow reads: joining the relations to documents in SQL needs OR conditions that no
// index serves, which took minutes on vaults of whole books (issue #109).
func (g *SQLiteGraph) relationEdges(ctx context.Context) ([]edge, error) {
	byTitle, err := g.documentsByTitle(ctx)
	if err != nil {
		return nil, err
	}
	byEntity, err := g.entityDocuments(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := g.db.QueryContext(ctx, `
		SELECT source_entity_id, target_entity_id, relation_type
		FROM entity_relations
		WHERE relation_type NOT IN ('TAGS', 'ATTACHMENTS')`)
	if err != nil {
		return nil, fmt.Errorf("graph relations: %w", err)
	}
	defer rows.Close()

	resolve := func(name string) []string {
		key := foldASCII(name)
		return union(byEntity[key], byTitle[key])
	}
	seen := make(map[edge]bool)
	var edges []edge
	for rows.Next() {
		var src, dst, relation string
		if err := rows.Scan(&src, &dst, &relation); err != nil {
			return nil, fmt.Errorf("graph relations scan: %w", err)
		}
		targets := resolve(dst)
		if len(targets) == 0 {
			continue
		}
		for _, s := range resolve(src) {
			for _, t := range targets {
				e := edge{source: s, target: t, relation: relation, weight: relationWeight(relation)}
				if !seen[e] {
					seen[e] = true
					edges = append(edges, e)
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("graph relations: %w", err)
	}
	// A stable order keeps the reasoning chain deterministic when two paths score the same.
	sort.Slice(edges, func(i, j int) bool {
		a, b := edges[i], edges[j]
		if a.source != b.source {
			return a.source < b.source
		}
		if a.target != b.target {
			return a.target < b.target
		}
		return a.relation < b.relation
	})
	return edges, nil
}

// documentsByTitle maps each folded title to its document IDs. It reads only id and title, so the
// Markdown stored in the same rows is never loaded.
func (g *SQLiteGraph) documentsByTitle(ctx context.Context) (map[string][]string, error) {
	rows, err := g.db.QueryContext(ctx, `SELECT id, COALESCE(title, '') FROM documents`)
	if err != nil {
		return nil, fmt.Errorf("graph documents: %w", err)
	}
	defer rows.Close()
	out := make(map[string][]string)
	for rows.Next() {
		var id, title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, fmt.Errorf("graph documents scan: %w", err)
		}
		key := foldASCII(title)
		out[key] = append(out[key], id)
	}
	return out, rows.Err()
}

// entityDocuments maps each folded entity ID to the existing documents that define it.
// Indexes without entities.document_id have no such mapping; names then resolve via titles only.
func (g *SQLiteGraph) entityDocuments(ctx context.Context) (map[string][]string, error) {
	rows, err := g.db.QueryContext(ctx, `
		SELECT e.id, d.id
		FROM entities e
		JOIN documents d ON d.id = e.document_id`)
	if err != nil {
		if strings.Contains(err.Error(), "no such column") {
			return nil, nil
		}
		return nil, fmt.Errorf("graph entities: %w", err)
	}
	defer rows.Close()
	out := make(map[string][]string)
	for rows.Next() {
		var entity, doc string
		if err := rows.Scan(&entity, &doc); err != nil {
			return nil, fmt.Errorf("graph entities scan: %w", err)
		}
		key := foldASCII(entity)
		out[key] = append(out[key], doc)
	}
	return out, rows.Err()
}

// foldASCII lower-cases ASCII letters only, matching SQLite's NOCASE collation.
func foldASCII(s string) string {
	b := []byte(s)
	changed := false
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
			changed = true
		}
	}
	if !changed {
		return s
	}
	return string(b)
}

// union returns the distinct IDs of both lists, keeping their order.
func union(a, b []string) []string {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	out := make([]string, 0, len(a)+len(b))
	seen := make(map[string]bool, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, id := range list {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}
