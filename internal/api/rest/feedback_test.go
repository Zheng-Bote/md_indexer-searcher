// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/feedback"
	"github.com/md-indexer/internal/search"
)

func TestRESTServer_Feedback(t *testing.T) {
	home := t.TempDir()
	for _, env := range []string{"HOME", "XDG_DATA_HOME", "LocalAppData"} {
		t.Setenv(env, home)
	}
	store, err := feedback.Open("", filepath.Join(home, "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	repo, _ := setupTestServer(t)
	post := func(s *Server, contentType, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/ai/feedback", strings.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec
	}
	const valid = `{"rating":"up","question":"q","answer":"a","sources":[{"path":"/v/A.md"}]}`
	off := NewServer(search.NewSearchEngine(repo))
	on := NewServer(search.NewSearchEngine(repo)).WithFeedback(store)
	for _, c := range []struct {
		server            *Server
		contentType, body string
		status            int
	}{
		{off, "application/json", valid, http.StatusNotImplemented},
		{on, "text/plain", valid, http.StatusUnsupportedMediaType},
		{on, "application/json", `{`, http.StatusBadRequest},
		{on, "application/json", `{"rating":"x","question":"q","answer":"a"}`, http.StatusBadRequest},
		{on, "application/json", valid, http.StatusOK},
	} {
		if rec := post(c.server, c.contentType, c.body); rec.Code != c.status {
			t.Errorf("%s %s: got %d, want %d", c.contentType, c.body, rec.Code, c.status)
		}
	}
	if got, err := store.List(); err != nil || len(got) != 1 || got[0].Sources[0].Path != "/v/A.md" {
		t.Errorf("stored: %+v, %v", got, err)
	}
}
