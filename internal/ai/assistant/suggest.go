// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package assistant

import (
	"context"
	"fmt"
	"strings"

	"github.com/md-indexer/internal/ai/contextbuilder"
	"github.com/md-indexer/internal/ai/model"
	"github.com/md-indexer/internal/ai/reasoning"
)

const (
	maxSuggestTitles = 150
	maxSuggestions   = 5
)

// SuggestGaps asks the default model which aspects of a topic the notes with these titles may lack.
// Only the titles are sent. The suggestions are not grounded in the notes' content.
func (a *Assistant) SuggestGaps(ctx context.Context, topic string, titles []string) ([]string, error) {
	tgt, err := a.resolve(nil)
	if err != nil {
		return nil, err
	}
	list := strings.Join(titles[:min(len(titles), maxSuggestTitles)], "\n- ")
	resp, err := tgt.provider.Generate(ctx, &model.GenerateRequest{
		Model: tgt.model,
		System: fmt.Sprintf(`You review the table of contents of a personal knowledge base. The note titles define the topic; the folder name is only a label and may be ambiguous.
Name up to %d important aspects of that topic that no listed note seems to cover.
Answer in German with one aspect per line, each starting with "- ", at most 15 words, without introduction or explanation.`, maxSuggestions),
		Prompt:      contextbuilder.RedactSecrets(fmt.Sprintf("Notes:\n- %s\n\nFolder name: %s", list, topic)),
		Temperature: a.cfg.Temperature,
		MaxTokens:   tgt.maxTokens,
	})
	if err != nil {
		return nil, fmt.Errorf("suggest gaps for %s: %w", topic, err)
	}
	answer, _ := reasoning.Strip(resp.Response)
	var out []string
	for _, line := range strings.Split(answer, "\n") {
		if text, ok := strings.CutPrefix(strings.TrimSpace(line), "- "); ok && len(out) < maxSuggestions {
			out = append(out, strings.TrimSpace(text))
		}
	}
	return out, nil
}
