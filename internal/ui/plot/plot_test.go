// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Chart Painter: tests
//
// Charts drawn from the commands that ask for them and read back as text
// and inks: the block's size, the axes and headings, and the rules that
// keep a chart honest.

package plot

import (
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/chart"
)

// text is a frame as lines of plain text, trailing spaces removed.
func text(t *testing.T, cmd string, width int, p float64) []string {
	t.Helper()
	s, err := chart.Parse(cmd)
	if err != nil {
		t.Fatalf("%s: %v", cmd, err)
	}
	rows := Draw(s, width, p)
	if len(rows) != Height {
		t.Fatalf("%d rows, want %d", len(rows), Height)
	}
	out := make([]string, len(rows))
	for y, row := range rows {
		if len(row) != width {
			t.Fatalf("row %d is %d wide, want %d", y, len(row), width)
		}
		var b strings.Builder
		for _, c := range row {
			b.WriteRune(c.R)
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out
}

// inked counts the cells of a frame, blanks apart, that are in an ink.
func inked(t *testing.T, cmd string, width int, p float64, ink Ink) int {
	t.Helper()
	s, err := chart.Parse(cmd)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, row := range Draw(s, width, p) {
		for _, c := range row {
			if c.Ink == ink && c.R != ' ' {
				n++
			}
		}
	}
	return n
}

// every is a chart of each kind, with a second line and a second bars to
// cover several series and values below zero.
var every = []string{
	"line 5 9 4 12 7 -title=T -from=09:30 -to=16:00",
	"line a: 1 2 3; b: 3 2 1; c: 2 2 2 -title=T",
	"area 5 9 4 12 7 -title=T -unit=ppm",
	"candle 10/14/9/13, 13/15/8/9, 9/12/9/12 -title=T -unit=$",
	"bars a:3, b:0, c:9 -title=T -mark=max",
	"bars 4 -2 3 -5 -title=T",
	"rank a:3, b:1, c:9 -title=T -unit=Gt",
	"share a:3, b:1, c:9 -title=T",
}

// TestAlwaysTheSameBlock: every kind, at every width and every moment, is
// a block of exactly Height rows of exactly that width: it can never
// disturb what is round it.
func TestAlwaysTheSameBlock(t *testing.T) {
	for _, cmd := range every {
		for _, width := range []int{1, 2, 7, 16, 23, 34, 72, 200} {
			for _, p := range []float64{-1, 0, 0.01, 0.37, 0.5, 0.99, 1, 7} {
				text(t, cmd, width, p)
			}
		}
	}
	// And with far more data than columns.
	var many []string
	for i := 0; i < 500; i++ {
		many = append(many, "10/14/9/13")
	}
	text(t, "candle "+strings.Join(many, ","), 30, 1)
	text(t, "line "+strings.Repeat("3 1 4 1 5 9 2 6 ", 200), 30, 1)
	text(t, "bars "+strings.Repeat("3 1 4 1 5 9 ", 10), 20, 1)
}

// TestLine: the heading, the ends of the range on the axis and the x axis;
// half way, the clock, the value reached and fewer cells drawn; a fall
// said to be one; flat data still drawn; and for several series a legend
// and a series ink each.
func TestLine(t *testing.T) {
	cmd := "line 100 110 105 120 -title=Index -from=09:30 -to=16:00 -unit=$"
	got := text(t, cmd, 60, 1)
	if !strings.HasPrefix(got[0], "Index  ") || !strings.HasSuffix(got[0], "  $120 ▲ +20.00%") || len([]rune(got[0])) != 60 {
		t.Errorf("heading: %q", got[0])
	}
	if !strings.HasPrefix(got[1], "120 ") || !strings.HasPrefix(got[8], "100 ") {
		t.Errorf("the ends of the range are not on the axis: %q / %q", got[1], got[8])
	}
	if got[9] != "    09:30"+strings.Repeat(" ", 60-4-10)+"16:00" {
		t.Errorf("x axis: %q", got[9])
	}

	// Half way through: half the line, the clock at the middle of the day,
	// and the value the line has reached.
	half := text(t, cmd, 60, 0.5)
	if !strings.Contains(half[0], "12:45") || !strings.Contains(half[0], "$108") {
		t.Errorf("half way, the heading reads %q; want 12:45 and the value there", half[0])
	}
	if strings.Contains(got[0], "16:00") {
		t.Errorf("the clock stays on when the chart is finished: %q", got[0])
	}
	full, part := inked(t, cmd, 60, 1, Lead), inked(t, cmd, 60, 0.5, Lead)
	if part == 0 || part >= full {
		t.Errorf("half way %d cells are drawn, at the end %d", part, full)
	}

	// A fall is said to be one.
	if down := text(t, "line 100 90", 40, 1); !strings.Contains(down[0], "▼ -10.00%") {
		t.Errorf("a fall: %q", down[0])
	}
	// Flat data is still a line, not a division by zero.
	if inked(t, "line 5 5 5", 40, 1, Lead) == 0 {
		t.Error("flat data draws nothing")
	}
	// Several series: a legend naming each, and each in its own ink.
	multi := "line Asia: 1 2 9; Europe: 9 3 1 -title=T"
	if got := text(t, multi, 60, 1); got[1] != "■ Asia  ■ Europe" {
		t.Errorf("legend: %q", got[1])
	}
	if inked(t, multi, 60, 1, S1) == 0 || inked(t, multi, 60, 1, S2) == 0 || inked(t, multi, 60, 1, Lead) != 0 {
		t.Error("two series are not drawn in two series inks")
	}
}

// TestBarsStartAtZero: the axis runs down to zero and half the value is
// half the height, a marked bar is pointed out, bars below zero wear the
// falling ink with zero marked on the axis, and bars grow from nothing.
func TestBarsStartAtZero(t *testing.T) {
	got := text(t, "bars a:50, b:100 -title=T", 40, 1)
	if !strings.HasPrefix(got[1], "100 ") || !strings.HasPrefix(got[8], "  0 ") {
		t.Errorf("axis runs %q to %q, want 100 down to 0", got[1], got[8])
	}
	// Half the value is half the height: 8 rows against 4.
	col := func(x int) int {
		n := 0
		for _, row := range got[1:9] {
			if r := []rune(row); x < len(r) && r[x] == '█' {
				n++
			}
		}
		return n
	}
	a, b := col(4), col(4+12)
	if a != 4 || b != 8 {
		t.Errorf("bars of 50 and 100 are %d and %d rows tall, want 4 and 8", a, b)
	}
	if !strings.Contains(got[9], "a") || !strings.Contains(got[9], "b") {
		t.Errorf("names under the bars: %q", got[9])
	}

	// The marked bar is pointed out in the heading and in its own ink.
	marked := "bars a:50, b:100, c:20 -title=T -mark=max -unit=km"
	if h := text(t, marked, 50, 1)[0]; !strings.HasSuffix(h, "b 100 km") {
		t.Errorf("heading: %q", h)
	}
	if inked(t, marked, 50, 1, Strong) <= inked(t, "bars a:50, b:100, c:20 -title=T", 50, 1, Strong) {
		t.Error("the marked bar is not drawn in the strong ink")
	}

	// Below zero is in the falling ink, with zero marked on the axis.
	mixed := "bars 4 -2 3 -4"
	if inked(t, mixed, 50, 1, Down) == 0 || inked(t, mixed, 50, 1, Lead) == 0 {
		t.Error("bars either side of zero are not told apart")
	}
	zero := false
	for _, row := range text(t, mixed, 50, 1)[2:8] {
		zero = zero || strings.HasPrefix(strings.TrimLeft(row, " "), "0 ") || strings.TrimSpace(row) == "0"
	}
	if !zero {
		t.Error("zero is not marked on the axis")
	}

	// Growing: nothing at the start, less than everything on the way.
	grow := "bars 5 9 4"
	if n := inked(t, grow, 40, 0, Lead); n != 0 {
		t.Errorf("%d cells at the very start", n)
	}
	if mid, end := inked(t, grow, 40, 0.2, Lead), inked(t, grow, 40, 1, Lead); mid >= end {
		t.Errorf("growing: %d cells part way, %d at the end", mid, end)
	}
}

// TestCandles: rising and falling candles are told apart, the heading gives
// the last close against the first open, and they come one at a time.
func TestCandles(t *testing.T) {
	cmd := "candle 10/14/9/13, 13/15/8/9 -title=ACME -unit=$ -from=09:30 -to=16:00"
	if inked(t, cmd, 40, 1, Up) == 0 || inked(t, cmd, 40, 1, Down) == 0 {
		t.Error("a candle that rose and one that fell are not told apart")
	}
	if h := text(t, cmd, 40, 1)[0]; !strings.HasSuffix(h, "$9 ▼ -10.00%") {
		t.Errorf("heading: %q, want the last close against the first open", h)
	}
	// One at a time: only the first candle half way.
	if inked(t, cmd, 40, 0.5, Down) != 0 {
		t.Error("the second candle is there before its time")
	}
	if h := text(t, cmd, 40, 0.5)[0]; !strings.Contains(h, "$13") {
		t.Errorf("half way the heading reads %q, want the first candle's close", h)
	}
}

// TestRankAndShare: a rank is sorted and drawn in proportion; a share
// splits its bar by the parts and lists each one's share, without figures
// when the parts are percentages.
func TestRankAndShare(t *testing.T) {
	got := text(t, "rank India:3.4, China:12.7 -title=CO2 -unit=Gt", 50, 1)
	if !strings.HasPrefix(got[1], "China ██") || !strings.HasSuffix(got[1], " 12.7 Gt") || !strings.HasPrefix(got[3], "India █") {
		t.Errorf("rank:\n%s", strings.Join(got, "\n"))
	}
	if long, short := strings.Count(got[1], "█"), strings.Count(got[3], "█"); long < 3*short {
		t.Errorf("12.7 against 3.4 is drawn %d cells against %d", long, short)
	}

	got = text(t, "share Coal:50, Gas:25, Other:25 -title=Power -unit=TWh", 43, 1)
	if got[0] != "Power"+strings.Repeat(" ", 43-5-len("total 100 TWh"))+"total 100 TWh" {
		t.Errorf("heading: %q", got[0])
	}
	// 43 columns, two gaps: 41 cells shared 50/25/25.
	if got[1] != strings.Repeat("█", 21)+" "+strings.Repeat("█", 10)+" "+strings.Repeat("█", 10) || got[2] != got[1] {
		t.Errorf("bar: %q", got[1])
	}
	if !strings.HasPrefix(got[4], "■ Coal    50%  50 TWh") || !strings.HasPrefix(got[6], "■ Other   25%") {
		t.Errorf("legend:\n%s", strings.Join(got[4:7], "\n"))
	}
	// Parts given as percentages are not repeated as figures.
	if pct := text(t, "share a:60, b:40 -unit=%", 40, 1); strings.Contains(pct[0], "total") || strings.Count(pct[4], "60") != 1 {
		t.Errorf("percentages repeated: %q / %q", pct[0], pct[4])
	}
}

// TestFigures: how a figure is written for its range and unit, and what is
// read as a time of day.
func TestFigures(t *testing.T) {
	for _, c := range []struct {
		lo, hi, v float64
		whole     bool
		mark      string
		want      string
	}{
		{0, 9, 9, true, "", "9"},
		{17790, 17912, 17912.4, false, "", "17,912"},
		{1.02, 1.09, 1.085, false, "$", "$1.085"},
		{-5, 5, -2.5, false, "$", "-$2.5"},
		{0, 2.5e6, 1.25e6, true, "", "1.25M"},
		{0, 8.1e9, 8.1e9, true, "", "8.1B"},
		{0, 100, 42, true, "%", "42%"},
		{0, 100, 42, true, "km", "42 km"},
	} {
		if got := scaleFor(c.lo, c.hi, c.mark, c.whole).figure(c.v); got != c.want {
			t.Errorf("%v in %v..%v -> %q, want %q", c.v, c.lo, c.hi, got, c.want)
		}
	}
	if _, ok := minutes("9:30"); !ok {
		t.Error("9:30 is a time")
	}
	for _, not := range []string{"", "Mon", "2019", "9:3", "25:00", "9.30"} {
		if _, ok := minutes(not); ok {
			t.Errorf("%q is not a time of day", not)
		}
	}
}
