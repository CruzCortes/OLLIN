// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Say Tool
//
// /say=<text> writes in the talk area above the input: the place where
// whoever is driving OLLIN from outside (an AI agent, a script) tells the
// person at the screen what it is doing and what it found. The text is
// typed out a letter at a time.
//
// Everything after the "=" is the text, exactly as written (core.Verbatim):
// commas and dashes are not arguments or flags here. A command is one
// line, so a new line is written as the two characters \n. The talk area
// understands a little markdown; see internal/ui/feed for the list.
//
// Bare /say empties the talk area.

package systemtools

import (
	"context"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// maxSay is the longest text taken, in bytes: the talk area shows ten
// lines, and nothing longer than a few of them is read on a globe.
const maxSay = 2000

// Say is the /say tool.
type Say struct{}

// NewSay creates /say.
func NewSay() *Say { return &Say{} }

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (*Say) Name() string { return "say" }

func (*Say) Description() string {
	return `Write in the talk area above the input, typed out a letter at a time; this is how an agent talks to the person at the screen. Everything after the "=" is the text. \n starts a new line. Markdown: # heading, **bold**, ` + "`code`" + `, - bullet, > aside, and a | table | whose first row is labels (figures to point out). Bare /say clears the area.`
}

func (*Say) Usage() string { return `/say=<text>   |   /say   (clears)` }

func (*Say) Examples() []string {
	return []string{
		`/say=Looking up today's earthquakes.`,
		`/say=# Fiji, M6.4\nVery deep (575 km), so **barely felt** at the surface.`,
		`/say=| MAGNITUDE | DEPTH | WHERE |\n| 6.4 | 575 km | Fiji region |`,
		`/say`,
	}
}

// Verbatim: the text is not split into arguments.
func (*Say) Verbatim() bool { return true }

// Advice is for an AI agent talking to the person at the screen.
func (*Say) Advice() []string {
	return []string{
		"Say what you are about to do BEFORE the commands that do it, and what was found AFTER them: one or two short sentences each.",
		"The talk area is about 70 columns wide and shows the last 10 lines. Keep a message to 2-5 lines; older lines scroll away.",
		"Put the figures that matter (magnitude, depth, place, time) in a table: it is drawn as a boxed readout.",
		"What OLLIN draws for a disaster is make-believe. When the events are real, say which figures are real (yours) and that the damage on screen is not.",
		"Do not paste raw data or long lists; the person reads this at a glance beside a moving globe.",
	}
}

/**
 * Execute - Writes the text in the talk area, or clears it when there is none
 *
 * @param args - The text, as one argument exactly as written
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (*Say) Execute(_ context.Context, args []string) (core.Result, error) {
	text := strings.TrimSpace(strings.Join(args, ","))
	if text == "" {
		return core.Result{Effects: []effects.Effect{effects.SayEffect{Clear: true}}}, nil
	}
	if len(text) > maxSay {
		return core.Result{Text: "/say: too long (keep it to a few lines)"}, nil
	}
	// A command is one line; \n is how a new line is written in it.
	text = strings.ReplaceAll(text, `\n`, "\n")
	return core.Result{Effects: []effects.Effect{effects.SayEffect{Text: text}}}, nil
}
