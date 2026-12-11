// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Talk Area: tests
//
// The talk area as plain text at chosen moments: typing, queueing, the
// markdown, wrapping, the tail, and a chart's hold on the whole area.

package feed

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/chart"
)

// sgr matches the escape sequences that colour text.
var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// shown is the talk area as plain text lines, right padding removed.
func shown(f *Feed, width int, now time.Time) []string {
	out := sgr.ReplaceAllString(f.Render(width, now), "")
	if out == "" {
		return nil
	}
	lines := strings.Split(out, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

// t0 is when a test's first message is said.
var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// later is long after everything has been typed and read.
const later = time.Hour

// TestMessageIsTypedOut: a new talk area is empty; a message appears a
// letter at a time behind a cursor, then is left a moment to be read.
func TestMessageIsTypedOut(t *testing.T) {
	f := New()
	if !f.Empty() || f.Render(60, t0) != "" {
		t.Fatal("a new talk area is not empty")
	}
	f.Say("Hello there, world.", t0)

	if got := shown(f, 60, t0); len(got) != 0 {
		t.Errorf("at the start: %q, want nothing yet", got)
	}
	half := shown(f, 60, t0.Add(100*time.Millisecond))
	if len(half) != 1 || !strings.HasPrefix("Hello there, world.", strings.TrimSuffix(half[0], "▌")) ||
		!strings.HasSuffix(half[0], "▌") || len(half[0]) < 4 {
		t.Errorf("part way: %q, want the start of the message and a cursor", half)
	}
	if !f.Typing(t0.Add(100*time.Millisecond)) || !f.Busy(t0.Add(100*time.Millisecond)) {
		t.Error("not typing while typing")
	}

	done := t0.Add(time.Second)
	if got := shown(f, 60, done); len(got) != 1 || got[0] != "Hello there, world." {
		t.Errorf("typed: %q", got)
	}
	if f.Typing(done) {
		t.Error("still typing when the message is all there")
	}
	// Left a moment to be read, then done.
	if !f.Busy(t0.Add(400*time.Millisecond)) || f.Busy(t0.Add(later)) {
		t.Error("the moment to read a message is wrong")
	}
}

// TestMessagesQueue: a second message waits for the first to finish
// typing, then follows it after a blank line.
func TestMessagesQueue(t *testing.T) {
	f := New()
	f.Say(strings.Repeat("a", 90), t0) // one second of typing
	f.Say("second", t0)

	if got := shown(f, 72, t0.Add(500*time.Millisecond)); len(got) != 1 || strings.Contains(got[0], "second") {
		t.Errorf("the second message started before the first had finished: %q", got)
	}
	got := shown(f, 72, t0.Add(later))
	if want := []string{strings.Repeat("a", 72), strings.Repeat("a", 18), "", "second"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("both typed:\n got %q\nwant %q", got, want)
	}
}

// TestMarkdown: headings, bold, code, bullets and asides lose their marks;
// marks that are never closed are written as they are.
func TestMarkdown(t *testing.T) {
	f := New()
	f.Say("# Fiji\nIt was **deep** and `far`.\n- one\n- two words here\n> aside\n2 * 3 ** odd `", t0)
	got := shown(f, 60, t0.Add(later))
	want := []string{"Fiji", "It was deep and far.", "• one", "• two words here", "aside", "2 * 3 ** odd `"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// TestWrapsAtWords: a long line breaks at spaces, its later pieces
// indented, and every line is padded to the width.
func TestWrapsAtWords(t *testing.T) {
	f := New()
	f.Say("- alpha beta gamma delta epsilon", t0)
	got := shown(f, 16, t0.Add(later))
	want := []string{"• alpha beta", "  gamma delta", "  epsilon"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	for _, line := range strings.Split(sgr.ReplaceAllString(f.Render(16, t0.Add(later)), ""), "\n") {
		if n := len([]rune(line)); n != 16 {
			t.Errorf("line %q is %d wide, want every line padded to 16", line, n)
		}
	}
}

// TestTableIsAReadout: a table is drawn as a boxed readout, its labels in
// capitals and its markdown rule left out, and is cut to fit a narrow area.
func TestTableIsAReadout(t *testing.T) {
	f := New()
	f.Say("| Largest | Depth | Where |\n|---|---|---|\n| M6.4 | 575 km | Fiji region |\nToo deep.", t0)
	got := shown(f, 60, t0.Add(later))
	want := []string{
		"┌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌┐",
		"╎ LARGEST   DEPTH    WHERE       ╎",
		"╎ M6.4      575 km   Fiji region ╎",
		"└╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌┘",
		"Too deep.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// One too wide for the area is cut to fit, never wider.
	f = New()
	f.Say("| A | B |\n| "+strings.Repeat("x", 50)+" | "+strings.Repeat("y", 50)+" |", t0)
	for _, line := range shown(f, 40, t0.Add(later)) {
		if n := len([]rune(line)); n > 40 {
			t.Errorf("readout line is %d wide in a 40-column area: %q", n, line)
		}
	}
}

// TestCommandsAndTheTail: commands run and failed are listed, a long one is
// cut, only the newest MaxLines lines show, and Clear empties it.
func TestCommandsAndTheTail(t *testing.T) {
	f := New()
	f.Ran("/world=faults,on", true)
	f.Ran("/tp=atlantis", false)
	f.Say("Done.", t0)
	got := shown(f, 60, t0.Add(later))
	want := []string{"● Ran /world=faults,on", "● Failed /tp=atlantis", "", "Done."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	// A command too long for the area is cut.
	f = New()
	f.Ran("/destruction=quake,"+strings.Repeat("9", 80), true)
	if got := shown(f, 30, t0); len(got) != 1 || len([]rune(got[0])) != 30 || !strings.HasSuffix(got[0], "…") {
		t.Errorf("long command: %q", got)
	}

	// Never more than MaxLines, and the newest are the ones kept.
	f = New()
	for i := 0; i < 40; i++ {
		f.Ran("/look", true)
	}
	f.Say("last", t0)
	got = shown(f, 60, t0.Add(later))
	if len(got) != MaxLines || got[len(got)-1] != "last" {
		t.Errorf("%d lines ending %q, want %d ending \"last\"", len(got), got[len(got)-1], MaxLines)
	}

	f.Clear()
	if !f.Empty() || f.Render(60, t0.Add(later)) != "" {
		t.Error("cleared, and not empty")
	}
}

// TestNeverWiderThanMaxWidth: however wide the terminal, the area is
// MaxWidth.
func TestNeverWiderThanMaxWidth(t *testing.T) {
	f := New()
	f.Say(strings.Repeat("word ", 60), t0)
	for _, line := range strings.Split(sgr.ReplaceAllString(f.Render(500, t0.Add(later)), ""), "\n") {
		if n := len([]rune(line)); n != MaxWidth {
			t.Fatalf("line is %d wide in a 500-column terminal, want %d", n, MaxWidth)
		}
	}
}

// TestChartHasTheAreaToItself: a chart waits for the message before it,
// then is a page of its own. It has the whole area, exactly, with nothing
// before it or run after it sharing the space; only something said after
// it takes the area back, and not before the chart has been looked at.
func TestChartHasTheAreaToItself(t *testing.T) {
	spec, err := chart.Parse("line 1 5 3 9 -title=Index -from=09:30 -to=16:00 -secs=2")
	if err != nil {
		t.Fatal(err)
	}
	f := New()
	f.Say("Here is the day.", t0) // 16 characters: typed in under a second
	f.Chart(spec, t0)

	// The chart waits for the message before it.
	if got := shown(f, 60, t0.Add(100*time.Millisecond)); len(got) != 1 || strings.Contains(got[0], "Index") {
		t.Fatalf("the chart did not wait its turn: %q", got)
	}
	begins := t0.Add(time.Second)
	if !f.Typing(begins) || !f.Busy(begins) {
		t.Error("a chart being drawn does not keep the frames coming")
	}

	full := func(now time.Time) []string {
		t.Helper()
		lines := strings.Split(sgr.ReplaceAllString(f.Render(60, now), ""), "\n")
		if len(lines) != MaxLines {
			t.Fatalf("the chart takes %d rows, want %d", len(lines), MaxLines)
		}
		for _, l := range lines {
			if n := len([]rune(l)); n != 60 {
				t.Fatalf("a chart row is %d wide, want 60", n)
			}
		}
		return lines
	}
	mid := full(begins)
	if !strings.HasPrefix(mid[0], "Index") || strings.Contains(strings.Join(mid, ""), "Here is the day") {
		t.Errorf("mid-way the area is not the chart alone:\n%s", strings.Join(mid, "\n"))
	}
	if !strings.Contains(mid[0], ":") {
		t.Errorf("no clock in the heading while it draws: %q", mid[0])
	}

	// Drawn: no longer animating, still held to be looked at, then free.
	drawn := t0.Add(4 * time.Second)
	if f.Typing(drawn) || !f.Busy(drawn) || f.Busy(t0.Add(later)) {
		t.Error("the chart's time on screen is wrong")
	}
	// A command run meanwhile does not disturb it.
	f.Ran("/tp=japan", true)
	if got := full(drawn); strings.Contains(strings.Join(got, ""), "Ran") {
		t.Error("a command run after the chart pushed into it")
	}

	// Something said after it takes the area back, and the chart with
	// what came before it is gone.
	f.Say("That was the day.", drawn)
	if got := full(drawn.Add(500 * time.Millisecond)); !strings.HasPrefix(got[0], "Index") {
		t.Error("the chart left before it had been looked at")
	}
	after := shown(f, 60, t0.Add(later))
	if want := []string{"● Ran /tp=japan", "", "That was the day."}; strings.Join(after, "|") != strings.Join(want, "|") {
		t.Errorf("after the chart:\n got %q\nwant %q", after, want)
	}
}
