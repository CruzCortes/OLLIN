// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Tool Flags: tests
//
// SplitFlags over a mixed line of arguments and flags, with Has and
// Unknown on the flags it gives back.

package core

import (
	"reflect"
	"testing"
)

// TestSplitFlags: flags are taken out wherever they stand and their names
// lowercased; a name with a dash in it and a negative number stay
// arguments; Unknown names the flag a tool does not take.
func TestSplitFlags(t *testing.T) {
	rest, flags := SplitFlags([]string{"usa", "-Highlight", "indiana", "guinea-bissau", "-5", "-Mag=7.5"})
	if want := []string{"usa", "indiana", "guinea-bissau", "-5"}; !reflect.DeepEqual(rest, want) {
		t.Errorf("arguments = %v, want %v", rest, want)
	}
	if !flags.Has("highlight") || flags["mag"] != "7.5" || len(flags) != 2 {
		t.Errorf("flags = %v, want highlight and mag=7.5", flags)
	}
	if flags.Has("from") {
		t.Error("Has reports a flag that was not given")
	}
	delete(flags, "mag")
	if bad := flags.Unknown("highlight"); bad != "" {
		t.Errorf("Unknown = %q for a known flag", bad)
	}
	if bad := flags.Unknown("other"); bad != "-highlight" {
		t.Errorf("Unknown = %q, want -highlight", bad)
	}
}
