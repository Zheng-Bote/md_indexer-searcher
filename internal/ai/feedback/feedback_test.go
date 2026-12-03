// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package feedback

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/eval"
)

func TestStore(t *testing.T) {
	s := &Store{path: filepath.Join(t.TempDir(), "feedback", "x.jsonl"), vault: "/v"}
	if got, err := s.List(); err != nil || len(got) != 0 {
		t.Fatalf("empty store: %v, %v", got, err)
	}
	for _, e := range []Entry{
		{Rating: "meh", Question: "q", Answer: "a"},
		{Rating: Up, Question: " ", Answer: "a"},
		{Rating: Up, Question: "q", Answer: "a", ID: "../x"},
	} {
		if _, err := s.Save(e); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: got %v", e, err)
		}
	}

	first, err := s.Save(Entry{Rating: Up, Question: "q1", Answer: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Save(Entry{Rating: Up, Question: "q2", Answer: "a2"})
	if err != nil {
		t.Fatal(err)
	}
	first.Rating, first.Comment = Down, " falsch\n"
	if first, err = s.Save(first); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil || len(got) != 2 || got[0].Rating != Down || got[0].Comment != "falsch" || got[0].Vault != "/v" || got[1].ID != second.ID {
		t.Fatalf("list: %+v, %v", got, err)
	}

	if err := s.Delete(first.ID, "unknown"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
	if err := s.Delete(first.ID); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(s.path); strings.Contains(string(data), "q1") || !strings.Contains(string(data), "q2") {
		t.Errorf("file after delete: %s", data)
	}
}

func TestExportCases(t *testing.T) {
	out, err := ExportCases([]Entry{
		{ID: "1", Vault: "/v", Rating: Up, Question: "Was: \"A\"\n# nutzt?", ModeID: "short", Model: "m",
			Sources: []Source{{Path: "/v/docs/A.md", Section: "X"}, {Path: "/v/docs/A.md"}, {Path: "/other/B.md"}}},
		{ID: "2", Vault: "/v", Rating: Down, Question: "Warum?", Comment: "Quelle\nfehlt", Sources: []Source{{Path: "/v/C.md"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "BAD answer, add what is expected: Quelle fehlt\n") {
		t.Errorf("comment missing:\n%s", out)
	}
	file := filepath.Join(t.TempDir(), "eval.yaml")
	if err := os.WriteFile(file, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	suite, err := eval.LoadSuite(file)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := []eval.Case{
		{ID: "feedback-1", Question: "Was: \"A\"\n# nutzt?", ModeID: "short", ExpectSources: []string{"docs/A.md", "B.md"}},
		{ID: "feedback-2", Question: "Warum?"},
	}
	if !reflect.DeepEqual(suite.Cases, want) {
		t.Errorf("got %+v", suite.Cases)
	}
}
