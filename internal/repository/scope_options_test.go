// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package repository

import (
	"context"
	"reflect"
	"testing"

	"github.com/md-indexer/internal/entities"
)

func TestSearchRepository_FoldersAndTags(t *testing.T) {
	repo, err := NewSQLiteRepository(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	for _, d := range []*entities.Document{
		{ID: "a", Path: "/v/eBooks/Rust/md/Rust.md", Title: "Rust", Tags: []string{"rust", "Lang", "2024"}},
		{ID: "b", Path: "/v/eBooks/Rust/md/Tauri.md", Title: "Tauri", Tags: []string{"rust", "2024"}},
		{ID: "c", Path: "/v/eBooks/CPP/md/Cpp.md", Title: "Cpp", Tags: []string{"lang", "cpp"}},
		{ID: "d", Path: "/v/eBooks/Readme.md", Title: "Readme"},
	} {
		if err := repo.UpsertDocument(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	sr := NewSearchRepository(repo)

	folders, err := sr.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []entities.FolderCount{{Path: "CPP", Documents: 1}, {Path: "CPP/md", Documents: 1}, {Path: "Rust", Documents: 2}, {Path: "Rust/md", Documents: 2}}
	if !reflect.DeepEqual(folders, want) {
		t.Errorf("folders = %+v, want %+v", folders, want)
	}

	tags, err := sr.Tags(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0] != (entities.TagCount{Name: "rust", Documents: 2}) {
		// "Lang"/"lang" are distinct tag ids; numeric tags are dropped.
		t.Errorf("tags(min 2) = %+v", tags)
	}
	all, _ := sr.Tags(ctx, 1)
	if len(all) != 4 {
		t.Errorf("tags(min 1) = %+v", all)
	}

	empty, _ := NewSQLiteRepository(":memory:")
	defer empty.Close()
	if f, err := NewSearchRepository(empty).Folders(ctx); err != nil || f == nil || len(f) != 0 {
		t.Errorf("empty vault: %v %v", f, err)
	}
}
