// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package main

import (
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
