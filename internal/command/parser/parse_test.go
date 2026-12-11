// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Slash Command Parser: tests
//
// One table of inputs: arguments and their spacing, flags wherever they
// are written, dashes that are not flags, and text that is not a command.

package parser

import (
	"reflect"
	"testing"
)

// TestParse checks the name, the arguments and the lifted flags of each
// input, and that text without a command name is refused.
func TestParse(t *testing.T) {
	cases := []struct {
		in       string
		wantOK   bool
		wantName string
		wantArgs []string
	}{
		{"/tp=mexico", true, "tp", []string{"mexico"}},
		{"/tp=mexico,durango", true, "tp", []string{"mexico", "durango"}},
		{"/tp=mexico, durango", true, "tp", []string{"mexico", "durango"}},
		{"/TP=USA, Indiana", true, "tp", []string{"USA", "Indiana"}},
		{"  /help  ", true, "help", nil},
		{"/tp=usa,indiana -highlight", true, "tp", []string{"usa", "indiana", "-highlight"}},
		{"/tp=usa, indiana,-Highlight", true, "tp", []string{"usa", "indiana", "-highlight"}},
		{"/tp -highlight =usa", true, "tp", []string{"usa", "-highlight"}},
		{"/tp=saudi  arabia -highlight", true, "tp", []string{"saudi arabia", "-highlight"}},
		{"/tp=guinea-bissau", true, "tp", []string{"guinea-bissau"}},
		{"/help -x", true, "help", []string{"-x"}},
		{"/zoom=-5", true, "zoom", []string{"-5"}},
		{"/destruction=quake,mexico,oaxaca -Mag=7.5", true, "destruction", []string{"quake", "mexico", "oaxaca", "-mag=7.5"}},
		{"/destruction=nuke,france -from=usa.Arizona -size=huge", true, "destruction", []string{"nuke", "france", "-from=usa.Arizona", "-size=huge"}},
		{"/tp=", true, "tp", nil},
		{"hello world", false, "", nil},
		{"/", false, "", nil},
		{"/ =x", false, "", nil},
		{"", false, "", nil},
	}

	for _, c := range cases {
		call, ok := Parse(c.in)
		if ok != c.wantOK {
			t.Errorf("Parse(%q) ok = %v, want %v", c.in, ok, c.wantOK)
			continue
		}
		if !ok {
			continue
		}
		if call.Name != c.wantName {
			t.Errorf("Parse(%q) name = %q, want %q", c.in, call.Name, c.wantName)
		}
		if !reflect.DeepEqual(call.Args, c.wantArgs) {
			t.Errorf("Parse(%q) args = %v, want %v", c.in, call.Args, c.wantArgs)
		}
	}
}
