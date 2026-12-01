// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package prompt

import (
	"fmt"
	"strings"

	"github.com/md-indexer/internal/ai/model"
)

const baseSystemPrompt = `You are a helpful, precise, and strictly grounded AI assistant for a local Markdown knowledge base.
Follow these rules strictly:
1. Answer the question using ONLY the facts present in the provided [Knowledge Context] below.
2. If the context does not contain enough information to answer the question, clearly state that there is insufficient information in the knowledge base and list what specific information is missing.
3. NEVER make up facts, URLs, components, or decisions not explicitly mentioned in the context.
4. Whenever referencing information from a source, cite it inline using the format: [Doc: <path>#<section>] or [Doc: <path>].
5. Always respond in the same language as the [User Question] (e.g., if the question is in German, answer in German; if in English, answer in English).
6. Keep your tone professional, concise, and direct.`

// BuildPrompt creates the full user prompt containing system instructions, context, and question.
func BuildPrompt(question string, contextText string, intent model.Intent) (systemPrompt string, userPrompt string) {
	return BuildPromptWith(question, contextText, intent, Options{})
}

// Options are per-question additions to the system prompt.
type Options struct {
	// ModeInstructions are the instructions of a selected mode preset. They are only appended after
	// the base rules and the intent note; they cannot replace or remove them.
	ModeInstructions string
	// AnswerLanguage names the language of the question (see DetectLanguage). Models tend to follow
	// the language of a long context; naming the language explicitly keeps the answer in it.
	AnswerLanguage string
}

// BuildPromptWith is BuildPrompt with per-question options.
func BuildPromptWith(question, contextText string, intent model.Intent, opts Options) (systemPrompt string, userPrompt string) {
	intentNote := ""
	switch intent {
	case model.IntentADR:
		intentNote = "\nNote: The user is specifically asking about Architecture Decision Records (ADRs). Highlight rationale and consequences."
	case model.IntentImpact:
		intentNote = "\nNote: The user is asking about architectural impact. Highlight dependencies and downstream components."
	case model.IntentKnowledgeGap:
		intentNote = "\nNote: The user is explicitly querying for knowledge gaps. Identify missing documentation or unlinked components."
	}

	sys := baseSystemPrompt + intentNote
	if opts.AnswerLanguage != "" {
		sys += fmt.Sprintf("\nThe [User Question] is written in %[1]s. Write the whole answer in %[1]s, even if the [Knowledge Context] is in another language; keep quotes, code and technical terms unchanged.", opts.AnswerLanguage)
	}
	if m := strings.TrimSpace(opts.ModeInstructions); m != "" {
		sys += "\n\nAdditional instructions for this answer (the rules above always take precedence):\n" + m
	}

	var sb strings.Builder
	sb.WriteString("[Knowledge Context]\n")
	sb.WriteString(contextText)
	sb.WriteString("\n\n")
	sb.WriteString(fmt.Sprintf("[User Question]\n%s\n", question))

	return sys, sb.String()
}
