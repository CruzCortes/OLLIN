// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Help Tool
//
// /help — the general quick reference: what "/" means, the =/, grammar,
// key bindings, and quick troubleshooting. /help=<name> shows one tool's
// detail. The full annotated catalog lives in /help-tools (catalog.go).
//
// The text is a constant, split into lines once when the program starts;
// every /help hands out that same slice, which the panel only reads.
//
// systemtools is the domain folder for commands about OLLIN itself.

package systemtools

import (
	"context"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// generalHelpText is the /help panel body. Keep lines under ~56 chars so
// the panel fits narrow terminals without wrapping.
const generalHelpText = `COMMANDS
  Any message starting with "/" runs a command,
  instantly. Text without a "/" is not a command.

  /name           run a command         /help
  /name=arg       "=" passes an arg     /tp=mexico
  /name=a,b       "," separates args;   /tp=mexico,durango
                  each arg narrows the
                  previous one
  ... -flag       a switch, off unless   /tp=usa,indiana -highlight
                  written: here, make
                  the place stand out
                  until you next move
                  (-ha is the short form)

  Names are case-insensitive; spaces around args are fine.

WORLD
  /world          list the world's layers and their state
  /world=dnc      toggle the day/night cycle: real-time
                  daylight, city lights on the dark side
  /world=dnc,on   set it on (",off" sets it off)
  /world=faults   toggle the fault lines: plate
                  boundaries in red; zoom in for the
                  faults inside the plates, in pale
                  yellow, and their names
  /world=faults -main      plate boundaries only
  /world=faults -others    the other faults only
  /world=elevation   toggle the height of the land:
                  , lowland  ; upland  ^ mountains
                  ▲ the highest, slate up to white
  /world=airports    toggle the airports airlines fly
                  to: ◉ hubs; zoom in for ○ regional
                  and ◦ local ones, and their codes
  /world=airports -hubs    the hubs only
  /world=flights     toggle the aircraft in the air
                  (simulated), arrows heading their way
  (in /focus, faults and dnc are drawn on the ground)
  /world=off      every layer off, whatever is on

DATA (a file drawn over the globe)
  /data=/full/path/to/file.json
                  regions filled by value or category,
                  points, circles of a radius, paths,
                  grids; a file with times plays in a loop
                  Reads OLLIN's JSON, GeoJSON, CSV. OLLIN
                  downloads nothing: it opens that file
  /data=~/storm.csv -speed=sf90 -once
                  speeds: normal, fast (default), sf90
  /data=off       take it away
                  Format: res/docs/commands/data.txt

LOOK
  /look           say in words what is showing: where the
                  view is, layers on, earthquakes, waves.
                  Changes nothing. Made for AI agents,
                  which cannot see the screen.

TALK AREA (above the input)
  /say=<text>     write there, typed out. \n is a new
                  line; # heading, **bold**, - bullet,
                  | a | table | is a boxed readout
  /say            clear it
                  Commands run from outside are listed
                  there too:  ● Ran /tp=japan

CHARTS (in the talk area, 10 rows, animated)
  /chart=line 5, 9, 4, 12 -title=Index -from=09:30 -to=16:00
                  kinds: line area candle bars rank
                  share. Named values are name:value
  /chart=bars Mon:3, Tue:9 -mark=max -secs=2
                  flags: -title -note -unit -from -to
                  -anim=draw|grow|none -secs -mark -keep
                  /help-tools has an example of each

FLIGHTS (simulated)
  /flight=jfk,lhr launch a flight between two airports,
                  by code; the reply names it (OL101)
  /flight=divert,OL101,kef
                  send it to another airport
  /flight=emergency,OL101
                  send it to the nearest airport
  /flight -speed=sf90
                  flight time: normal, fast (default),
                  sf90. Also with a launch
  /flight=ledger  who went where: people moved,
                  busiest airports, routes, countries
  /flight         list tracked flights   /flight=clear
                  forgets them. More:
                  res/docs/commands/flights.txt

FOR AI AGENTS
  /agent          how to drive OLLIN well: say what you
                  do, play in order, look first
  /agent=<name>   one command's usage and advice

FROM OUTSIDE (AI agents, scripts)
  ollin -listen    start OLLIN taking commands from
                  outside (this machine, this user only)
  ollin send "/look"
                  from another terminal: run a command
                  in the OLLIN that is listening and
                  print its answer
  ollin play "/say=..." "/tp=japan" "/say=..."
                  the same, one at a time: each waits
                  for the one before it to finish

FOCUS (a close view of one place)
  /focus=denver,colorado,usa
                  leave the globe for a close view of
                  the ground there, as lines (anywhere
                  in the world); arrows fly, q/a down
                  and up, t tracker, Esc back
  /focus=colorado,usa -track
                  a state, with the tracker on
  /focus -span=20 -tilt=60
                  come in close, look down more
                  (-heading=<deg> turns)
  /focus -hide=labels.lattice
                  hide parts; -show= brings them back
                  (shading is one: the land's tinted
                  surface)

DESTRUCTION (make-believe)
  /destruction=quake            an earthquake where you
                                are looking
  /destruction=quake,mexico,oaxaca -mag=7.5
                                fly there, then shake it;
                                -mag is 1 to 10
  /destruction=quake,17.0,-96.7 at a latitude, longitude
  /destruction=quake,17,-96.7 -stay
                                the view does not move
  /destruction=quake,17,-96.7 -after=3
                                starts in 3 seconds and
                                stays; send several to
                                play them in order
  /destruction=readout,off      hide the population
                                figures (on brings them
                                back)
  /destruction=nuke,france      a missile from where you
                                are looking to France
  /destruction=nuke,france -from=usa.arizona -size=huge
                                launched from Arizona;
                                sizes: small medium big huge
  /destruction=virus,china      a disease that spreads by
                                land and on the flights;
                                -r0=<1.1-18> -lethal=<%>
                                -speed=normal|fast|sf90
  /world=virus,off              hide it (it keeps running)
  /destruction=reset            put the world back
  An earthquake breaks the nearest fault (shown in
  red, with /world=faults on or off), its waves
  shove the map about as they pass, and its
  epicentre stays marked with its magnitude.
  An earthquake of M7.1 or more at sea or on the
  coast raises a TSUNAMI (from M7.9 it crosses the
  ocean). It travels at the real speed for the
  depth of the water, an hour a second; coasts it
  reaches at a metre or more lose their lights.
  While any damage remains, the top-left shows the
  world's population and an ESTIMATE of those lost.

KEYS
  Tab             cycle focus: globe > panel > input
  /               from the globe: jump to the input
                  with "/" typed, ready for a command
  Arrow keys      rotate the globe / move selection.
                  The step scales with zoom: zoom in
                  for finer movement.
  q / a           zoom in / out
  1  2  3         flip Traffic / Names / View
  ESC             leave a zone; globe > back to splash
  Ctrl+C          quit

TROUBLESHOOTING
  Typing does nothing?     Press / from the globe, or
                           Tab until the input border
                           turns white.
  "unknown place: x"?      Use the English name, an
                           alias (usa, uk), or a code
                           (fra, US-CA).
  Globe stuck mid-flight?  Any arrow key cancels a
                           teleport animation.
  No city lights?          They only shine where it is
                           night right now. Rotate to
                           the dark side of the globe.

Type /help-tools for the full tool catalog.
Type /help=<name> for one tool (/help=tp).`

// generalHelpLines is generalHelpText split once at init; /help reuses it.
var generalHelpLines = strings.Split(generalHelpText, "\n")

// Help is the /help tool.
type Help struct {
	reg *core.Registry
}

// NewHelp creates /help backed by the registry (for /help=<name> lookups).
func NewHelp(reg *core.Registry) *Help {
	return &Help{reg: reg}
}

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (h *Help) Name() string { return "help" }

func (h *Help) Description() string {
	return "Show the quick reference: command syntax, keys, troubleshooting."
}

func (h *Help) Usage() string { return "/help[=<tool>]" }

func (h *Help) Examples() []string {
	return []string{"/help", "/help=tp"}
}

/**
 * Execute - Opens the quick reference, or one tool's detail
 *
 * @param args - Nothing, or one tool's name
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (h *Help) Execute(_ context.Context, args []string) (core.Result, error) {
	if len(args) == 0 {
		return core.Result{
			Effects: []effects.Effect{effects.ShowTextEffect{
				Title: "OLLIN Help",
				Lines: generalHelpLines,
			}},
		}, nil
	}

	name := strings.TrimPrefix(strings.ToLower(args[0]), "/")
	t, ok := h.reg.Get(name)
	if !ok {
		return core.Result{Text: "unknown command: /" + name}, nil
	}
	return core.Result{
		Effects: []effects.Effect{effects.ShowTextEffect{
			Title: "/" + t.Name(),
			Lines: detailLines(t),
		}},
	}, nil
}
