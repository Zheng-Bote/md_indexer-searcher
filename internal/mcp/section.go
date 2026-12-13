// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"strings"
	"unicode/utf8"
)

// extractMarkdownSection returns the Markdown slice starting at the first ATX heading matching
// target (case-insensitive) through the line before the next heading of equal or higher level.
// Fenced code blocks are skipped so comment lines starting with '#' are not misread as headings.
func extractMarkdownSection(markdown, target string) (string, bool) {
	want := normalizeHeading(target)
	if want == "" {
		return "", false
	}

	lines := strings.Split(markdown, "\n")
	inFence := false
	fenceChar := byte(0)
	startLine := -1
	startLevel := 0

	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if isFenceLine(trimmed, &inFence, &fenceChar) {
			continue
		}
		if inFence {
			continue
		}

		level, title, ok := parseATXHeading(trimmed)
		if !ok {
			continue
		}
		if startLine == -1 {
			if normalizeHeading(title) == want {
				startLine = i
				startLevel = level
			}
			continue
		}
		if level <= startLevel {
			return strings.TrimRight(strings.Join(lines[startLine:i], "\n"), "\n"), true
		}
	}

	if startLine != -1 {
		return strings.TrimRight(strings.Join(lines[startLine:], "\n"), "\n"), true
	}
	return "", false
}

func isFenceLine(trimmed string, inFence *bool, fenceChar *byte) bool {
	if len(trimmed) < 3 {
		return false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return false
	}
	if trimmed[1] != ch || trimmed[2] != ch {
		return false
	}
	if !*inFence {
		*inFence = true
		*fenceChar = ch
		return true
	}
	if ch == *fenceChar {
		*inFence = false
		*fenceChar = 0
		return true
	}
	return false
}

func parseATXHeading(trimmed string) (level int, title string, ok bool) {
	for level < len(trimmed) && level < 6 && trimmed[level] == '#' {
		level++
	}
	if level == 0 {
		return 0, "", false
	}
	if level < len(trimmed) && trimmed[level] != ' ' && trimmed[level] != '\t' {
		return 0, "", false
	}
	rest := strings.TrimSpace(trimmed[level:])
	rest = strings.TrimRight(rest, " \t#")
	return level, strings.TrimSpace(rest), true
}

func normalizeHeading(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "#")
	s = strings.TrimSpace(s)
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// sliceRunes returns at most maxChars Unicode code points starting at rune offset.
func sliceRunes(s string, offset, maxChars int) (content string, totalChars, nextOffset int, truncated bool) {
	totalChars = utf8.RuneCountInString(s)
	if offset < 0 {
		offset = 0
	}
	if offset >= totalChars {
		return "", totalChars, totalChars, false
	}
	runes := []rune(s)
	end := totalChars
	if maxChars > 0 && offset+maxChars < end {
		end = offset + maxChars
		truncated = true
	}
	return string(runes[offset:end]), totalChars, end, truncated
}
