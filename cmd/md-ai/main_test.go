// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvalTargets(t *testing.T) {
	targets := evalTargets(splitList("qwen3:14b, claude/claude-opus-5-5, moophlo/Qwen3-Coder:latest"), splitList("none,short"))
	var got []string
	for _, tg := range targets {
		got = append(got, tg.Label())
	}
	want := []string{
		"ollama/qwen3:14b", "ollama/qwen3:14b +short",
		"claude/claude-opus-5-5", "claude/claude-opus-5-5 +short",
		"ollama/moophlo/Qwen3-Coder:latest", "ollama/moophlo/Qwen3-Coder:latest +short",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("target %d = %q, want %q", i, got[i], want[i])
		}
	}
	if d := evalTargets(nil, nil); len(d) != 1 || d[0].Model != nil || d[0].Label() != "default" {
		t.Errorf("default target: %+v", d)
	}
}

func TestCheckOutFile(t *testing.T) {
	vault := t.TempDir()
	if err := os.Mkdir(filepath.Join(vault, ".md_indexer"), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	defer func(v string, allow bool) { vaultDir, outInVault = v, allow }(vaultDir, outInVault)
	vaultDir, outInVault = vault, false

	if err := checkOutFile(filepath.Join(outside, "answer.md")); err != nil {
		t.Errorf("outside the vault: %v", err)
	}
	for _, p := range []string{filepath.Join(vault, "answer.md"), filepath.Join(vault, "sub", "a.md")} {
		if err := checkOutFile(p); err == nil || !strings.Contains(err.Error(), "--out-in-vault") {
			t.Errorf("%s inside the vault must be rejected, got %v", p, err)
		}
	}
	if err := checkOutFile(filepath.Join(vault+"-sibling", "a.md")); err != nil {
		t.Errorf("a sibling folder with the vault name as prefix is outside: %v", err)
	}
	link := filepath.Join(outside, "link")
	if err := os.Symlink(vault, link); err != nil {
		t.Fatal(err)
	}
	if err := checkOutFile(filepath.Join(link, "a.md")); err == nil {
		t.Error("a symlink into the vault must be rejected")
	}
	outInVault = true
	if err := checkOutFile(filepath.Join(vault, "answer.md")); err != nil {
		t.Errorf("--out-in-vault must allow it: %v", err)
	}
	note := filepath.Join(vault, "note.md")
	if err := os.WriteFile(note, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkOutFile(note); err == nil {
		t.Error("existing vault files must never be overwritten")
	}
	// Without an indexed vault there is nothing to protect.
	vaultDir, outInVault = outside, false
	if err := checkOutFile(filepath.Join(outside, "answer.md")); err != nil {
		t.Errorf("no vault: %v", err)
	}
}
