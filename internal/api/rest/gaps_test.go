// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/gaps"
	"github.com/md-indexer/internal/search"
)

func TestRESTServer_GapReport(t *testing.T) {
	repo, _ := setupTestServer(t)
	get := func(s *Server, url string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		return rec
	}
	if rec := get(NewServer(search.NewSearchEngine(repo)), "/api/ai/gaps/report"); rec.Code != http.StatusNotImplemented {
		t.Errorf("without AI: %d", rec.Code)
	}
	s := NewServer(search.NewSearchEngine(repo)).WithGapReport(func(ctx context.Context, limit int) (*gaps.Report, error) {
		return gaps.BuildReport(ctx, repo.GetDB(), "", limit)
	})
	if rec := get(s, "/api/ai/gaps/report?limit=1"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id":"orphans"`) {
		t.Errorf("report: %d %s", rec.Code, rec.Body.String())
	}
	if rec := get(s, "/api/ai/gaps/report?limit=x"); rec.Code != http.StatusBadRequest {
		t.Errorf("invalid limit: %d", rec.Code)
	}
}
