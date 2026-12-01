// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package prompt

import (
	"strings"
	"testing"

	"github.com/md-indexer/internal/ai/model"
)

func TestDetectLanguage(t *testing.T) {
	for q, want := range map[string]string{
		"Was bedeuten PRIVATE, PUBLIC und INTERFACE bei target_link_libraries in CMake?": LanguageGerman,
		"Worin unterscheiden sich Copy und Clone in Rust?":                               LanguageGerman,
		"Wie groß ist das Modell?":                                                       LanguageGerman,
		"What does PRIVATE mean in target_link_libraries?":                               LanguageEnglish,
		"How does the indexer work?":                                                     LanguageEnglish,
		"Bounded Context":                                                                "",
		"CMake":                                                                          "",
	} {
		if got := DetectLanguage(q); got != want {
			t.Errorf("DetectLanguage(%q) = %q, want %q", q, got, want)
		}
	}
}

func TestBuildPromptWith_AnswerLanguage(t *testing.T) {
	sys, _ := BuildPromptWith("Q?", "ctx", model.IntentSearch, Options{AnswerLanguage: LanguageGerman, ModeInstructions: "Short."})
	base, _ := BuildPrompt("Q?", "ctx", model.IntentSearch)
	if !strings.HasPrefix(sys, base) || !strings.Contains(sys, "Write the whole answer in German") {
		t.Errorf("language line missing or base prompt changed: %q", sys[len(base):])
	}
	if !strings.HasSuffix(sys, "Short.") {
		t.Error("mode instructions must stay last")
	}
}
