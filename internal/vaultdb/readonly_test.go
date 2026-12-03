// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package vaultdb

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestReadOnlyDSN(t *testing.T) {
	// '?' is not allowed in Windows file names; the other characters are special in URIs.
	t.Chdir(t.TempDir())
	abs, err := filepath.Abs("abs #1 50%25 ä.db")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{abs, "rel #1 50%25 ä.db"} {
		w, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Exec("CREATE TABLE t(x); INSERT INTO t VALUES (1)"); err != nil {
			t.Fatal(err)
		}
		w.Close()
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		r, err := sql.Open("sqlite", ReadOnlyDSN(path))
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err := r.QueryRow("SELECT count(*) FROM t").Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: read %d, %v", path, n, err)
		}
		if _, err := r.Exec("INSERT INTO t VALUES (2)"); err == nil {
			t.Errorf("%s: the database is writable", path)
		}
		r.Close()
		if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
			t.Errorf("%s: reading changed the file", path)
		}
	}

	missing, err := sql.Open("sqlite", ReadOnlyDSN("missing.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer missing.Close()
	if err := missing.Ping(); err == nil {
		t.Error("a missing database must not be opened")
	}
	if _, err := os.Stat("missing.db"); !os.IsNotExist(err) {
		t.Error("a missing database was created")
	}
}
