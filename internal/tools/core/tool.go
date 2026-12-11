// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Tool Contract
//
// The contract every OLLIN tool implements, whatever its domain folder
// (maptools, worldtools, airtools, ...). A tool has TWO callers with one
// contract:
//
//   1. The user, via slash commands in the chat input (/tp=mexico).
//   2. An AI agent, which sends the same slash commands from outside with
//      `ollin send` ("show me X" -> the agent decides to teleport there).
//
// Tools know nothing of the screen: they never import bubbletea, lipgloss
// or tui. A tool returns data, a Result holding text to read and typed
// effects, and the TUI applies the effects. A mistake the user can fix (an
// unknown place) is said in Result.Text rather than returned as an error,
// so a caller always has something to show.

package core

import (
	"context"

	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// Tool is one command, for a person or an AI agent to run.
type Tool interface {
	// Name is the command name without the slash ("tp").
	Name() string
	// Description is a one-line summary, used by /help and /help-tools
	// (generated from the registry so it cannot drift).
	Description() string
	// Usage is the human-readable invocation form ("/tp=<country>[,<state>]").
	Usage() string
	// Examples are ready-to-type invocations ("/tp=mexico,durango"), shown
	// in /help-tools.
	Examples() []string
	// Execute runs the tool. Recoverable problems (bad input, no match) are
	// reported in Result.Text with a nil error; error is for real failures.
	Execute(ctx context.Context, args []string) (Result, error)
}

// Result is a tool's outcome: text for the caller, effects for the app.
type Result struct {
	Text    string           // outcome line ("→ Durango, Mexico" / "unknown place: xyz")
	Effects []effects.Effect // typed side-effects the caller applies (may be empty)
}

// Verbatim is implemented by a tool whose argument is free text (/say):
// commas, dashes and spacing in it mean nothing to the command grammar.
// The dispatcher gives such a tool everything after the "=" as ONE
// argument, as written but for the space round it, or no argument when
// there is nothing there.
type Verbatim interface {
	Verbatim() bool
}

// Advisor is implemented by a tool that has something to tell an AI agent
// about using it well: what to say alongside it, what to wait for, what
// not to do. /agent hands this out; a person never needs it.
type Advisor interface {
	Advice() []string
}
