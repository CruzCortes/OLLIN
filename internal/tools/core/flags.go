// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Tool Flags
//
// A flag is a switch that changes how a tool behaves without being one of
// the things it acts on: /tp=usa,indiana -highlight still teleports to
// Indiana; the flag only adds the highlight.
//
// To a tool, a flag is simply an argument that starts with "-" and a
// letter. That is the one shape a tool sees: the slash-command parser
// moves flags to the end of the arguments, whether the line was typed or
// sent with `ollin send`. A tool that takes flags separates them with
// SplitFlags.
//
// A flag may carry a value after "=": -mag=7.5, -from=usa.arizona. Commas
// separate arguments, so a value never contains one; a place inside a
// value is written with dots (usa.arizona).

package core

import (
	"strings"

	"github.com/CruzCortes/OLLIN/internal/command/parser"
)

// Flags is the set of flags a tool was called with: name (without its "-")
// to value. A flag given without a value has the value "".
type Flags map[string]string

// Has reports whether a flag was given, with or without a value.
func (f Flags) Has(name string) bool {
	_, ok := f[name]
	return ok
}

/**
 * SplitFlags - Separates a tool's arguments from its flags
 *
 * A flag given twice keeps its last value.
 *
 * @param args - Arguments as the tool received them
 * @returns []string - The arguments, in order
 * @returns Flags - The flags, names lowercased, values trimmed
 * @example
 * rest, flags := core.SplitFlags([]string{"usa", "indiana", "-highlight"})
 * // rest = ["usa", "indiana"], flags.Has("highlight")
 * _, flags = core.SplitFlags([]string{"-mag=7.5"})
 * // flags["mag"] == "7.5"
 */
func SplitFlags(args []string) ([]string, Flags) {
	var rest []string
	flags := Flags{}
	for _, a := range args {
		if parser.IsFlag(a) {
			name, value, _ := strings.Cut(a[1:], "=")
			flags[strings.ToLower(name)] = strings.TrimSpace(value)
		} else {
			rest = append(rest, a)
		}
	}
	return rest, flags
}

/**
 * Unknown - Finds a flag the tool does not take
 *
 * @param known - The flags the tool takes, without their "-"
 * @returns string - The unknown flag that sorts first, with its "-", or
 *                   "" if there is none
 */
func (f Flags) Unknown(known ...string) string {
	worst := ""
next:
	for name := range f {
		for _, k := range known {
			if name == k {
				continue next
			}
		}
		// Maps have no order; report the same flag every time.
		if worst == "" || name < worst {
			worst = name
		}
	}
	if worst == "" {
		return ""
	}
	return "-" + worst
}
