// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Say, Agent Guide and Chart Tools: tests
//
// The three tools an AI agent talks through: text taken exactly as
// written, the guide built from the registry, and charts checked before
// they are shown.

package systemtools

import (
	"context"
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// TestSay: the text is kept as written with \n made a new line, no text
// clears the area, and too much is refused.
func TestSay(t *testing.T) {
	s := NewSay()
	if v, ok := core.Tool(s).(core.Verbatim); !ok || !v.Verbatim() {
		t.Fatal("/say must take its text as written")
	}

	res, err := s.Execute(context.Background(), []string{`# Fiji, M6.4\nDeep - very, very deep.`})
	if err != nil || len(res.Effects) != 1 {
		t.Fatalf("%v, %v", res, err)
	}
	if got := res.Effects[0].(effects.SayEffect); got.Clear || got.Text != "# Fiji, M6.4\nDeep - very, very deep." {
		t.Errorf("said %+v", got)
	}

	for _, none := range [][]string{nil, {"   "}} {
		res, _ = s.Execute(context.Background(), none)
		if len(res.Effects) != 1 || !res.Effects[0].(effects.SayEffect).Clear {
			t.Errorf("/say with %q -> %+v, want the area cleared", none, res)
		}
	}

	res, _ = s.Execute(context.Background(), []string{strings.Repeat("x", maxSay+1)})
	if len(res.Effects) != 0 || !strings.Contains(res.Text, "too long") {
		t.Errorf("a huge message -> %+v", res)
	}
}

// TestAgentGuide: the playbook with every command's usage, one command's
// usage and advice, and the general rule for a tool with no advice of its
// own.
func TestAgentGuide(t *testing.T) {
	reg := core.NewRegistry()
	reg.Register(NewSay())
	reg.Register(NewLook(&Eyes{}, nil, nil))
	a := NewAgent(reg)
	reg.Register(a)

	page := func(args ...string) (string, string) {
		t.Helper()
		res, err := a.Execute(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range res.Effects {
			if p, ok := e.(effects.ShowTextEffect); ok {
				return strings.Join(p.Lines, "\n"), res.Text
			}
		}
		return "", res.Text
	}

	all, _ := page()
	for _, want := range []string{"ALWAYS SAY WHAT YOU ARE DOING", "ollin play", "/say   /say=<text>", "/look   /look", "/agent   /agent[=<command>]"} {
		if !strings.Contains(all, want) {
			t.Errorf("the guide lacks %q", want)
		}
	}

	one, _ := page("say")
	if !strings.Contains(one, "usage:    /say=<text>") || !strings.Contains(one, "advice:") || !strings.Contains(one, "BEFORE the commands") {
		t.Errorf("/agent=say:\n%s", one)
	}
	// A tool with nothing to say about itself still gets the general rule.
	if own, _ := page("/agent"); !strings.Contains(own, "Say what you are doing") {
		t.Errorf("/agent=/agent:\n%s", own)
	}

	if text, status := page("nonsense"); text != "" || !strings.Contains(status, "unknown command: /nonsense") {
		t.Errorf("/agent=nonsense -> %q, %q", text, status)
	}
	if text, status := page("a", "b"); text != "" || !strings.Contains(status, "usage") {
		t.Errorf("/agent=a,b -> %q, %q", text, status)
	}
}

// TestChartTool: a chart is read as written, every example in the catalog
// can be drawn, and a bad chart is explained with nothing shown.
func TestChartTool(t *testing.T) {
	c := NewChart()
	if v, ok := core.Tool(c).(core.Verbatim); !ok || !v.Verbatim() {
		t.Fatal("/chart must take its text as written")
	}
	res, err := c.Execute(context.Background(), []string{"line 1, 2, -3 -title=A, B - C -secs=4"})
	if err != nil || len(res.Effects) != 1 {
		t.Fatalf("%+v, %v", res, err)
	}
	spec := res.Effects[0].(effects.ChartEffect).Spec
	if spec.Title != "A, B - C" || len(spec.Series[0].Values) != 3 || res.Text != "Chart: line, 3 values, over 4 s" {
		t.Errorf("%+v / %q", spec, res.Text)
	}
	// Every example in the catalog is a chart that can be drawn.
	for _, ex := range c.Examples() {
		res, _ := c.Execute(context.Background(), []string{strings.TrimPrefix(ex, "/chart=")})
		if len(res.Effects) != 1 {
			t.Errorf("%s -> %q", ex, res.Text)
		}
	}
	// What is wrong comes back in words, with nothing shown.
	res, _ = c.Execute(context.Background(), []string{"pie 1 2"})
	if len(res.Effects) != 0 || !strings.Contains(res.Text, "/chart: unknown kind") {
		t.Errorf("%+v", res)
	}
	if res, _ = c.Execute(context.Background(), nil); !strings.HasPrefix(res.Text, "usage: /chart=") {
		t.Errorf("bare /chart -> %q", res.Text)
	}
}
