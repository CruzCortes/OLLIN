// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Tool Catalog Tool
//
// /help-tools — every registered tool with its usage and examples. The
// catalog is GENERATED from the registry (each tool's Name, Description,
// Usage and Examples), never written by hand, so it cannot drift from the
// code: a tool appears here the moment it is registered.
//
// It is built once, on the first call, and every later call hands out the
// same slice. Nothing is registered after startup, so it never goes stale.

package systemtools

import (
	"context"
	"strings"
	"sync"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// Catalog is the /help-tools tool.
type Catalog struct {
	reg   *core.Registry
	once  sync.Once
	lines []string
}

// NewCatalog creates /help-tools over the registry it describes. It may be
// registered in that same registry: the catalog is built on first use,
// after every tool is in.
func NewCatalog(reg *core.Registry) *Catalog {
	return &Catalog{reg: reg}
}

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (c *Catalog) Name() string { return "help-tools" }

func (c *Catalog) Description() string {
	return "List every available tool with usage and examples."
}

func (c *Catalog) Usage() string { return "/help-tools" }

func (c *Catalog) Examples() []string {
	return []string{"/help-tools"}
}

/**
 * Execute - Opens the catalog, building it on the first call
 *
 * @param _ - Ignored
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (c *Catalog) Execute(_ context.Context, _ []string) (core.Result, error) {
	c.once.Do(c.build)
	return core.Result{
		Effects: []effects.Effect{effects.ShowTextEffect{
			Title: "Tool Catalog",
			Lines: c.lines,
		}},
	}, nil
}

// build writes the catalog from the registry.
func (c *Catalog) build() {
	tools := c.reg.List()
	lines := make([]string, 0, len(tools)*4+2)
	lines = append(lines,
		"Every command OLLIN understands. /help=<name> for one tool.",
		"AI agents: read /agent first (how to narrate and sequence), and",
		"/agent=<name> for the advice that goes with one command.",
		"")
	for _, t := range tools {
		lines = append(lines, detailLines(t)...)
		lines = append(lines, "")
	}
	c.lines = lines[:len(lines)-1] // drop the trailing blank
}

// detailLines is one tool's entry: its description, usage and examples.
// /help=<name> and /agent=<name> use it too, so all three agree.
func detailLines(t core.Tool) []string {
	lines := []string{
		"/" + t.Name() + " — " + t.Description(),
		"    usage:    " + t.Usage(),
	}
	if ex := t.Examples(); len(ex) > 0 {
		lines = append(lines, "    examples: "+strings.Join(ex, "   "))
	}
	return lines
}
