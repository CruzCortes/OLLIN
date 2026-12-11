// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Agent Guide Tool
//
// /agent is what an AI agent reads before it drives OLLIN: how to behave
// while doing it. /help-tools says what the commands ARE; this says how to
// use them well — tell the person what you are doing, play things in
// order, look before changing, tidy up — and /agent=<command> adds what
// one command's own tool has to say about itself (core.Advisor).
//
// The text is built from the registry, so a new tool's usage and advice
// appear here without this file changing.

package systemtools

import (
	"context"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// playbook is the guidance that belongs to no single command.
var playbook = []string{
	"HOW TO DRIVE OLLIN WELL (for an AI agent)",
	"",
	"You cannot see the screen. A person is watching it. Everything you do",
	"appears in front of them, so:",
	"",
	"1. ALWAYS SAY WHAT YOU ARE DOING. Before acting, /say what you are",
	"   about to show. After acting, /say a short summary of what was shown",
	"   and what it means. Never run commands in silence: a globe that moves",
	"   with no explanation tells the person nothing.",
	"2. PLAY, DO NOT FIRE. Give the whole sequence to one `ollin play`: each",
	"   line waits until the one before it has finished (text typed out and",
	"   read, flight landed, ground still). The order of the lines IS the",
	"   timeline. `ollin send` runs everything at once and is for questions",
	"   (/look, /agent, /help-tools) and single commands.",
	"3. LOOK FIRST. Start with /look to learn what is already on screen, and",
	"   leave alone what you did not put there unless asked to clear it.",
	"4. ONE THING AT A TIME. Fly to a place, let it be seen, then say what it",
	"   is. /wait=<seconds> in a play holds the screen still for that long.",
	"5. REAL AND MAKE-BELIEVE. /destruction draws invented damage, waves and",
	"   tolls. When you show real events, hide the invented toll",
	"   (/destruction=readout,off) and say which figures are real.",
	"6. KEEP IT SHORT. The talk area holds 10 lines about 70 columns wide.",
	"   Two to five lines a message. Figures go in a table.",
	"   Data with a shape (a day of prices, counts by hour, things compared,",
	"   a whole in parts) goes in a /chart, introduced by a /say and held",
	"   with /wait before the next /say replaces it.",
	"   Data with a PLACE (something per country or state, a storm's track,",
	"   a cloud, a radius around a point, things at places) goes on the globe",
	"   with /data: write a small file, give its full path. /agent=data has",
	"   the process, the format and the rule about trusting nothing you",
	"   download.",
	"7. THE STATUS LINE IS NOT YOURS. The line just above the input belongs",
	"   to OLLIN (command results, errors). Talk only through /say.",
	"",
	"A GOOD ANSWER TO \"any earthquakes today?\" (after looking them up):",
	"",
	`  ollin play "/say=Checking today's earthquakes. Largest five, in order." \`,
	`            "/destruction=reset" "/world=faults,on" "/destruction=readout,off" \`,
	`            "/destruction=quake,-10.52,164.78 -mag=5.3" \`,
	`            "/say=**Solomon Islands**, M5.3, 12:47 UTC. Shallow, offshore." \`,
	`            "/destruction=quake,-21.93,-179.59 -mag=6.4" \`,
	`            "/say=| LARGEST | DEPTH | WHERE |\n| M6.4 | 575 km | Fiji |\nToo deep to do damage. The marks on the globe are real; the damage OLLIN draws is not."`,
	"",
	"COMMANDS (ask /agent=<name> for one command's usage and advice)",
}

// Agent is the /agent tool.
type Agent struct {
	reg *core.Registry
}

// NewAgent creates /agent backed by the registry it describes.
func NewAgent(reg *core.Registry) *Agent { return &Agent{reg: reg} }

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (*Agent) Name() string { return "agent" }

func (*Agent) Description() string {
	return "For AI agents: how to drive OLLIN well (say what you do, play in order, look first). /agent=<command> gives one command's usage and the advice that goes with it."
}

func (*Agent) Usage() string { return "/agent[=<command>]" }

func (*Agent) Examples() []string {
	return []string{"/agent", "/agent=destruction", "/agent=say"}
}

/**
 * Execute - Opens the guide, or one command's usage and advice
 *
 * @param args - Nothing, or one command's name
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (a *Agent) Execute(_ context.Context, args []string) (core.Result, error) {
	args, flags := core.SplitFlags(args)
	if bad := flags.Unknown(); bad != "" || len(args) > 1 {
		return core.Result{Text: "usage: " + a.Usage()}, nil
	}

	if len(args) == 1 {
		name := strings.TrimPrefix(strings.ToLower(args[0]), "/")
		t, ok := a.reg.Get(name)
		if !ok {
			return core.Result{Text: "unknown command: /" + name + "   (bare /agent lists them)"}, nil
		}
		lines := detailLines(t)
		lines = append(lines, "", "advice:")
		lines = append(lines, adviceLines(t)...)
		return core.Result{
			Text:    "Agent guide: /" + name,
			Effects: []effects.Effect{effects.ShowTextEffect{Title: "Agent Guide: /" + name, Lines: lines}},
		}, nil
	}

	lines := append([]string(nil), playbook...)
	lines = append(lines, "")
	for _, t := range a.reg.List() {
		lines = append(lines, "  /"+t.Name()+"   "+t.Usage())
	}
	return core.Result{
		Text:    "Agent guide",
		Effects: []effects.Effect{effects.ShowTextEffect{Title: "Agent Guide", Lines: lines}},
	}, nil
}

// adviceLines is what a tool says about itself, or the general rule when
// it says nothing.
func adviceLines(t core.Tool) []string {
	adv, ok := t.(core.Advisor)
	if !ok || len(adv.Advice()) == 0 {
		return []string{"  - Say what you are doing before it and what was shown after it (/say)."}
	}
	out := make([]string, 0, len(adv.Advice()))
	for _, line := range adv.Advice() {
		out = append(out, "  - "+line)
	}
	return out
}
