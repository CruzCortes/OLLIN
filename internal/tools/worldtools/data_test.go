// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Data Tool: tests
//
// /data against real files in a temporary folder: a path with awkward
// characters, the flags, off, and everything that is refused.

package worldtools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// noRegions knows no country or state.
type noRegions struct{}

func (noRegions) Region(string) (*geo.Feature, bool) { return nil, false }

// runData runs /data on one line of text and gives back its answer and the
// DataEffect, if there was one.
func runData(t *testing.T, text string) (string, *effects.DataEffect) {
	t.Helper()
	var args []string
	if text != "" {
		args = []string{text}
	}
	res, err := NewData(noRegions{}).Execute(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range res.Effects {
		if d, ok := e.(effects.DataEffect); ok {
			return res.Text, &d
		}
	}
	return res.Text, nil
}

// TestDataTool: a file is shown at the default speed, flags change the
// speed, the title and the looping, off takes it away, and a bad path, file
// or flag is answered in words.
func TestDataTool(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "my storm -track, v=2.json")
	body := `{"title":"Storm","points":[{"lat":10,"lon":20,"t":1},{"lat":11,"lon":21,"t":2}]}`
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	// A path with spaces, dashes, commas and an equals sign of its own.
	text, ef := runData(t, file)
	if ef == nil || ef.Set == nil || ef.Beat != 350*time.Millisecond || ef.Once || ef.Pace != "fast" {
		t.Fatalf("%q -> %+v", text, ef)
	}
	if !strings.Contains(text, "Data: Storm (2 points, 2 time steps) near 10.5, 20.5; loops, fast") {
		t.Errorf("answer %q", text)
	}

	text, ef = runData(t, `"`+file+`" -speed=SF90 -once -title=Two dots - a test`)
	if ef == nil || ef.Beat != 90*time.Millisecond || !ef.Once || ef.Set.Title != "Two dots - a test" {
		t.Fatalf("%q -> %+v", text, ef)
	}
	// Letters whose lower case is longer or shorter in bytes do not move
	// where the flags are found.
	for _, name := range []string{"/tmp/\u023a", "/tmp/\u212a\u0130 x"} {
		path, flags, err := splitData(name + " -once")
		if _, once := flags["once"]; err != nil || path != name || !once {
			t.Errorf("splitData(%q -once) = %q %v %v", name, path, flags, err)
		}
	}
	if b, _ := Beat("normal"); b <= 350*time.Millisecond {
		t.Error("normal is not slower than fast")
	}
	if got := strings.Join(SpeedNames(), " "); got != "normal fast sf90" {
		t.Errorf("speeds %q", got)
	}

	// Off.
	if text, ef = runData(t, "off"); ef == nil || ef.Set != nil || text != "Data OFF" {
		t.Errorf("off: %q %+v", text, ef)
	}

	// What is refused, in words, without an effect.
	big := filepath.Join(dir, "big.json")
	if err := os.WriteFile(big, make([]byte, 9<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte(`{"points":[{"lat":200,"lon":1}]}`), 0o644)
	for input, want := range map[string]string{
		"":                           "usage: /data=",
		"storm.json":                 "is not a full path",
		filepath.Join(dir, "none"):   "there is no file at",
		dir:                          "is a folder",
		big:                          "at most 8 MB",
		bad:                          "points[0]: latitude 200 is out of range",
		file + " -speed=warp":        `there is no speed "warp" (there are: normal, fast, sf90)`,
		file + " -speed":             "-speed needs a value",
		file + " -once=yes":          "-once takes no value",
		file + " -title=a -title=b":  "-title is given twice",
		"https://example.com/a.json": "is not a full path",
	} {
		text, ef := runData(t, input)
		if ef != nil || !strings.Contains(text, want) {
			t.Errorf("%q: answer %q (effect %v), want one saying %q", input, text, ef != nil, want)
		}
	}
}
