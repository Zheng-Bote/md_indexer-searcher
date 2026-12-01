// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package reasoning

import (
	"strings"
	"testing"
)

func TestStrip(t *testing.T) {
	tests := []struct {
		name, in, want string
		found          bool
	}{
		{"no reasoning", "Antwort [Doc: a.md]", "Antwort [Doc: a.md]", false},
		{"full block", "<think>\nhmm\n</think>\n\nAntwort", "Antwort", true},
		{"missing open tag (qwen3:30b-a3b)", "Let me analyze the question...\n</think>\n\nAntwort [Doc: a.md]", "Antwort [Doc: a.md]", true},
		{"unterminated block", "  <think>still thinking when max_tokens hit", "", true},
		{"only reasoning", "Let me think.\n</think>\n", "", true},
		{"several closing tags", "a</think>b</think> Antwort", "Antwort", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found := Strip(tt.in)
			if got != tt.want || found != tt.found {
				t.Errorf("Strip(%q) = %q, %v; want %q, %v", tt.in, got, found, tt.want, tt.found)
			}
		})
	}
}

// run feeds tokens through a filter and returns the shown text (after resets) and the reset count.
func run(hide bool, tokens []string, final string) (shown string, resets int, saw bool) {
	var out strings.Builder
	f := NewStreamFilter(hide, func(s string) { out.WriteString(s) }, func() { resets++; out.Reset() })
	for _, tok := range tokens {
		f.Write(tok)
	}
	f.Finish(final)
	return out.String(), resets, f.SawReasoning()
}

func TestStreamFilter(t *testing.T) {
	tests := []struct {
		name       string
		hide       bool
		tokens     []string
		final      string
		wantShown  string
		wantResets int
		wantSaw    bool
	}{
		{"plain answer streams through", false, []string{"Ant", "wort ", "[Doc: a.md]"}, "Antwort [Doc: a.md]", "Antwort [Doc: a.md]", 0, false},
		{"leading think block is withheld", false, []string{"<th", "ink>\nhmm", " more</th", "ink>\n\nAnt", "wort"}, "Antwort", "Antwort", 0, true},
		{"think block in one token", false, []string{"<think>x</think>Antwort"}, "Antwort", "Antwort", 0, true},
		{"late closing tag resets the preview", false, []string{"Let me ", "analyze.\n</thi", "nk>\n\nAnt", "wort"}, "Antwort", "Antwort", 1, true},
		{"known reasoning model hides from the start", true, []string{"Let me ", "analyze.\n</think>", "\nAntwort"}, "Antwort", "Antwort", 0, true},
		{"known model without reasoning shows final answer", true, []string{"Ant", "wort"}, "Antwort", "Antwort", 0, false},
		{"answer starting with '<' is not held back", false, []string{"<b>", "fett</b>"}, "<b>fett</b>", "<b>fett</b>", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shown, resets, saw := run(tt.hide, tt.tokens, tt.final)
			if shown != tt.wantShown || resets != tt.wantResets || saw != tt.wantSaw {
				t.Errorf("shown %q, resets %d, saw %v; want %q, %d, %v", shown, resets, saw, tt.wantShown, tt.wantResets, tt.wantSaw)
			}
		})
	}
}
