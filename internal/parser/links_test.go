// SPDX-FileCopyrightText: 2026 Zheng-Bote
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"strings"
	"testing"
)

func TestLinkTargets(t *testing.T) {
	md := strings.Join([]string{
		"See [[folder/MQTT Broker#Setup|Broker]], ![[Embedded]] and [Guide](../docs/Setup%20Guide.md#first), [log](CPP/log%20%23cpp.md).",
		"| [[Table Note\\|alias]] |",
		"Not notes: [[https://example.com/a]], [[1]](#note), [x](https://example.com/README.md), [[:alpha:]], `[[inline]]`",
		"if [[ -f x ]]; then", "[[.span-ll.]] [[=e=]] [[snake\\_case]]",
		"```cpp", "[[nodiscard]] int f();", "~~~", "[[still code]]", "```",
		"[[After Code]]",
	}, "\n")
	want := "MQTT Broker,Embedded,Setup Guide,log #cpp,Table Note,snake_case,After Code"
	if got := strings.Join(LinkTargets(md), ","); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
