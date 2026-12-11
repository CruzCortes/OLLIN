// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Command Input: tests
//
// Which parts of the text are command tokens, and that colouring them
// never changes what was typed.

package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// TestCommandRanges pins the highlight rule: a command token starts at a
// "/" on a word boundary and ends at the next whitespace, anywhere in the
// text and not just at the start; a flag after a command is a token too.
func TestCommandRanges(t *testing.T) {
	cases := []struct {
		in   string
		want []string // the substrings that should highlight
	}{
		{"/tp", []string{"/tp"}},
		{"/tp=mexico,durango", []string{"/tp=mexico,durango"}}, // no space: all one token
		{"/help-tools", []string{"/help-tools"}},
		{"/command-more-properties-etc", []string{"/command-more-properties-etc"}},
		{"/help me please", []string{"/help"}}, // stops at the first space
		{"/tp=mexico, durango", []string{"/tp=mexico,"}},

		// Commands are found anywhere in the text, not only at the start.
		{"some text /command", []string{"/command"}},
		{"  /tp=mexico", []string{"/tp=mexico"}},
		{"run /tp=usa,indiana now", []string{"/tp=usa,indiana"}},
		{"first /help then /tp=mexico", []string{"/help", "/tp=mexico"}},
		{"line one\n/help", []string{"/help"}}, // newline is a boundary too
		{"/a\n/b", []string{"/a", "/b"}},

		// A flag after a command is part of it; a dash elsewhere is not.
		{"/tp=usa,indiana -highlight", []string{"/tp=usa,indiana", "-highlight"}},
		{"/tp=saudi arabia -highlight", []string{"/tp=saudi", "-highlight"}},
		{"/tp=guinea-bissau", []string{"/tp=guinea-bissau"}},
		{"well -known", nil},
		{"/zoom -5", []string{"/zoom"}},

		// Word boundary required: mid-token slashes are ordinary text.
		{"and/or", nil},
		{"see https://example.com", nil},
		{"a/b c/d", nil},

		{"hello world", nil},
		{"", nil},
	}

	for _, c := range cases {
		r := []rune(c.in)
		var got []string
		for _, rg := range commandRanges(c.in) {
			got = append(got, string(r[rg.start:rg.end]))
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("commandRanges(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// TestStyleSpanPreservesText proves the highlight split never loses,
// duplicates, or reorders characters at any offset — the guard that keeps
// soft-wrapped command tokens rendering correctly.
func TestStyleSpanPreservesText(t *testing.T) {
	base := lipgloss.NewStyle()
	cmd := lipgloss.NewStyle()

	const text = "go /tp=mexico now"
	for start := 0; start <= len(text); start++ {
		for _, ranges := range [][]cmdRange{
			nil,
			{{0, 3}},
			{{3, 13}},
			{{start, start + 4}},
			{{0, 2}, {5, 9}, {12, 40}},
		} {
			got := stripANSI(styleSpan(text, start, ranges, base, cmd))
			if got != text {
				t.Fatalf("styleSpan(start=%d ranges=%v) = %q, want %q",
					start, ranges, got, text)
			}
		}
	}

	if got := stripANSI(styleSpan("", 0, []cmdRange{{0, 5}}, base, cmd)); got != "" {
		t.Errorf("empty span = %q, want empty", got)
	}
}

// TestRenderKeepsContent proves the highlighted render still shows exactly
// what was typed, focused or blurred, wrapped or not.
func TestRenderKeepsContent(t *testing.T) {
	// A wrapped row is the text and nothing more, and spaces typed at
	// the end are kept.
	if rows := wrapLine("one two three", 8); strings.Join(rows, "|") != "one two |three" {
		t.Errorf("wrapLine = %q", rows)
	}
	for _, content := range []string{"a ", "a  "} {
		m := NewInputModel(60)
		m.textarea.SetValue(content)
		m.Focus()
		if !strings.Contains(stripANSI(m.Render()), content+" ") {
			t.Errorf("%q: the spaces at the end are not all shown before the cursor", content)
		}
	}

	for _, content := range []string{
		"/tp=mexico",
		"/help me please",
		"some text /command",
		"hello world",
		"/tp=" + strings.Repeat("long", 20), // forces soft-wrapping
	} {
		for _, focused := range []bool{true, false} {
			m := NewInputModel(60)
			m.textarea.SetValue(content)
			if focused {
				m.Focus()
			} else {
				m.Blur()
			}

			// Flatten the box: drop the border, the send badge, and all
			// whitespace, leaving just the typed characters in order.
			flat := stripANSI(m.Render())
			for _, s := range []string{"\n", " ", "send", "│", "─", "┌", "┐", "└", "┘"} {
				flat = strings.ReplaceAll(flat, s, "")
			}
			want := strings.ReplaceAll(content, " ", "")
			if !strings.Contains(flat, want) {
				out := stripANSI(m.Render())
				t.Errorf("focused=%v content %q missing from render:\n%s",
					focused, content, out)
			}
		}
	}
}

// stripANSI removes escape sequences so tests compare visible text only.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			for i < len(s) && s[i] != 'm' {
				i++
			}
			i++ // skip the 'm'
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
