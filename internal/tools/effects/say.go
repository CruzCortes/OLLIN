// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Say Effect
//
// The side-effect emitted by /say (internal/tools/systemtools): asks the
// caller to write text in the talk area above the input, or to empty that
// area. The text is the writer's own, in the small markdown the talk area
// understands (internal/ui/feed); the tool does not interpret it.

package effects

// SayEffect asks the caller to write in the talk area, or to clear it.
type SayEffect struct {
	Text  string // what to write; lines are separated by "\n"
	Clear bool   // true = empty the talk area instead; Text unused
}

func (SayEffect) isEffect() {}
