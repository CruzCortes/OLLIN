// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Chart Specification: tests
//
// Every chart comes from Parse, so the tests go through it: one command
// of every kind read correctly, and every mistake a command can make
// refused in words that name the fix.

package chart

import (
	"strings"
	"testing"
)

// TestParseEveryKind reads one command of each kind and checks the data,
// the flags, and what is settled when no flag says: how it appears, for
// how long, and a rank's order.
func TestParseEveryKind(t *testing.T) {
	s, err := Parse("line 17820, 17835.5 17790,-3 -title=NASDAQ Composite, 4 Dec -from=09:30 -to=16:00 -secs=5 -unit=pts")
	if err != nil {
		t.Fatal(err)
	}
	if s.Kind != Line || len(s.Series) != 1 || len(s.Series[0].Values) != 4 || s.Series[0].Values[3] != -3 {
		t.Errorf("line: %+v", s)
	}
	if s.Title != "NASDAQ Composite, 4 Dec" || s.From != "09:30" || s.To != "16:00" || s.Unit != "pts" {
		t.Errorf("flags: %+v", s)
	}
	if s.Anim != Draw || s.Seconds != 5 {
		t.Errorf("a line is drawn, over the seconds asked: %v %v", s.Anim, s.Seconds)
	}

	s, err = Parse("LINE Asia: 1 2 3; Europe: 2,3,5 -anim=none")
	if err != nil || len(s.Series) != 2 || s.Series[1].Name != "Europe" || s.Series[1].Values[2] != 5 || s.Anim != None || s.Seconds != 0 {
		t.Errorf("two series: %+v, %v", s, err)
	}

	s, err = Parse("candle 101/105/99/103, 103/108/102/107")
	if err != nil || len(s.Candles) != 2 || s.Candles[1] != (OHLC{103, 108, 102, 107}) || s.Anim != Draw {
		t.Errorf("candles: %+v, %v", s, err)
	}

	s, err = Parse("bars Mon:12, Tue:15, New Year: 9 -mark=max -title=Dash - in a title")
	if err != nil || s.Labels[2] != "New Year" || s.Series[0].Values[2] != 9 || s.Mark != 1 || s.Anim != Grow || s.Seconds != 3 {
		t.Errorf("bars: %+v, %v", s, err)
	}
	if s.Title != "Dash - in a title" {
		t.Errorf("a dash with a space after it is not a flag: %q", s.Title)
	}
	if s, err = Parse("bars 3 5 -8 13 -mark=3"); err != nil || len(s.Labels) != 4 || s.Labels[0] != "" || s.Mark != 2 {
		t.Errorf("bare bars: %+v, %v", s, err)
	}

	s, err = Parse("rank India:3.4, China:12.7, United States:5.9 -unit=Gt")
	if err != nil || strings.Join(s.Labels, "|") != "China|United States|India" || s.Series[0].Values[0] != 12.7 {
		t.Errorf("rank is largest first: %+v, %v", s, err)
	}
	if s, _ = Parse("rank India:3.4, China:12.7 -keep"); s.Labels[0] != "India" {
		t.Errorf("-keep keeps the order given: %v", s.Labels)
	}

	s, err = Parse("share Coal:35, Gas:23, Other:42 -note=Source: Ember")
	if err != nil || len(s.Labels) != 3 || s.Note != "Source: Ember" {
		t.Errorf("share: %+v, %v", s, err)
	}
}

// TestParseRefusals: what is wrong with a command is said in words that
// name the fix.
func TestParseRefusals(t *testing.T) {
	for cmd, want := range map[string]string{
		"":                                    "which kind",
		"pie 1 2 3":                           "unknown kind",
		"line":                                "wants values",
		"line 5":                              "at least 2",
		"line 1 two 3":                        "not a number",
		"line 1 2 NaN":                        "not a number",
		"line a: 1 2; b: 1 2; c: 1 2; d: 1 2": "too many series",
		"line a: 1 2 3; b: 1 2":               "same number",
		"line 1 2; 3 4":                       "need names",
		"area a: 1 2; b: 3 4":                 "one series",
		"candle 1/2/3":                        "open/high/low/close",
		"candle 5/4/1/3, 1/2/0/1":             "high and low must hold",
		"candle 1/2/0/1":                      "at least 2",
		"bars 1":                              "2 to 60",
		"bars a:1, 2":                         "has no name",
		"rank 1 2 3":                          "named values",
		"rank a:1, b:-2":                      "above zero",
		"share a:1, b:2, c:3, d:4, e:5, f:6, g:7": "Other",
		"share a:1, b:0":                             "above zero",
		"line 1 2 -colour=red":                       "unknown flag -colour",
		"line 1 2 -title":                            "wants a value",
		"line 1 2 -title=a -title=b":                 "given twice",
		"line 1 2 -secs=99":                          "-secs wants",
		"line 1 2 -anim=spin":                        "draw, grow or none",
		"line 1 2 -anim=grow":                        "is drawn",
		"line 1 2 -anim=none -secs=2":                "nothing to time",
		"line 1 2 -from=09:30":                       "go together",
		"line 1 2 -mark=max":                         "-mark is for bars",
		"bars 1 2 -mark=9":                           "from 1 to 2",
		"bars 1 2 -keep":                             "-keep is for rank",
		"rank a:1, b:2 -from=x -to=y":                "has none",
		"rank a:1, b:2 -anim=draw":                   "rank grows",
		"line 1 2 -title=" + strings.Repeat("x", 61): "too long",
	} {
		if _, err := Parse(cmd); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q -> %v, want an error about %q", cmd, err, want)
		}
	}
}
