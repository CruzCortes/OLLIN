// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Show Text Effect
//
// Emitted by tools whose output is multi-line reference text (/help,
// /help-tools): asks the caller to open a dismissible, scrollable text
// panel. The transient one-line status stays reserved for short outcomes.
//
// Lines is a reference to the tool's (usually cached) slice — the panel
// must treat it as read-only and never mutate or copy it; slices share
// their backing array, so opening the panel allocates nothing.

package effects

// ShowTextEffect asks the caller to display multi-line text in a panel.
type ShowTextEffect struct {
	Title string   // panel title ("OLLIN Help", "Tool Catalog")
	Lines []string // pre-split content; read-only, may be shared/cached
}

func (ShowTextEffect) isEffect() {}
