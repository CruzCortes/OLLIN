// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Chart Tool
//
// /chart=<kind> <data> [-flags] shows a chart in the talk area above the
// input: a day's prices as a line or candles, counts by hour as bars,
// countries compared, a whole split into its parts. The chart takes the
// whole area (ten rows) and animates as its flags say.
//
// Everything after the "=" is the chart, as written (core.Verbatim): its
// grammar is its own, because data is full of commas and minus signs. It
// is read and checked by internal/chart, where the grammar is set out;
// what is wrong with a command comes back in words.

package systemtools

import (
	"context"
	"fmt"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/chart"
	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// Chart is the /chart tool.
type Chart struct{}

// NewChart creates /chart.
func NewChart() *Chart { return &Chart{} }

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (*Chart) Name() string { return "chart" }

func (*Chart) Description() string {
	return "Show a chart in the talk area above the input; it takes the whole area (10 rows) and animates. Kinds: line (a trend, 1-3 series), area (one trend, filled), candle (open/high/low/close), bars (amounts side by side, from zero), rank (named amounts, largest first, up to 8), share (one whole in up to 6 parts). Values are plain numbers separated by commas or spaces; named values are name:value; series are separated by ;. Flags: -title -note -unit -from -to (the ends of the x axis; two clock times make the animation a clock) -anim=draw|grow|none -secs=<0.5-30> -mark=max|min|first|last|<n> (bars) -keep (rank)."
}

func (*Chart) Usage() string {
	return "/chart=<" + strings.Join(chart.Kinds(), "|") + "> <data> [-title=..] [-note=..] [-unit=..] [-from=.. -to=..] [-anim=draw|grow|none] [-secs=<n>] [-mark=..] [-keep]"
}

func (*Chart) Examples() []string {
	return []string{
		"/chart=line 17820, 17835, 17790, 17860, 17912 -title=NASDAQ Composite -from=09:30 -to=16:00 -secs=5",
		"/chart=line Asia: 1 2 3 5; Europe: 2 3 3 4 -title=Cases by region -from=Mon -to=Thu",
		"/chart=area 412, 415, 419, 421, 424 -title=CO2 at Mauna Loa -unit=ppm -from=2019 -to=2023",
		"/chart=candle 101/105/99/103, 103/108/102/107, 107/109/100/101 -title=ACME -unit=$ -from=09:30 -to=16:00",
		"/chart=bars 00:3, 04:1, 08:6, 12:9, 16:4, 20:2 -title=Earthquakes by hour -mark=max",
		"/chart=rank China:12.7, United States:5.9, India:3.4, Russia:2.0 -title=CO2 emitted, 2023 -unit=Gt",
		"/chart=share Coal:35, Gas:23, Hydro:15, Nuclear:9, Wind and solar:13, Other:5 -title=World electricity -unit=%",
	}
}

// Verbatim: the chart is read by its own grammar, not split into arguments.
func (*Chart) Verbatim() bool { return true }

// Advice is for an AI agent choosing and pacing a chart.
func (*Chart) Advice() []string {
	return []string{
		"Pick the kind by what the data must show. A trend over time: line (area for one series you want filled). Prices with open/high/low/close: candle. Amounts per hour, day or class: bars. A few named things compared: rank. One whole split into parts: share. A single number, or two or three: no chart, a /say table.",
		"The chart takes the whole talk area and wipes what was said before it. Say what it is going to show FIRST (/say), then the chart, then say what it showed: the next /say replaces the chart, so leave it up a while (/wait=3 in a play).",
		"Always give -title, and -unit when the figures have one. For anything over time give -from and -to: they label the two ends of the x axis. When both are clock times (09:30, 16:00) the heading runs a clock while the chart draws, so a day is watched going by.",
		"Use -secs to pace it: 4 to 8 seconds for a day of prices so the shape can be followed, 2 to 3 for bars. -anim=none shows it at once.",
		"Give real data you looked up, every point of it; never invent points to fill a line. Say where it came from in -note (\"Source: USGS\").",
		"bars always start at zero, so they compare truly; a line or candles show only their own range, so a small move looks large. The top and bottom of the range are printed on the axis: mention the size of the move in words too.",
		"At most 3 series on a line, 8 things in a rank, 6 parts in a share (fold the tail into \"Other\"). More cannot be read at this size.",
		"Never put two measures with different units on one chart. Show two charts, one after the other.",
		"A flag's value runs to the next \" -word\", so titles may hold spaces and commas, but not a space followed by a dash and a letter.",
	}
}

/**
 * Execute - Reads the chart and asks for it to be shown
 *
 * What is wrong with the chart comes back in words, with nothing shown.
 *
 * @param args - The chart, as one argument exactly as written
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (c *Chart) Execute(_ context.Context, args []string) (core.Result, error) {
	text := strings.TrimSpace(strings.Join(args, ","))
	if text == "" {
		return core.Result{Text: "usage: " + c.Usage()}, nil
	}
	spec, err := chart.Parse(text)
	if err != nil {
		return core.Result{Text: "/chart: " + err.Error()}, nil
	}
	n := len(spec.Candles)
	if n == 0 {
		n = len(spec.Series[0].Values)
	}
	what := fmt.Sprintf("Chart: %s, %d values", spec.Kind, n)
	if len(spec.Series) > 1 {
		what = fmt.Sprintf("Chart: %s, %d series of %d values", spec.Kind, len(spec.Series), n)
	}
	if spec.Seconds > 0 {
		what += fmt.Sprintf(", over %g s", spec.Seconds)
	}
	return core.Result{Text: what, Effects: []effects.Effect{effects.ChartEffect{Spec: spec}}}, nil
}
