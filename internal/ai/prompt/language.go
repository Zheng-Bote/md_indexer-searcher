// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package prompt

import (
	"strings"
	"unicode"
)

// Answer languages detected by DetectLanguage.
const (
	LanguageGerman  = "German"
	LanguageEnglish = "English"
)

var germanWords = toWordSet(`der die das den dem des ein eine einer eines einem einen und oder nicht ist sind
	wird werden wurde kann können muss soll sollte wie was wer wo wann warum welche welcher welches
	mit für auf aus bei nach von zu zum zur im in an am über unter durch gegen ohne ich du wir ihr sie es
	mein meine dein auch noch nur schon bitte gibt es zwischen unterschied`)

var englishWords = toWordSet(`the a an and or not is are was were be been will would can could should must
	how what who where when why which with for on from at by of to in into about between without
	i you we they it my your does do did there difference`)

func toWordSet(words string) map[string]bool {
	set := make(map[string]bool)
	for _, w := range strings.Fields(words) {
		set[w] = true
	}
	return set
}

// DetectLanguage returns LanguageGerman or LanguageEnglish when the question clearly is in that
// language (function words, umlauts and ß), or "" when it is too short or mixed to tell.
func DetectLanguage(text string) string {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r)
	})
	de, en := 0, 0
	for _, w := range words {
		if germanWords[w] {
			de++
		}
		if englishWords[w] {
			en++
		}
		if strings.ContainsAny(w, "äöüß") {
			de++
		}
	}
	switch {
	case de > en:
		return LanguageGerman
	case en > de:
		return LanguageEnglish
	}
	return ""
}
