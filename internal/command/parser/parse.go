// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Slash Command Parser
//
// Parses a slash command, whether typed into the chat input or sent with
// `ollin send`. Grammar:
//
//   /name              bare command            (/help)
//   /name=a,b,...      command with arguments  (/tp=mexico,durango)
//   ... -flag          a flag: a switch that changes how the command
//                      behaves                 (/tp=usa,indiana -highlight)
//
// A flag is a word that starts with "-" and a letter, standing on its own
// (after a space or a comma). It may be written anywhere; the parser moves
// flags to the END of Args, lowercased and still carrying their "-", so a
// tool finds them with core.SplitFlags. A dash inside a word is not a
// flag: /tp=guinea-bissau is one argument. A flag may carry a value after
// its own "=": -mag=7.5, -from=usa.arizona. Only the flag's name is
// lowercased; its value is kept as written.
//
// Parsing is purely syntactic: it never knows which commands exist. The
// dispatcher resolves the parsed name against the tool registry, so the
// parser and the tool set change independently. Input that does not start
// with "/" is not a command.

package parser

import "strings"

// Call is one parsed slash command.
type Call struct {
	Name string   // lowercased command name, without the leading "/"
	Args []string // comma-separated arguments, trimmed, then flags ("-highlight"); nil if none
	Raw  string   // the original input, trimmed
}

/**
 * Parse - Parses input into a Call if it is a slash command
 *
 * @param input - The text as submitted
 * @returns Call - The parsed command
 * @returns bool - False when the input is not a command
 * @example
 * call, ok := parser.Parse("/tp=mexico, durango")
 * // call = {Name: "tp", Args: ["mexico", "durango"]}
 * call, ok = parser.Parse("/tp=usa,indiana -highlight")
 * // call = {Name: "tp", Args: ["usa", "indiana", "-highlight"]}
 */
func Parse(input string) (Call, bool) {
	s := strings.TrimSpace(input)
	if !strings.HasPrefix(s, "/") {
		return Call{}, false
	}

	body := s[1:]
	name, argStr, hasArgs := strings.Cut(body, "=")
	var flags []string
	name, flags = liftFlags(name, flags)
	name = strings.ToLower(name)
	if name == "" {
		return Call{}, false
	}

	var args []string
	if hasArgs {
		for _, a := range strings.Split(argStr, ",") {
			if a, flags = liftFlags(a, flags); a != "" {
				args = append(args, a)
			}
		}
	}
	args = append(args, flags...)

	return Call{Name: name, Args: args, Raw: s}, true
}

/**
 * liftFlags - Takes the flags out of one piece of a command
 *
 * @param part - The command's name, or one of its arguments
 * @param flags - The flags found so far
 * @returns string - What is left, with single spaces between its words
 * @returns []string - The flags found so far, with this piece's added
 */
func liftFlags(part string, flags []string) (string, []string) {
	words := strings.Fields(part)
	kept := words[:0]
	for _, w := range words {
		if IsFlag(w) {
			name, value, has := strings.Cut(w, "=")
			if w = strings.ToLower(name); has {
				w += "=" + value
			}
			flags = append(flags, w)
		} else {
			kept = append(kept, w)
		}
	}
	return strings.Join(kept, " "), flags
}

/**
 * IsFlag - Reports whether a word is a flag: "-" followed by a letter
 *
 * @param word - One word, no spaces ("-highlight")
 * @returns bool - False for "-", "-5" and words with the dash inside
 */
func IsFlag(word string) bool {
	if len(word) < 2 || word[0] != '-' {
		return false
	}
	c := word[1]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
