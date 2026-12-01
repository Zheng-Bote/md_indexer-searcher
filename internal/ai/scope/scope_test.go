// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package scope

import (
	"testing"

	"github.com/md-indexer/internal/ai/model"
)

func TestMatcher_Paths(t *testing.T) {
	const doc = "/Volumes/Data/vault/docs/adr/0001-Use-SQLite.md"
	for _, tc := range []struct {
		pattern string
		want    bool
	}{
		{"docs/adr/**", true},
		{"docs/adr", true},              // folder without wildcard
		{"docs/adr/", true},             // trailing slash
		{"adr/*.md", true},              // matches at a folder boundary
		{"DOCS/ADR/*", true},            // case-insensitive
		{"docs/*.md", false},            // * stays within one folder
		{"docs/**/*.md", true},          // ** spans folders
		{"**/0001-*.md", true},          // leading **
		{"docs/ad", false},              // no partial folder names
		{"r/0001-use-sqlite.md", false}, // no partial folder names
		{"0001-use-sqlite.md", true},    // file name
		{"/Volumes/Data/vault/docs/**", true},
		{"/vault/docs/**", false}, // absolute patterns match from the root only
		{"docs/adr/000?-*.md", true},
	} {
		m, err := Compile([]model.Scope{{Paths: []string{tc.pattern}}})
		if err != nil {
			t.Fatalf("%s: %v", tc.pattern, err)
		}
		if got := m.Match(doc, nil); got != tc.want {
			t.Errorf("pattern %q: got %v, want %v", tc.pattern, got, tc.want)
		}
	}
}

func TestMatcher_TagsAndIntersection(t *testing.T) {
	m, err := Compile([]model.Scope{
		{Paths: []string{"docs/**", "notes"}, Tags: []string{"#Security", "auth"}},
		{Tags: []string{"reviewed"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		tags []string
		want bool
	}{
		{"/v/docs/a.md", []string{"security", "reviewed"}, true},
		{"/v/notes/b.md", []string{"AUTH", "Reviewed"}, true},
		{"/v/docs/a.md", []string{"security"}, false},              // second scope fails
		{"/v/other/a.md", []string{"security", "reviewed"}, false}, // path fails
		{"/v/docs/a.md", []string{"reviewed"}, false},              // tag of first scope missing
	} {
		if got := m.Match(tc.path, tc.tags); got != tc.want {
			t.Errorf("Match(%q, %v) = %v, want %v", tc.path, tc.tags, got, tc.want)
		}
	}
}

func TestMatcher_InactiveMatchesEverything(t *testing.T) {
	m, err := Compile([]model.Scope{{Paths: []string{" "}, Tags: []string{"#"}}})
	if err != nil {
		t.Fatal(err)
	}
	if m.Active() || !m.Match("/any.md", nil) {
		t.Error("an empty scope must not restrict retrieval")
	}
	var nilMatcher *Matcher
	if nilMatcher.Active() || !nilMatcher.Match("/any.md", nil) {
		t.Error("a nil matcher must not restrict retrieval")
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(model.Scope{}); err == nil {
		t.Error("empty scope must be invalid")
	}
	if err := Validate(model.Scope{Paths: []string{"docs/[ab]"}}); err == nil {
		t.Error("character classes are not supported and must be reported")
	}
	if err := Validate(model.Scope{Paths: []string{"docs/**"}, Tags: []string{"#adr"}}); err != nil {
		t.Errorf("valid scope rejected: %v", err)
	}
}
