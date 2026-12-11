// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Chart Specification
//
// What a chart IS, apart from how it is drawn: its kind, its data, its
// labels and how it is to be animated. /chart (internal/tools/systemtools)
// reads one out of a command; the talk area (internal/ui/feed) hands it to
// the painter (internal/ui/plot). No drawing and no UI here.
//
// The command, after "/chart=":
//
//     <kind> <data> [-flag[=value]]...
//
// Six kinds, each for one job:
//
//     line    a trend over time; one to three series
//                 line 17820, 17835, 17790, 17912
//                 line Asia: 1 2 3; Europe: 2 3 5
//     area    the same for ONE series, filled beneath
//     candle  open/high/low/close through a period
//                 candle 101/105/99/103, 103/108/102/107
//     bars    amounts side by side: a count per hour, per day, per class.
//             Always from zero; values below zero hang beneath it
//                 bars Mon:12, Tue:15, Wed:9
//                 bars 3 5 8 13
//     rank    named amounts compared, largest first; up to 8
//                 rank China:12.7, United States:5.9, India:3.4
//     share   one whole split into up to 6 parts
//                 share Coal:35, Gas:23, Hydro:15, Other:27
//
// Numbers are plain: 17912.5, -3, 1e6. Values are separated by commas or
// spaces; where values have names (bars, rank, share) by commas, each
// "name:value". Series are separated by ";", each "name: values".
//
// A flag starts at a space followed by "-" and a letter, and its value
// runs to the next flag, so a value may hold spaces and commas:
//
//     -title=NASDAQ Composite, 4 Dec    the heading
//     -note=Source: USGS                a dim line under the heading
//     -unit=$                           written with the figures
//     -from=09:30 -to=16:00             what the two ends of the x axis
//                                       are. Two clock times make the
//                                       animation a clock: the heading
//                                       shows the time as the line is
//                                       drawn
//     -anim=draw|grow|none              how it appears (see Anim)
//     -secs=4                           how long that takes, 0.5 to 30
//     -mark=max|min|first|last|<n>      bars: the one to point out
//     -keep                             rank: keep the order given

package chart

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Kind is what sort of chart it is.
type Kind string

// The six kinds; the file's header says what each is for.
const (
	Line   Kind = "line"
	Area   Kind = "area"
	Candle Kind = "candle"
	Bars   Kind = "bars"
	Rank   Kind = "rank"
	Share  Kind = "share"
)

/**
 * Kinds - Lists every kind, in the order they are documented
 *
 * @returns []string - The names as they are written in a command
 */
func Kinds() []string {
	return []string{string(Line), string(Area), string(Candle), string(Bars), string(Rank), string(Share)}
}

// Anim is how a chart appears.
type Anim string

const (
	Draw Anim = "draw" // revealed left to right, as time passing
	Grow Anim = "grow" // everything at once, raised from nothing to its size
	None Anim = "none" // shown whole, at once
)

// The limits a chart is held to. They are what fits the talk area and
// what a person can read in it.
const (
	MaxSeries  = 3    // lines on one chart
	MaxPoints  = 2000 // values in one series, or candles
	MaxBars    = 60   // bars
	MaxRanked  = 8    // rows of a rank
	MaxParts   = 6    // parts of a share
	MinSeconds = 0.5  // the shortest animation
	MaxSeconds = 30.0 // the longest

	defaultSeconds = 3.0 // an animation nobody timed
	maxText        = 60  // characters in a title, a note, a name
)

// Series is one named run of values.
type Series struct {
	Name   string
	Values []float64
}

// OHLC is one candle.
type OHLC struct {
	Open, High, Low, Close float64
}

// Spec is one chart, checked: a Spec that Parse returned can be drawn.
type Spec struct {
	Kind  Kind
	Title string
	Note  string
	Unit  string

	Series  []Series // line: 1-3; area, bars, rank, share: exactly 1
	Labels  []string // bars, rank, share: a name per value ("" = none)
	Candles []OHLC   // candle

	From, To string // what the ends of the x axis are; "" = unlabelled

	Anim    Anim
	Seconds float64 // how long the animation takes; 0 when Anim is None
	Mark    int     // bars: index of the one pointed out; -1 = none
}

/**
 * Parse - Reads a chart out of the text of a /chart command
 *
 * @param text - Everything after "/chart=", as written
 * @returns Spec - The chart, checked and ready to draw
 * @returns error - What is wrong, in words for whoever wrote the command
 */
func Parse(text string) (Spec, error) {
	body, flags, err := splitFlags(text)
	if err != nil {
		return Spec{}, err
	}
	body = strings.TrimSpace(body)
	word, data := body, ""
	if at := strings.IndexAny(body, " ,\t"); at >= 0 {
		word, data = body[:at], strings.TrimLeft(body[at:], " ,\t")
	}
	s := Spec{Kind: Kind(strings.ToLower(word)), Mark: -1}

	switch s.Kind {
	case Line, Area:
		err = s.readSeries(data)
	case Candle:
		err = s.readCandles(data)
	case Bars, Rank, Share:
		err = s.readNamed(data)
	case "":
		return Spec{}, fmt.Errorf("which kind? one of: %s", strings.Join(Kinds(), ", "))
	default:
		return Spec{}, fmt.Errorf("unknown kind %q (one of: %s)", word, strings.Join(Kinds(), ", "))
	}
	if err != nil {
		return Spec{}, err
	}
	if err := s.readFlags(flags); err != nil {
		return Spec{}, err
	}
	return s, nil
}

// flag is one "-name[=value]" of the command.
type flag struct {
	name, value string
	valued      bool
}

/**
 * splitFlags - Separates the data from the flags
 *
 * A flag starts at a "-" that follows a space (or begins the text) and is
 * followed by a letter; "-5" and "9-5" are not flags.
 *
 * @param text - Everything after "/chart="
 * @returns body - The kind and its data
 * @returns flags - The flags, in the order written
 * @returns err - A flag that takes no value but was given words
 */
func splitFlags(text string) (body string, flags []flag, err error) {
	starts := []int{}
	for i := 0; i+1 < len(text); i++ {
		if text[i] == '-' && isLetter(text[i+1]) && (i == 0 || text[i-1] == ' ' || text[i-1] == '\t') {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return text, nil, nil
	}
	body = text[:starts[0]]
	for n, at := range starts {
		end := len(text)
		if n+1 < len(starts) {
			end = starts[n+1]
		}
		piece := strings.TrimSpace(text[at+1 : end])
		name, value, valued := strings.Cut(piece, "=")
		// "-keep trailing words" is a mistake worth naming.
		if !valued && strings.ContainsAny(name, " \t") {
			return "", nil, fmt.Errorf("-%s takes no value (write -name=value for one that does)", strings.Fields(name)[0])
		}
		flags = append(flags, flag{strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(value), valued})
	}
	return body, flags, nil
}

// isLetter reports whether a byte is A to Z, in either case.
func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

/**
 * readFlags - Applies the flags to a chart whose data has been read
 *
 * Also settles what no flag said: how the chart appears, for how long,
 * and the order of a rank.
 *
 * @param flags - The flags, as splitFlags found them
 * @returns error - The first flag that is wrong, or that does not suit the
 *                  kind
 */
func (s *Spec) readFlags(flags []flag) error {
	anim, secs := Anim(""), 0.0
	seen := map[string]bool{}
	for _, f := range flags {
		if seen[f.name] {
			return fmt.Errorf("-%s is given twice", f.name)
		}
		seen[f.name] = true
		text := func(into *string) error {
			if !f.valued || f.value == "" {
				return fmt.Errorf("-%s wants a value: -%s=...", f.name, f.name)
			}
			if len([]rune(f.value)) > maxText {
				return fmt.Errorf("-%s is too long (%d characters at most)", f.name, maxText)
			}
			*into = f.value
			return nil
		}
		var err error
		switch f.name {
		case "title":
			err = text(&s.Title)
		case "note":
			err = text(&s.Note)
		case "unit":
			if err = text(&s.Unit); err == nil && len([]rune(s.Unit)) > 8 {
				err = fmt.Errorf("-unit is a short mark like $, %%, km or ppm")
			}
		case "from":
			err = text(&s.From)
		case "to":
			err = text(&s.To)
		case "anim":
			switch anim = Anim(strings.ToLower(f.value)); anim {
			case Draw, Grow, None:
			default:
				err = fmt.Errorf("-anim is draw, grow or none")
			}
		case "secs":
			secs, err = strconv.ParseFloat(f.value, 64)
			if err != nil || math.IsNaN(secs) || secs < MinSeconds || secs > MaxSeconds {
				err = fmt.Errorf("-secs wants seconds from %g to %g", MinSeconds, MaxSeconds)
			}
		case "mark":
			err = s.readMark(f.value)
		case "keep":
			if f.valued {
				err = fmt.Errorf("-keep takes no value")
			} else if s.Kind != Rank {
				err = fmt.Errorf("-keep is for rank (it keeps the order given)")
			}
		default:
			err = fmt.Errorf("unknown flag -%s (flags: -title -note -unit -from -to -anim -secs -mark -keep)", f.name)
		}
		if err != nil {
			return err
		}
	}
	if (s.From == "") != (s.To == "") {
		return fmt.Errorf("-from and -to go together: they name the two ends of the x axis")
	}
	if s.From != "" && (s.Kind == Rank || s.Kind == Share) {
		return fmt.Errorf("-from and -to are for charts with an x axis; %s has none", s.Kind)
	}

	// How it appears: what suits the kind unless told otherwise. A trend
	// is drawn, as time passing; amounts grow.
	if anim == "" {
		anim = Grow
		if s.Kind == Line || s.Kind == Area || s.Kind == Candle {
			anim = Draw
		}
	}
	if anim == Grow && (s.Kind == Line || s.Kind == Candle) {
		return fmt.Errorf("-anim=grow is for area, bars, rank and share; a %s is drawn (-anim=draw) or shown at once (-anim=none)", s.Kind)
	}
	if anim == Draw && s.Kind == Rank {
		return fmt.Errorf("-anim=draw is for charts with an x axis; rank grows (-anim=grow) or is shown at once (-anim=none)")
	}
	s.Anim = anim
	if anim != None {
		if s.Seconds = secs; secs == 0 {
			s.Seconds = defaultSeconds
		}
	} else if secs != 0 {
		return fmt.Errorf("-secs with -anim=none: there is nothing to time")
	}

	// rank is largest first unless asked to keep its order.
	if s.Kind == Rank && !seen["keep"] {
		s.sortRanked()
	}
	return nil
}

/**
 * readMark - Works out which bar -mark points at
 *
 * @param value - max, min, first, last, or a bar's number from 1
 * @returns error - When the chart is not bars, or no bar is meant
 */
func (s *Spec) readMark(value string) error {
	if s.Kind != Bars {
		return fmt.Errorf("-mark is for bars (it points one out)")
	}
	vals := s.Series[0].Values
	switch v := strings.ToLower(value); v {
	case "first":
		s.Mark = 0
	case "last":
		s.Mark = len(vals) - 1
	case "max", "min":
		s.Mark = 0
		for i, x := range vals {
			if (v == "max" && x > vals[s.Mark]) || (v == "min" && x < vals[s.Mark]) {
				s.Mark = i
			}
		}
	default:
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > len(vals) {
			return fmt.Errorf("-mark is max, min, first, last, or a bar's number from 1 to %d", len(vals))
		}
		s.Mark = n - 1
	}
	return nil
}

// sortRanked puts a rank largest first, each value with its name. Items
// of the same size keep the order they were given in.
func (s *Spec) sortRanked() {
	vals, names := s.Series[0].Values, s.Labels
	for i := 1; i < len(vals); i++ {
		for j := i; j > 0 && vals[j] > vals[j-1]; j-- {
			vals[j], vals[j-1] = vals[j-1], vals[j]
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}

/**
 * number - Reads one plain number
 *
 * @param word - The number as written ("17912.5", "-3", "1e6")
 * @returns float64 - Its value; never NaN or infinite
 * @returns error - When the word is not such a number
 */
func number(word string) (float64, error) {
	v, err := strconv.ParseFloat(word, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a number (write plain numbers: 17912.5, -3, 1e6)", word)
	}
	return v, nil
}

// words splits values written with commas, spaces or both.
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
}

/**
 * readSeries - Reads the data of a line or an area
 *
 * @param data - One or more series, separated by ";", each "name: values"
 *               or values alone
 * @returns error - What is wrong with the values, the names or the count
 */
func (s *Spec) readSeries(data string) error {
	if strings.TrimSpace(data) == "" {
		return fmt.Errorf("%s wants values: /chart=%s 3, 5, 4, 8", s.Kind, s.Kind)
	}
	for _, part := range strings.Split(data, ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		var one Series
		if name, rest, named := strings.Cut(part, ":"); named {
			one.Name, part = strings.TrimSpace(name), rest
			if len([]rune(one.Name)) > maxText {
				return fmt.Errorf("a series name is too long (%d characters at most)", maxText)
			}
		}
		for _, w := range words(part) {
			v, err := number(w)
			if err != nil {
				return err
			}
			one.Values = append(one.Values, v)
		}
		if len(one.Values) < 2 {
			return fmt.Errorf("a %s needs at least 2 values in a series", s.Kind)
		}
		if len(one.Values) > MaxPoints {
			return fmt.Errorf("too many values in a series (%d at most)", MaxPoints)
		}
		s.Series = append(s.Series, one)
	}
	switch {
	case len(s.Series) == 0:
		return fmt.Errorf("%s wants values: /chart=%s 3, 5, 4, 8", s.Kind, s.Kind)
	case s.Kind == Area && len(s.Series) > 1:
		return fmt.Errorf("area is for one series; use line for several")
	case len(s.Series) > MaxSeries:
		return fmt.Errorf("too many series: %d at most on one chart, or they cannot be told apart", MaxSeries)
	}
	for _, one := range s.Series[1:] {
		if len(one.Values) != len(s.Series[0].Values) {
			return fmt.Errorf("every series needs the same number of values: they share one x axis")
		}
		if (one.Name == "") != (s.Series[0].Name == "") {
			return fmt.Errorf("name every series or none: \"Asia: 1 2 3; Europe: 2 3 5\"")
		}
	}
	if len(s.Series) > 1 && s.Series[0].Name == "" {
		return fmt.Errorf("several series need names to be told apart: \"Asia: 1 2 3; Europe: 2 3 5\"")
	}
	return nil
}

/**
 * readCandles - Reads the data of a candle chart
 *
 * @param data - Candles, each written open/high/low/close
 * @returns error - A candle that is not four numbers in that order, or
 *                  too few or too many candles
 */
func (s *Spec) readCandles(data string) error {
	for _, w := range words(data) {
		parts := strings.Split(w, "/")
		if len(parts) != 4 {
			return fmt.Errorf("a candle is open/high/low/close: %q is not (e.g. 101/105/99/103)", w)
		}
		var v [4]float64
		for i, p := range parts {
			x, err := number(p)
			if err != nil {
				return err
			}
			v[i] = x
		}
		c := OHLC{v[0], v[1], v[2], v[3]}
		if c.High < math.Max(c.Open, c.Close) || c.Low > math.Min(c.Open, c.Close) || c.Low > c.High {
			return fmt.Errorf("candle %s: the order is open/high/low/close, and high and low must hold the other two", w)
		}
		s.Candles = append(s.Candles, c)
	}
	if len(s.Candles) < 2 {
		return fmt.Errorf("candle wants at least 2 candles: /chart=candle 101/105/99/103, 103/108/102/107")
	}
	if len(s.Candles) > MaxPoints {
		return fmt.Errorf("too many candles (%d at most)", MaxPoints)
	}
	return nil
}

/**
 * readNamed - Reads the data of bars, a rank or a share
 *
 * @param data - Values, each "name:value"; bars may leave every name out
 * @returns error - What is wrong with the values, the names or the count
 */
func (s *Spec) readNamed(data string) error {
	if strings.Contains(data, ";") {
		return fmt.Errorf("%s shows one set of values; use line for several series", s.Kind)
	}
	var one Series
	named := strings.Contains(data, ":")
	items := words(data)
	if named {
		items = strings.Split(data, ",") // names may hold spaces
	}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		name, word := "", item
		if named {
			at := strings.LastIndex(item, ":")
			if at < 0 {
				return fmt.Errorf("%q has no name: write every value as name:value, or none of them", item)
			}
			name, word = strings.TrimSpace(item[:at]), strings.TrimSpace(item[at+1:])
			if name == "" || len([]rune(name)) > maxText {
				return fmt.Errorf("%q: a name is 1 to %d characters", item, maxText)
			}
		}
		v, err := number(word)
		if err != nil {
			return err
		}
		one.Values = append(one.Values, v)
		s.Labels = append(s.Labels, name)
	}

	n := len(one.Values)
	switch s.Kind {
	case Bars:
		if n < 2 || n > MaxBars {
			return fmt.Errorf("bars wants 2 to %d values: /chart=bars Mon:12, Tue:15, Wed:9", MaxBars)
		}
	case Rank:
		if !named || n < 2 || n > MaxRanked {
			return fmt.Errorf("rank wants 2 to %d named values: /chart=rank China:12.7, India:3.4", MaxRanked)
		}
	case Share:
		if !named || n < 2 || n > MaxParts {
			return fmt.Errorf("share wants 2 to %d named parts: /chart=share Coal:35, Gas:23, Other:42 (fold a long tail into \"Other\")", MaxParts)
		}
	}
	if s.Kind != Bars {
		for _, v := range one.Values {
			if v < 0 || (s.Kind == Share && v == 0) {
				return fmt.Errorf("%s is for amounts above zero", s.Kind)
			}
		}
	}
	s.Series = []Series{one}
	return nil
}
