// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRESTServer_FoldersAndTags(t *testing.T) {
	_, h := setupTestServer(t)
	get := func(url string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		return rec
	}

	var folders struct {
		Data struct {
			Folders []struct {
				Path      string
				Documents int
			}
		}
	}
	rec := get("/api/folders")
	if err := json.NewDecoder(rec.Body).Decode(&folders); err != nil || rec.Code != http.StatusOK || folders.Data.Folders == nil {
		t.Fatalf("GET /api/folders: %d %v %+v", rec.Code, err, folders)
	}

	var tags struct {
		Data struct {
			Tags []struct {
				Name      string
				Documents int
			}
		}
	}
	rec = get("/api/tags?min_documents=1")
	if err := json.NewDecoder(rec.Body).Decode(&tags); err != nil || rec.Code != http.StatusOK || tags.Data.Tags == nil {
		t.Fatalf("GET /api/tags: %d %v %+v", rec.Code, err, tags)
	}
	for _, bad := range []string{"0", "x"} {
		if rec := get("/api/tags?min_documents=" + bad); rec.Code != http.StatusBadRequest {
			t.Errorf("min_documents=%s: %d, want 400", bad, rec.Code)
		}
	}
}
