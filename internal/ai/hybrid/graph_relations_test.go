// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package hybrid

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

// legacyRelationQuery is the SQL join that relationEdges replaces (issue #109); it defines the expected edges.
const legacyRelationQuery = `
	SELECT DISTINCT ds.id, dt.id, r.relation_type
	FROM entity_relations r
	LEFT JOIN entities es ON es.id = r.source_entity_id COLLATE NOCASE
	LEFT JOIN entities et ON et.id = r.target_entity_id COLLATE NOCASE
	JOIN documents ds ON ds.id = es.document_id OR ds.title = r.source_entity_id COLLATE NOCASE
	JOIN documents dt ON dt.id = et.document_id OR dt.title = r.target_entity_id COLLATE NOCASE
	WHERE r.relation_type NOT IN ('TAGS', 'ATTACHMENTS')`

func TestRelationEdges_MatchLegacyJoin(t *testing.T) {
	db := setupGraphDB(t, append(pipelineNotes,
		// Case differs from the title "Encryption"; NOCASE resolves it.
		note{title: "Audit", content: "Audit trail.", relations: map[string][]string{"USES": {"encryption"}, "TAGS": {"Package"}}},
		// Points to no note at all.
		note{title: "Orphan", content: "Dangling.", relations: map[string][]string{"USES": {"Missing Note"}}},
	))
	ctx := context.Background()
	// An entity whose ID is not a note title resolves via entities.document_id; a second one defined in
	// "Package" resolves to both its defining note and the note titled like it.
	for _, stmt := range []string{
		`INSERT INTO entities (id, type_id, name, document_id) VALUES ('KeyVault', 'component', 'KeyVault', 'doc-2')`,
		`INSERT INTO entities (id, type_id, name, document_id) VALUES ('Glossary Term', 'component', 'Glossary Term', 'doc-1')`,
		`INSERT INTO entity_relations (source_entity_id, target_entity_id, relation_type) VALUES ('rest delivery', 'keyvault', 'USES')`,
		`INSERT INTO entity_relations (source_entity_id, target_entity_id, relation_type) VALUES ('GLOSSARY TERM', 'Audit', 'RELATION')`,
		`INSERT INTO entity_relations (source_entity_id, target_entity_id, relation_type) VALUES ('Package', 'Audit', 'ATTACHMENTS')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}

	rows, err := db.Query(legacyRelationQuery)
	if err != nil {
		t.Fatal(err)
	}
	var want []edge
	for rows.Next() {
		var e edge
		if err := rows.Scan(&e.source, &e.target, &e.relation); err != nil {
			t.Fatal(err)
		}
		e.weight = relationWeight(e.relation)
		want = append(want, e)
	}
	rows.Close()
	if len(want) < 6 {
		t.Fatalf("test data should produce several edges, got %v", want)
	}

	got, err := NewSQLiteGraph(db).relationEdges(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sortEdges(want)
	sortEdges(got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edges differ from the legacy join\n got: %v\nwant: %v", got, want)
	}
}

func sortEdges(es []edge) {
	sort.Slice(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if a.source != b.source {
			return a.source < b.source
		}
		if a.target != b.target {
			return a.target < b.target
		}
		return a.relation < b.relation
	})
}

func TestSQLiteGraph_SectionsFirstNonEmptyPerDocument(t *testing.T) {
	db := setupGraphDB(t, pipelineNotes[:2])
	for _, stmt := range []string{
		`INSERT INTO sections (id, document_id, heading, level, content) VALUES ('doc-0-empty', 'doc-0', 'Leer', 2, '')`,
		`INSERT INTO sections (id, document_id, heading, level, content) VALUES ('doc-0-second', 'doc-0', 'Zweiter', 2, 'second')`,
		`INSERT INTO sections (id, document_id, heading, level, content) VALUES ('doc-0-third', 'doc-0', 'Dritter', 2, 'third')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	nodes := map[string]*graphNode{"doc-0": {score: 0.5}, "doc-1": {score: 0.4}}
	got, err := NewSQLiteGraph(db).sections(context.Background(), []string{"doc-0", "doc-1"}, nodes)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, c := range got {
		ids = append(ids, c.SectionID)
		if c.GraphScore != nodes[c.DocumentID].score || c.Path == "" {
			t.Errorf("candidate %s lacks score or path: %+v", c.SectionID, c)
		}
	}
	want := []string{"doc-0-overview", "doc-0-second", "doc-1-overview"}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("sections = %v, want %v", ids, want)
	}
}

func TestFoldASCII(t *testing.T) {
	if got := foldASCII("Über ADR-Index"); got != "Über adr-index" {
		t.Errorf("foldASCII must fold ASCII letters only like NOCASE, got %q", got)
	}
}
