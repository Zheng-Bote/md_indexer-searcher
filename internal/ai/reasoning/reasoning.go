// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

// Package reasoning removes model reasoning ("thinking") from generated answers. Some models ignore
// `think: false` and emit their reasoning as answer text, ending it with `</think>`; the opening tag is
// often part of the prompt template and therefore missing from the output.
package reasoning

import "strings"

const (
	openTag  = "<think>"
	closeTag = "</think>"
)

// Strip returns the answer without reasoning: the text after the last `</think>`, or nothing for an
// unterminated leading `<think>` block. found reports whether reasoning was present.
func Strip(text string) (answer string, found bool) {
	if i := strings.LastIndex(text, closeTag); i >= 0 {
		return strings.TrimSpace(text[i+len(closeTag):]), true
	}
	if strings.HasPrefix(strings.TrimSpace(text), openTag) {
		return "", true
	}
	return text, false
}

// StreamFilter forwards streamed answer tokens and keeps reasoning out of them.
//
// While hiding (the model is known to reason, or the output starts with `<think>`), tokens are held
// back until `</think>`. Otherwise tokens pass through; if `</think>` shows up later, the text shown so
// far was reasoning, so onReset is called and only the text after the tag is forwarded.
type StreamFilter struct {
	onToken func(string)
	onReset func()

	hiding  bool
	decided bool
	sawTag  bool
	// buf holds withheld text while hiding or undecided, and the forwarded text while passing through.
	buf strings.Builder
	// emitted reports whether any token was forwarded since the last reset.
	emitted bool
	// trimLead drops leading whitespace after reasoning until the first visible character.
	trimLead bool
}

// NewStreamFilter creates a filter; hide starts in hiding mode for models known to emit reasoning.
func NewStreamFilter(hide bool, onToken func(string), onReset func()) *StreamFilter {
	return &StreamFilter{onToken: onToken, onReset: onReset, hiding: hide, decided: hide}
}

// Write processes one streamed token.
func (f *StreamFilter) Write(token string) {
	f.buf.WriteString(token)
	text := f.buf.String()

	if f.hiding {
		if i := strings.Index(text, closeTag); i >= 0 {
			f.sawTag = true
			f.hiding = false
			f.trimLead = true
			f.buf.Reset()
			f.forward(text[i+len(closeTag):])
		}
		return
	}

	if !f.decided {
		trimmed := strings.TrimLeft(text, " \t\r\n")
		if len(trimmed) < len(openTag) && strings.HasPrefix(openTag, trimmed) {
			return // could still become "<think>"
		}
		f.decided = true
		if strings.HasPrefix(trimmed, openTag) {
			f.hiding = true
			f.Write("") // re-check for a closing tag in the same token
			return
		}
		f.buf.Reset()
		f.forward(text)
		return
	}

	if i := strings.Index(text, closeTag); i >= 0 {
		f.sawTag = true
		if f.emitted && f.onReset != nil {
			f.onReset()
		}
		f.emitted = false
		f.trimLead = true
		f.buf.Reset()
		f.forward(text[i+len(closeTag):])
	} else {
		f.emit(token)
	}
}

// forward passes text through and remembers it, so that a later `</think>` can be detected.
func (f *StreamFilter) forward(text string) {
	f.buf.WriteString(text)
	f.emit(text)
}

// emit hands text to onToken, skipping whitespace that directly follows reasoning.
func (f *StreamFilter) emit(text string) {
	if f.trimLead {
		text = strings.TrimLeft(text, " \t\r\n")
		if text == "" {
			return
		}
		f.trimLead = false
	}
	if text != "" && f.onToken != nil {
		f.emitted = true
		f.onToken(text)
	}
}

// Finish ends the stream. If nothing of answer has been forwarded (all output was withheld), it
// forwards answer, the final answer without reasoning.
func (f *StreamFilter) Finish(answer string) {
	if !f.emitted && answer != "" && f.onToken != nil {
		f.emitted = true
		f.onToken(answer)
	}
}

// SawReasoning reports whether a closing `</think>` tag was seen in the stream.
func (f *StreamFilter) SawReasoning() bool {
	return f.sawTag
}
