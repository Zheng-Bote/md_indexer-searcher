// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

// Package feedback stores the user's ratings of AI answers in a local JSONL file per vault, outside the
// vault and the index database, and exports them as evaluation cases.
package feedback

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v2"

	"github.com/md-indexer/internal/ai/eval"
	"github.com/md-indexer/internal/vaultdb"
)

// Ratings.
const (
	Up   = "up"
	Down = "down"
)

var (
	// ErrInvalid is returned for entries that fail validation.
	ErrInvalid = errors.New("invalid feedback")
	// ErrNotFound is returned when no entry has the id.
	ErrNotFound = errors.New("feedback not found")

	idPattern = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// Source is a document cited by the rated answer.
type Source struct {
	Path    string `json:"path"`
	Section string `json:"section,omitempty"`
}

// Entry is a rated answer.
type Entry struct {
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	Vault    string    `json:"vault"`
	Rating   string    `json:"rating"`
	Comment  string    `json:"comment,omitempty"`
	Question string    `json:"question"`
	Answer   string    `json:"answer"`
	Intent   string    `json:"intent,omitempty"`
	Model    string    `json:"model,omitempty"`
	Provider string    `json:"provider,omitempty"`
	ModeID   string    `json:"mode_id,omitempty"`
	Sources  []Source  `json:"sources,omitempty"`
}

// Store is the feedback file of one vault.
type Store struct {
	path  string
	vault string
}

// Open returns the feedback store of the vault at dir, or of the index database db if given.
// It does not touch the file system.
func Open(dir, db string) (*Store, error) {
	dataDir, err := vaultdb.UserDataDir()
	if err != nil {
		return nil, err
	}
	path, vault, err := vaultdb.FeedbackPath(dir, db, dataDir)
	if err != nil {
		return nil, err
	}
	return &Store{path: path, vault: vault}, nil
}

// Save appends e and returns it with id, time and vault set. An entry with the id of an earlier one
// replaces it.
func (s *Store) Save(e Entry) (Entry, error) {
	if e.Rating != Up && e.Rating != Down {
		return Entry{}, fmt.Errorf("%w: rating must be %q or %q", ErrInvalid, Up, Down)
	}
	if strings.TrimSpace(e.Question) == "" || strings.TrimSpace(e.Answer) == "" {
		return Entry{}, fmt.Errorf("%w: question and answer are required", ErrInvalid)
	}
	if e.ID == "" {
		id := make([]byte, 6)
		if _, err := rand.Read(id); err != nil {
			return Entry{}, err
		}
		e.ID = hex.EncodeToString(id)
	} else if !idPattern.MatchString(e.ID) {
		return Entry{}, fmt.Errorf("%w: malformed id", ErrInvalid)
	}
	e.Time, e.Vault, e.Comment = time.Now().UTC().Truncate(time.Second), s.vault, strings.TrimSpace(e.Comment)

	line, err := json.Marshal(e)
	if err != nil {
		return Entry{}, err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return Entry{}, err
	}
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return Entry{}, err
	}
	_, err = f.Write(append(line, '\n'))
	if err := errors.Join(err, f.Close()); err != nil {
		return Entry{}, fmt.Errorf("write feedback: %w", err)
	}
	return e, nil
}

// List returns all entries, oldest first; without a feedback file there are none.
func (s *Store) List() ([]Entry, error) {
	data, err := os.ReadFile(s.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read feedback: %w", err)
	}
	entries := []Entry{}
	for i, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var e Entry
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, fmt.Errorf("read feedback %s, line %d: %w", s.path, i+1, err)
		}
		if old := slices.IndexFunc(entries, func(o Entry) bool { return o.ID == e.ID }); old >= 0 {
			entries[old] = e
		} else {
			entries = append(entries, e)
		}
	}
	return entries, nil
}

// Delete removes the entries with these ids from the file, including their earlier versions.
// If an id is unknown, nothing is deleted.
func (s *Store) Delete(ids ...string) error {
	entries, err := s.List()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !slices.ContainsFunc(entries, func(e Entry) bool { return e.ID == id }) {
			return fmt.Errorf("%w: %s", ErrNotFound, id)
		}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	for _, e := range entries {
		if !slices.Contains(ids, e.ID) {
			if err := enc.Encode(e); err != nil {
				return err
			}
		}
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, out.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write feedback: %w", err)
	}
	return os.Rename(tmp, s.path)
}

// ExportCases renders the entries as an evaluation file for manual review. The cited documents of good
// answers become expected sources; bad answers only contribute their question.
func ExportCases(entries []Entry) (string, error) {
	var b strings.Builder
	b.WriteString("# Evaluation cases from rated answers (md-ai feedback export). Review them before use with `md-ai eval`;\n" +
		"# docs/eval.example.yaml describes the fields.\n\ncases:\n")
	for _, e := range entries {
		c := eval.Case{ID: "feedback-" + e.ID, Question: e.Question, ModeID: e.ModeID}
		note := "good answer"
		if e.Rating == Down {
			note = "BAD answer, add what is expected"
		} else {
			for _, src := range e.Sources {
				if p := relative(src.Path, e.Vault); !slices.Contains(c.ExpectSources, p) {
					c.ExpectSources = append(c.ExpectSources, p)
				}
			}
			if len(c.ExpectSources) == 0 {
				note += " without sources, set expect_gap if the vault cannot answer"
			}
		}
		if e.Comment != "" {
			note += ": " + strings.Join(strings.Fields(e.Comment), " ")
		}
		text, err := yaml.Marshal([]eval.Case{c})
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n# %s, %s, %s\n%s", e.Time.Format(time.DateOnly), e.Model, note, text)
	}
	return b.String(), nil
}

// relative returns path below vault, or the file name of a document outside it.
func relative(path, vault string) string {
	if rel, err := filepath.Rel(vault, path); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	return filepath.Base(path)
}
