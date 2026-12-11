// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI Application
//
// OLLIN as one Bubble Tea program, in three phases:
//
//   1. Splash      - the title screen: the Earth turns by itself.
//   2. Stopping    - ENTER lets the title go and the spin come to rest.
//   3. Interactive - the globe is the user's: arrows turn it, q and a
//                    zoom, and a floating UI lies over it:
//                      header   (top)          the place at the centre
//                      settings (top-right)    the Settings button
//                      toggles  (bottom-right) Traffic, Names and View, on
//                                              the keys 1, 2 and 3
//                      input    (bottom-left)  /commands, which go to the
//                                              tool registry
//                                              (/tp=mexico,durango); plain
//                                              text is not a command
//
// This file is the model, its keys, the path a command takes (typed, or
// sent from outside) and the painting of a frame. The app's side of each
// larger feature has a file of its own: title.go, focus.go, flights.go,
// outbreak.go.
//
// World layers (/world=dnc) are painted between the globe and the UI. See
// the "World layers" section below for the heartbeat that keeps a live
// layer moving.
//
// A frame is painted as CELLS, back to front: the Earth (internal/ui/scene,
// which keeps the picture between frames while the view holds still), then
// the floating UI (internal/ui/overlay). On a real terminal the finished
// frame goes to OLLIN's own screen (internal/ui/screen), which sends the
// terminal only the cells that changed; View then returns nothing and
// Bubble Tea's own output is muted (see cmd/ollin). Without a screen —
// tests, a pipe — View returns the frame as a string, as any Bubble Tea
// model would.
//
// Tab cycles focus between the three zones: globe → panel → input.
// "/" is a shortcut from the globe straight to the input, already typed.

package tui

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/command/parser"
	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/geocode"
	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/tools/airtools"
	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/tools/maptools"
	"github.com/CruzCortes/OLLIN/internal/tools/ruintools"
	"github.com/CruzCortes/OLLIN/internal/tools/systemtools"
	"github.com/CruzCortes/OLLIN/internal/tools/worldtools"
	"github.com/CruzCortes/OLLIN/internal/ui/components"
	"github.com/CruzCortes/OLLIN/internal/ui/feed"
	"github.com/CruzCortes/OLLIN/internal/ui/overlay"
	"github.com/CruzCortes/OLLIN/internal/ui/scene"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/ui/splash"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	"github.com/CruzCortes/OLLIN/internal/world/census"
	worldcore "github.com/CruzCortes/OLLIN/internal/world/core"
	"github.com/CruzCortes/OLLIN/internal/world/dataset"
	"github.com/CruzCortes/OLLIN/internal/world/faults"
	"github.com/CruzCortes/OLLIN/internal/world/ocean"
	"github.com/CruzCortes/OLLIN/internal/world/outbreak"
	"github.com/CruzCortes/OLLIN/internal/world/relief"
	"github.com/CruzCortes/OLLIN/internal/world/ruin"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
	"github.com/CruzCortes/OLLIN/internal/world/terrain"
	"github.com/CruzCortes/OLLIN/res"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// phase is which of its three states the app is in.
type phase int

const (
	phaseSplash      phase = iota // the title screen
	phaseStopping                 // leaving the title screen
	phaseInteractive              // the globe, or the focus view
)

// The zones Tab moves between while interactive. The panel is Settings
// and the three toggles as one zone, moved through with up and down.
const (
	focusGlobe = "globe"
	focusPanel = "panel"
	focusInput = "input"
)

const (
	autoVelocity  = 0.03 // the title screen's spin, radians a frame at zoom 1
	maxPitch      = 1.4  // how far the globe tilts toward a pole, radians (80°)
	zoomStep      = 1.15 // one press of q or a, as a ratio
	minZoom       = 0.5
	maxZoom       = 20.0
	frameInterval = 100 * time.Millisecond // the frame loop's tick

	// teleportFrames is the /tp animation length (~1.4 s at frameInterval).
	teleportFrames = 14
	// statusDuration is how long a status-line message stays visible.
	statusDuration = 4 * time.Second

	// layerFade is how long the day/night cycle takes to fade in or out
	// when it is switched.
	layerFade = 900 * time.Millisecond
	// steerHold is how long after the last pan or zoom the lights stay
	// frozen before they carry on twinkling.
	steerHold = 250 * time.Millisecond
	// layerSlowBeat is the heartbeat while a live layer is on but nothing
	// on screen is animating (only daylight in view). The sun moves one
	// degree every four minutes; even at maximum zoom a screen cell is
	// about a tenth of a degree, so ten seconds is always finer than a cell.
	layerSlowBeat = 10 * time.Second
	// ruinBeat is the heartbeat while a disaster is playing: faster than
	// the lights need, because shaking and rings are motion, not flicker.
	ruinBeat = 50 * time.Millisecond
	// typeBeat is the frame rate while the talk area is typing a message
	// out: letters, so finer than the globe's own tick.
	typeBeat = 33 * time.Millisecond
	// inputMaxWidth is the widest the input box (and the talk area above
	// it) grows, columns. Below it they take half the terminal.
	inputMaxWidth = feed.MaxWidth
	// inputMinWidth keeps the box usable in a narrow terminal.
	inputMinWidth = 32
	// RemoteIdle is the one line from outside that is not a command: it
	// asks whether everything started so far has finished. `ollin play`
	// asks it between two lines.
	RemoteIdle = "?idle"

	// quakeLead is the pause between arriving somewhere and the ground
	// starting to move.
	quakeLead = 350 * time.Millisecond
)

// markColor is the outline of a place pointed out by /tp -highlight: the
// theme's highlight white.
const markColor = "#FFFFFF"

// The readout of the people affected: where it sits and the theme's dim
// gray and highlight white it is written in.
const (
	tollRow         = 4
	tollLabelWidth  = 19
	tollLabelColor  = "#888888"
	tollFigureColor = "#FFFFFF"
)

// detailLabels are the View toggle's levels, by Model.detail.
var detailLabels = []string{"Simple", "Standard", "Detailed"}

// frameMsg is the frame loop's tick: the title screen's spin and its
// leaving, a flight, the status line running out, the talk area typing.
type frameMsg time.Time

// layerBeatMsg is the world layers' heartbeat. It carries the sequence
// number it was scheduled with; a beat whose number is no longer current is
// stale and is dropped, so there is never more than one live heartbeat.
type layerBeatMsg int

// teleportAnim is an in-flight /tp animation: eased interpolation of the
// globe's rotation and zoom from the view at launch to the target.
//
// A plain /tp counts frames. A flight that has to keep time with something
// else (the camera following a missile) runs by the clock instead: it is
// given a start and a duration, waits if the start has not come, and may
// pull the zoom back in the middle (dip) so that both ends of a long
// journey are seen on the way.
type teleportAnim struct {
	fromX, fromY, fromZoom float64
	toX, toY, toZoom       float64
	frame, total           int

	start time.Time     // clocked flights only
	dur   time.Duration // > 0 makes the flight clocked
	dip   float64       // zoom to pull back to mid-flight; 0 = none
}

// plannedFlight is a flight waiting for the one before it to finish.
type plannedFlight struct {
	to    effects.TeleportEffect
	start time.Time
	dur   time.Duration
	dip   float64
}

// textPanel is an open modal panel of text: whatever a tool asks to have
// shown (/help, /help-tools, /look and others). lines is the tool's own
// slice, read here and never changed.
type textPanel struct {
	title  string
	lines  []string
	scroll int
}

// Model is the root application model.
type Model struct {
	width, height int
	ready         bool
	quitting      bool

	phase     phase
	globe     globe.Config
	world     []geo.Feature // countries (always drawn)
	states    []geo.Feature // states/provinces (drawn when zoomed in)
	locator   *geocode.Locator
	logo      *splash.Logo  // the title screen's mark and wordmark
	hud       *splash.HUD   // the instruments laid round the globe on the title screen
	leftAt    time.Duration // how long the app had run when ENTER left the title screen
	leaveStep int           // how many steps of leaving the title screen have been taken
	velocity  float64       // the title screen's spin, radians a frame at zoom 1
	zoom      float64       // 1 shows the whole globe; minZoom to maxZoom

	// Overlay UI state
	focus    string
	panelSel int     // selection within the right panel: 0=Settings, 1/2/3=toggles
	traffic  bool    // what the Traffic toggle shows
	detail   int     // the View toggle's level, an index into detailLabels
	panSpeed float64 // one arrow press, radians at zoom 1
	input    components.InputModel

	// Command / tool state
	registry    *core.Registry // every tool a /command can reach
	anim        *teleportAnim  // in-flight /tp animation, nil when idle
	animNext    *plannedFlight // the flight to begin when anim ends, if any
	panel       *textPanel     // open modal text panel, nil when closed
	mark        *geo.Feature   // place pointed out by /tp -highlight; nil = none
	status      string         // transient status line above the input box
	statusUntil time.Time

	// World layers
	layers   *worldcore.Set    // which layers exist and are on; the /world tool reads it
	started  time.Time         // when the app was made: where the twinkle and the title screen count from
	beatSeq  int               // sequence number of the live heartbeat
	dncFrom  float64           // day/night strength at the moment it was last switched
	dncSince time.Time         // when it was last switched
	ruin     *ruin.State       // what /destruction has done; shared with the painter
	census   *census.Census    // where the world's people live, by its lights
	skies    *aviation.Traffic // everything in the air; nil without airports
	toll     *tollKeeper       // the last count of the people affected
	hideToll bool              // /destruction=readout,off: the population figures are not shown
	plague   *outbreak.State   // /destruction=virus: the outbreak, running or not
	paceKept *paceKeeper       // the clock's speed before the outbreak took it
	lands    []string          // country names, by the census's number for each
	closeUp  *closeUp          // /focus: the close view of one place, open or not

	// The data set /data is showing over the globe (nil = none), when it
	// began to play, how long each of its time steps stays up, whether it
	// stops at the end, and the name of that speed.
	data      *dataset.Set
	dataSince time.Time
	dataBeat  time.Duration
	dataOnce  bool
	dataPace  string
	aside     string // what an effect adds to the command's status line
	// notice is something found at start-up that the user should be told
	// (a flight source that could not be opened). The title screen has no
	// status line, so it waits here until the globe is reached.
	notice string
	eyes   *systemtools.Eyes // what /look is shown of the view; written before every tool runs
	feed   *feed.Feed        // the talk area above the input: what /say wrote, what ran from outside

	// The twinkle's clock stops while the globe is being steered and carries
	// on from where it was once it rests (see twinkleClock).
	steeredAt time.Time // when the view last moved; zero = never
	heldAt    float64   // the clock's reading at that moment, seconds

	// Rendering. All three are shared by every copy of the model.
	styles  *screen.Styles // the looks every frame's cells refer to
	painter *scene.Painter // paints the Earth; remembers it between frames
	display *screen.Screen // OLLIN's own screen; nil = View returns a string
}

/**
 * New - Creates the app, with its data loaded and its tools registered
 *
 * The data is embedded in the binary. Every file but the outlines is
 * optional: without one, the layer or command that needs it is simply
 * not there (no lights, no faults, no airports and so no flights, no
 * /focus).
 *
 * @returns Model - The app on its title screen
 */
func New() Model {
	world, _ := geo.LoadFeatures(res.Countries)
	states, _ := geo.LoadFeatures(res.States)
	locator := geocode.New(world, states)

	// The tool registry is the single place capabilities are wired in:
	// commands typed here and commands sent with `ollin send` share it.
	registry := core.NewRegistry()
	registry.Register(maptools.NewTeleport(locator))
	registry.Register(systemtools.NewHelp(registry))
	registry.Register(systemtools.NewCatalog(registry))

	// World layers. The set is shared by pointer: the /world tool reads it,
	// applyEffects is the only writer. A missing or corrupt lights grid is
	// not fatal — the night side then darkens without city lights.
	lights, _ := sky.LoadLights(res.Lights)
	if lights != nil {
		// Finer lights for zooming in. Optional: without them the night
		// side is only blockier up close.
		_ = lights.AddDetail(res.LightsDetail)
	}
	dayNight := sky.NewDayNight(lights)
	layers := worldcore.NewSet()
	layers.Register(dayNight.Layer())
	registry.Register(worldtools.NewWorld(layers))

	// What /destruction does to the world. Shared by pointer: the painter
	// reads it, applyEffects is the only writer.
	ruined := ruin.New()
	// The sea, for tsunamis. Without it earthquakes simply raise none.
	if sea, err := ocean.Load(res.Depth); err == nil {
		ruined.SetSea(sea)
	}
	// The faults: a layer to look at, and what earthquakes break along.
	faultMap, _ := faults.Load(res.Faults)
	if faultMap != nil {
		layers.Register(faultMap.Layer())
		ruined.SetFaults(faultMap)
	}
	// The height of the land. Optional: without the file there is simply
	// no such layer.
	heights, _ := relief.Load(res.Elevation)
	if heights != nil {
		layers.Register(heights.Layer())
	}
	people := census.New(world, lights)
	// The airports, and the flights between them. Optional in the same
	// way.
	airports, _ := aviation.Load(res.Airports)
	traffic, flightNotice := openTraffic(airports, world, lights)
	if airports != nil {
		layers.Register(airports.Layer())
		layers.Register(traffic.FlightsLayer())
		registry.Register(airtools.NewFlight(airports, traffic, layers))
	}
	registry.Register(worldtools.NewData(locator))
	// The ground /focus stands on. Without it there is no /focus.
	ground, _ := terrain.Load(res.Terrain)
	if ground != nil {
		registry.Register(maptools.NewFocus(locator, cityFinder{airports: airports, states: states}, ground))
	}
	registry.Register(ruintools.NewDestruction(locator))
	// What /look reports on. The model writes what it sees into eyes
	// before any tool runs.
	eyes := &systemtools.Eyes{}
	registry.Register(systemtools.NewLook(eyes, layers, ruined))
	registry.Register(systemtools.NewSay())
	registry.Register(systemtools.NewChart())
	registry.Register(systemtools.NewAgent(registry))

	// Tones (the numbers a layer paints) become styles (what the screen
	// draws) through one palette, built once.
	styles := screen.NewStyles()
	// Ruin's tones follow the sky's in the same palette, and the faults'
	// follow ruin's.
	ruinTone := uint8(len(sky.Palette(globe.Color)))
	faultTone := ruinTone + uint8(len(ruin.Palette()))
	reliefTone := faultTone + uint8(len(faults.Palette()))
	extra := append(ruin.Palette(), faults.Palette()...)
	extra = append(extra, relief.Palette()...)
	dataTone := reliefTone + uint8(len(relief.Palette()))
	extra = append(extra, dataset.Palette()...)
	airTone := dataTone + uint8(len(dataset.Palette()))
	extra = append(extra, aviation.Palette()...)
	plagueTone := airTone + uint8(len(aviation.Palette()))
	extra = append(extra, outbreak.Palette()...)

	// The outbreak: nothing until /destruction=virus starts one. Its
	// people are counted then; its travellers come from the ledger.
	plague := outbreak.New(nil)
	layers.Register(plague.Layer())
	lands := make([]string, len(world))
	for i := range world {
		lands[i] = world[i].Name
	}
	if traffic != nil {
		ledger, _ := traffic.Ledger(time.Now())
		ledger.Carriers = carriersOf(plague, airports)
	}
	palette := overlay.Palette(styles, append(sky.Palette(globe.Color), extra...))
	receded := overlay.Palette(styles, append(sky.Receded(globe.Color), extra...))
	markLine := overlay.Foreground(styles, markColor)

	input := components.NewInputModel(40)
	input.Blur()

	logo := splash.New(res.Title)
	return Model{
		phase:    phaseSplash,
		world:    world,
		states:   states,
		locator:  locator,
		logo:     logo,
		hud:      logo.HUD(),
		velocity: autoVelocity,
		zoom:     1.0,
		focus:    focusGlobe,
		detail:   2, // Detailed (grid on) — matches the splash look
		panSpeed: 0.10,
		input:    input,
		registry: registry,
		layers:   layers,
		started:  time.Now(),
		styles:   styles,
		ruin:     ruined,
		census:   people,
		skies:    traffic,
		notice:   flightNotice,
		plague:   plague,
		paceKept: &paceKeeper{},
		lands:    lands,
		closeUp:  newCloseUp(ground, states, airports, faultMap, dayNight, styles),
		toll:     &tollKeeper{},
		eyes:     eyes,
		feed:     feed.New(),
		painter: scene.New(world, states, dayNight, styles, palette).
			MarkWith(markLine, receded).
			RuinWith(ruined, ruinTone).
			FaultsWith(faultMap, faultTone).
			ReliefWith(heights, reliefTone).
			DataWith(dataTone).
			AirportsWith(airports, airTone).
			OutbreakWith(plague, plagueTone),
	}
}

/**
 * OnScreen - Makes the model draw on OLLIN's own screen
 *
 * With a screen, View presents each frame to it and returns an empty
 * string. The program must then be run with Bubble Tea's own output muted
 * (see cmd/ollin) — two writers on one terminal would corrupt it.
 *
 * @param s - An open screen; the caller closes it after the program ends
 * @returns Model - The model, drawing on s
 */
func (m Model) OnScreen(s *screen.Screen) Model {
	m.display = s
	return m
}

// Init enters the alternate screen and starts the frame loop.
func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.EnterAltScreen, tick())
}

// typeTick is tick at the talk area's typing rate.
func typeTick() tea.Cmd {
	return tea.Tick(typeBeat, func(t time.Time) tea.Msg { return frameMsg(t) })
}

// inputWidth is how wide the input box is in a terminal of a given width:
// half of it, within inputMinWidth and inputMaxWidth, and never wider
// than the terminal has room for.
func inputWidth(terminal int) int {
	w := terminal / 2
	if w > inputMaxWidth {
		w = inputMaxWidth
	}
	if w < inputMinWidth {
		w = inputMinWidth
	}
	if room := terminal - 4; w > room {
		w = room
	}
	return w
}

/**
 * argsOf - What a tool is given of a parsed command
 *
 * @param t - The tool the command names
 * @param call - The command, parsed
 * @returns []string - Its arguments; for a tool that takes free text
 *                     (core.Verbatim), everything after the "=" as it was
 *                     written, as one argument, or nil when there is none
 */
func argsOf(t core.Tool, call parser.Call) []string {
	if v, ok := t.(core.Verbatim); !ok || !v.Verbatim() {
		return call.Args
	}
	_, text, has := strings.Cut(call.Raw, "=")
	if text = strings.TrimSpace(text); !has || text == "" {
		return nil
	}
	return []string{text}
}

// busy reports whether anything a command started is still going: a
// flight, an earthquake or a strike, a message being typed or read, a
// data set's first run, a focus view on its way or still settling.
func (m Model) busy(now time.Time) bool {
	return m.anim != nil || m.animNext != nil || m.ruin.Acting(now) || m.feed.Busy(now) || m.dataFirstRun(now) ||
		m.closeUp.pending != nil || (m.closeUp.showing() && m.closeUp.view.Settling(now))
}

// dataTail is how long the last time step of a looping data set is held
// before it starts again, so the end can be read; never less than two
// steps.
const dataTail = 1200 * time.Millisecond

// dataRunMax is the longest a data set's first run-through keeps a
// `ollin play` waiting; a longer one plays on behind what comes next.
const dataRunMax = 30 * time.Second

// dataFrame is the time step of the data set showing at an instant.
func (m Model) dataFrame(now time.Time) int {
	if m.data == nil || !m.data.Animated() || m.dataBeat <= 0 {
		return 0
	}
	n := m.data.Steps()
	k := int(now.Sub(m.dataSince) / m.dataBeat)
	if k < 0 {
		k = 0
	}
	if !m.dataOnce {
		k %= n + max(2, int(dataTail/m.dataBeat))
	}
	return min(k, n-1)
}

// dataPlaying reports whether the data set showing still has steps to
// move through: always, for one that loops.
func (m Model) dataPlaying(now time.Time) bool {
	if m.data == nil || !m.data.Animated() {
		return false
	}
	return !m.dataOnce || now.Sub(m.dataSince) < time.Duration(m.data.Steps())*m.dataBeat
}

// dataFirstRun reports whether a data set is still on its first way
// through its time steps: what a `ollin play` waits for before it says
// what was shown.
func (m Model) dataFirstRun(now time.Time) bool {
	if m.data == nil || !m.data.Animated() {
		return false
	}
	return now.Sub(m.dataSince) < min(time.Duration(m.data.Steps())*m.dataBeat, dataRunMax)
}

// tick schedules the next frame.
func tick() tea.Cmd {
	return tea.Tick(frameInterval, func(t time.Time) tea.Msg { return frameMsg(t) })
}

/**
 * Update - Handles a message (tea.Model)
 *
 * The work is update's. This notices afterwards whether the view moved,
 * and if it did holds the lights' twinkle where it was (see
 * twinkleClock).
 *
 * @param msg - A key, a tick, a heartbeat, a command, a resize
 * @returns tea.Model - The model after it
 * @returns tea.Cmd - What to run next; nil lets the loop rest
 */
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer m.releaseOnPanic()

	next, cmd := m.update(msg)
	if nm, ok := next.(Model); ok && nm.globe != m.globe {
		// The view moved (a pan, a zoom, a teleport step, a resize): hold
		// the twinkle where it is.
		now := time.Now()
		nm.heldAt = m.twinkleClock(now)
		nm.steeredAt = now
		return nm, cmd
	}
	return next, cmd
}

/**
 * twinkleClock - The running time that drives the lights' flicker
 *
 * It runs with the wall clock while the view is at rest and stands still
 * from the moment the view moves until steerHold after it last moved.
 * While you steer, every cell on screen changes anyway; freezing the
 * lights keeps those frames as cheap as they can be, and because the
 * clock resumes from where it stopped, no light jumps when it does.
 *
 * @param now - Wall-clock time
 * @returns float64 - Seconds of twinkle so far
 */
func (m Model) twinkleClock(now time.Time) float64 {
	if m.steeredAt.IsZero() {
		return now.Sub(m.started).Seconds()
	}
	resume := m.steeredAt.Add(steerHold)
	if now.Before(resume) {
		return m.heldAt
	}
	return m.heldAt + now.Sub(resume).Seconds()
}

/**
 * update - Update without the twinkle's bookkeeping: one case a message
 *
 * A resize, a frame tick (by phase), a layer heartbeat, a line sent from
 * the input, a command from outside, a key. A key reschedules the
 * heartbeat, since what is in view decides how fast it must beat.
 *
 * @param msg - The message
 * @returns tea.Model - The model after it
 * @returns tea.Cmd - What to run next; nil lets the loop rest
 */
func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.display != nil {
			// A resized terminal has rearranged what it was showing.
			m.display.Invalidate()
		}
		if !m.ready {
			m.globe = globe.NewConfig(msg.Width, msg.Height)
			m.ready = true
		} else {
			m.globe.Resize(msg.Width, msg.Height)
		}
		m.applyDetail()
		m.applyZoom()
		m.input.SetWidth(inputWidth(msg.Width))
		return m, m.layerBeat()

	case frameMsg:
		if !m.ready {
			return m, tick()
		}
		switch m.phase {
		case phaseSplash:
			// m.velocity stays in globe terms; only the step applied is
			// scaled for zoom.
			m.globe.RotationY += m.zoomScaled(m.velocity)
			return m, tick()
		case phaseStopping:
			if m.stepLeaving() {
				m.velocity = 0
				m.phase = phaseInteractive
				m.focus = focusGlobe
				if m.notice != "" {
					m.status, m.statusUntil, m.notice = m.notice, time.Now().Add(3*statusDuration), ""
					return m, tick()
				}
				return m, nil
			}
			return m, leaveTick()
		case phaseInteractive:
			// Interactive is normally tick-free; the loop only runs while a
			// teleport animation or a transient status message is live, or
			// the talk area is typing.
			ticking := false
			if m.anim != nil {
				m.stepTeleport(time.Now())
				ticking = m.anim != nil
			}
			if m.status != "" {
				if time.Now().After(m.statusUntil) {
					m.status = ""
				} else {
					ticking = true
				}
			}
			if m.feed.Typing(time.Now()) {
				return m, typeTick()
			}
			if ticking {
				return m, tick()
			}
			return m, nil
		}
		return m, nil

	case layerBeatMsg:
		if int(msg) != m.beatSeq {
			return m, nil // stale: a newer heartbeat has replaced this one
		}
		// A clocked flight (the camera following a missile) moves on
		// every beat, not only on the slower frame tick.
		if m.anim != nil && m.anim.dur > 0 {
			m.stepTeleport(time.Now())
		}
		if m.stepOutbreak(time.Now()) {
			m.status, m.statusUntil = m.outbreakOver(), time.Now().Add(3*statusDuration)
			return m, tea.Batch(tick(), m.layerBeat())
		}
		return m, m.layerBeat()

	case components.SendMsg:
		return m.handleSend(msg.Text)

	case RemoteMsg:
		return m.handleRemote(msg)

	case tea.KeyMsg:
		// A key can change what is in view (rotation, zoom), and with it
		// how fast the layers need to beat — reschedule after every key.
		next, cmd := m.handleKey(msg)
		nm := next.(Model)
		return nm, tea.Batch(cmd, nm.layerBeat())
	}

	return m, nil
}

/**
 * handleKey - Takes a key: by phase, then by zone when interactive
 *
 * Ctrl+C quits from anywhere. On the title screen ENTER begins the
 * leaving, Esc quits, and q and a zoom; while it is being left every key
 * is ignored.
 *
 * @param msg - The key
 * @returns tea.Model - The model after it
 * @returns tea.Cmd - What to run next, or nil
 */
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		m.quitting = true
		return m, tea.Quit
	}

	switch m.phase {
	case phaseSplash:
		switch key {
		case "enter":
			m.phase = phaseStopping
			m.leftAt = time.Since(m.started)
			m.leaveStep = 0
			return m, leaveTick()
		case "esc":
			m.quitting = true
			return m, tea.Quit
		case "q":
			m.mark = nil
			m.zoomBy(zoomStep)
		case "a":
			m.mark = nil
			m.zoomBy(1 / zoomStep)
		}
		return m, nil

	case phaseStopping:
		return m, nil

	default:
		return m.handleInteractive(msg)
	}
}

/**
 * handleInteractive - Takes a key once the title screen is left
 *
 * An open panel has it first, then the input when typing; then the keys
 * that are not a zone's own (1, 2, 3, Tab, Esc, and / from the globe);
 * then the zone in focus. On the globe zone the keys go to the focus view
 * while it is showing.
 *
 * @param msg - The key
 * @returns tea.Model - The model after it
 * @returns tea.Cmd - What to run next, or nil
 */
func (m Model) handleInteractive(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// An open panel takes every key until it is closed (Ctrl+C quits
	// before this is reached).
	if m.panel != nil {
		switch msg.String() {
		case "esc", "q", "enter":
			m.panel = nil
		case "up":
			if m.panel.scroll > 0 {
				m.panel.scroll--
			}
		case "down":
			if last := len(m.panel.lines) - components.TextPanelRows(m.panelMaxH()); m.panel.scroll < last {
				m.panel.scroll++
			}
		}
		return m, nil
	}

	// The input zone captures typing first.
	if m.focus == focusInput {
		switch msg.Type {
		case tea.KeyTab, tea.KeyEsc:
			m.focus = focusGlobe
			m.input.Blur()
			return m, nil
		default:
			cmd := m.input.Update(msg)
			return m, cmd
		}
	}

	key := msg.String()

	// Toggle hotkeys (number badges): jump into the panel, select the
	// matching button, and flip it.
	switch key {
	case "1":
		m.focus = focusPanel
		m.panelSel = 1
		m.traffic = !m.traffic
		return m, nil
	case "2":
		m.focus = focusPanel
		m.panelSel = 2
		return m, m.toggleNames()
	case "3":
		m.focus = focusPanel
		m.panelSel = 3
		m.cycleDetail()
		return m, nil
	case "/":
		// Shortcut: from the globe, "/" jumps straight to the input and
		// starts a command. It is deliberately one-way and globe-only:
		//   * in the input, "/" is just a character (handled above — the
		//     input zone captures typing before this switch is reached);
		//   * in the panel it does nothing, so a stray key never moves you;
		//   * the help panel and the splash never get here at all.
		// Tab or ESC leaves the input, exactly as when you Tab into it.
		if m.focus != focusGlobe {
			return m, nil
		}
		m.focus = focusInput
		focus := m.input.Focus()
		if m.input.GetValue() != "" {
			// A draft is waiting: bring it back untouched rather than
			// dropping a "/" into the middle of it.
			return m, focus
		}
		return m, tea.Batch(focus, m.input.Update(msg))
	case "tab":
		switch m.focus {
		case focusGlobe:
			m.focus = focusPanel
			m.panelSel = 0
			return m, nil
		case focusPanel:
			m.focus = focusInput
			return m, m.input.Focus()
		}
	case "esc":
		if m.focus != focusGlobe {
			m.focus = focusGlobe
			return m, nil
		}
		if m.closeUp.showing() || m.closeUp.pending != nil {
			m.leaveFocus() // from the close view, ESC returns to the globe
			return m, nil
		}
		// From the globe, ESC returns to the auto-rotating splash.
		m.mark = nil
		m.phase = phaseSplash
		m.velocity = autoVelocity
		return m, tick()
	}

	switch m.focus {
	case focusGlobe:
		if m.closeUp.showing() {
			m.focusKey(key)
			return m, nil
		}
		// Any manual navigation cancels an in-flight teleport: the user
		// grabbing the globe takes priority over the animation. It also
		// drops the highlight, which only points at where /tp landed.
		switch key {
		case "left", "right", "up", "down", "q", "a":
			m.anim, m.animNext = nil, nil
			m.mark = nil
			m.closeUp.pending = nil // taking the globe calls off the way to /focus
		}
		step := m.zoomScaled(m.panSpeed)
		switch key {
		case "left":
			m.globe.RotationY += step
		case "right":
			m.globe.RotationY -= step
		case "up":
			m.globe.RotationX = clamp(m.globe.RotationX+step, -maxPitch, maxPitch)
		case "down":
			m.globe.RotationX = clamp(m.globe.RotationX-step, -maxPitch, maxPitch)
		case "q":
			m.zoomBy(zoomStep)
		case "a":
			m.zoomBy(1 / zoomStep)
		}
	case focusPanel:
		switch key {
		case "up":
			m.panelSel = (m.panelSel + 3) % 4
		case "down":
			m.panelSel = (m.panelSel + 1) % 4
		case "enter", " ":
			return m, m.activatePanel()
		}
	}

	return m, nil
}

// activatePanel presses the button selected in the panel. Settings
// (item 0) has nothing behind it yet.
func (m *Model) activatePanel() tea.Cmd {
	switch m.panelSel {
	case 1:
		m.traffic = !m.traffic
	case 2:
		return m.toggleNames()
	case 3:
		m.cycleDetail()
	}
	return nil
}

// namesOn is what the Names toggle shows: whether names are on the
// picture in front of the user. Names belong to the focus view (states,
// peaks, airports, faults), on when the view opens; the globe draws
// none, so there the toggle rests off.
func (m Model) namesOn() bool {
	return m.closeUp.showing() && m.closeUp.view.Labels
}

// toggleNames flips the Names toggle for the picture on screen. In the
// focus view it is the same switch as the l key and -hide=labels. On the
// globe there are no names to switch, and the status line says where
// they are.
func (m *Model) toggleNames() tea.Cmd {
	if m.closeUp.showing() {
		m.closeUp.view.Labels = !m.closeUp.view.Labels
		return nil
	}
	m.status, m.statusUntil = "Names are drawn in the focus view (/focus)", time.Now().Add(statusDuration)
	return tick()
}

// cycleDetail moves the View toggle to its next level.
func (m *Model) cycleDetail() {
	m.detail = (m.detail + 1) % len(detailLabels)
	m.applyDetail()
}

// applyDetail sets what the globe draws for the View toggle's level.
func (m *Model) applyDetail() {
	switch m.detail {
	case 0: // Simple: continents only
		m.globe.ShowGrid = false
		m.globe.ShowOutline = false
	case 1: // Standard: continents + rim
		m.globe.ShowGrid = false
		m.globe.ShowOutline = true
	default: // Detailed: continents + rim + lat/long grid
		m.globe.ShowGrid = true
		m.globe.ShowOutline = true
	}
}

// applyZoom sets the globe's radius for the zoom, never under 5 columns.
func (m *Model) applyZoom() {
	m.globe.Radius = m.globe.BaseRadius * m.zoom
	if m.globe.Radius < 5 {
		m.globe.Radius = 5
	}
}

// zoomBy multiplies the zoom, within its limits.
func (m *Model) zoomBy(factor float64) {
	m.zoom = clamp(m.zoom*factor, minZoom, maxZoom)
	m.applyZoom()
}

/**
 * zoomScaled - Turns an angle into one that crosses the same SCREEN distance
 * at any zoom
 *
 * A point is drawn at x*Radius and Radius grows with the zoom, so a fixed
 * angle crosses zoom times more cells zoomed in: at 20x one arrow press
 * would skip whole countries. Dividing by the zoom cancels that exactly.
 * A press crosses continents zoomed out and nudges across a state zoomed
 * in.
 *
 * @param angular - Radians, a key press or a frame
 * @returns float64 - Radians to turn the globe by
 */
func (m Model) zoomScaled(angular float64) float64 {
	if m.zoom <= 0 {
		return angular
	}
	return angular / m.zoom
}

// ---------------------------------------------------------------------------
// Command dispatch & tool effects
// ---------------------------------------------------------------------------

/**
 * handleSend - Runs a line typed in the input
 *
 * A /command goes to its tool; the tool's effects are applied and its
 * text shown in the status line. Anything else is not a command, and the
 * status line says so.
 *
 * @param text - The line, as typed
 * @returns tea.Model - The model after it
 * @returns tea.Cmd - The ticks that carry on what the command started
 */
func (m Model) handleSend(text string) (tea.Model, tea.Cmd) {
	call, isCommand := parser.Parse(text)
	if !isCommand {
		return m.showStatus(`not a command: commands start with "/" (try /help)`)
	}

	t, ok := m.registry.Get(call.Name)
	if !ok {
		return m.showStatus("unknown command: /" + call.Name)
	}

	m.eyes.Set(m.sight(time.Now()))
	result, err := t.Execute(context.Background(), argsOf(t, call))
	if err != nil {
		return m.showStatus("/" + call.Name + ": " + err.Error())
	}

	m.aside = ""
	m.applyEffects(result.Effects)
	beat := m.layerBeat() // a layer may just have been switched
	if result.Text != "" {
		next, cmd := m.showStatus(result.Text + m.aside)
		return next, tea.Batch(cmd, beat)
	}
	return m, tea.Batch(tick(), beat)
}

// RemoteMsg is a command from outside the app (see internal/remote): a
// line exactly as it would be typed, and where to send the answer. The
// reply channel must have room for one answer; the app never waits on it.
type RemoteMsg struct {
	Text  string
	Reply chan<- string
}

/**
 * handleRemote - Runs a command that came from outside, and answers it
 *
 * It takes the path a typed command takes (parser, registry, tool,
 * effects) with one difference: a caller outside cannot see the screen,
 * so text a tool would have opened in a panel goes back to the caller
 * instead, and nothing is opened. Everything else the command does is
 * seen on screen as if it had been typed, status line included.
 *
 * @param msg - The line, and where the answer goes
 * @returns tea.Model - The model after it
 * @returns tea.Cmd - The ticks that carry on what the command started
 */
func (m Model) handleRemote(msg RemoteMsg) (tea.Model, tea.Cmd) {
	answer := func(text string) {
		select {
		case msg.Reply <- text:
		default: // nobody is waiting any more
		}
	}

	if msg.Text == RemoteIdle {
		if m.busy(time.Now()) {
			answer("busy\n")
		} else {
			answer("idle\n")
		}
		return m, nil
	}

	call, isCommand := parser.Parse(msg.Text)
	if !isCommand {
		answer("not a command: commands start with /   (try /look or /help-tools)\n")
		return m, nil
	}
	t, ok := m.registry.Get(call.Name)
	if !ok {
		answer("unknown command: /" + call.Name + "   (try /help-tools)\n")
		m.feed.Ran(call.Raw, false)
		return m, nil
	}
	m.eyes.Set(m.sight(time.Now()))
	result, err := t.Execute(context.Background(), argsOf(t, call))
	if err != nil {
		answer("/" + call.Name + ": " + err.Error() + "\n")
		m.feed.Ran(call.Raw, false)
		return m, nil
	}

	var acts []effects.Effect
	var pages []string
	for _, e := range result.Effects {
		if page, ok := e.(effects.ShowTextEffect); ok {
			pages = append(pages, strings.Join(page.Lines, "\n"))
			continue
		}
		acts = append(acts, e)
	}
	// The title screen is for a person to look at; a command from outside
	// that does something needs the globe, so it goes there at once (a
	// flight would otherwise never start: the title screen spins the
	// globe itself).
	if len(acts) > 0 && m.phase != phaseInteractive {
		m.velocity = 0
		m.phase, m.focus = phaseInteractive, focusGlobe
	}
	m.aside = ""
	m.applyEffects(acts)
	// What was done from outside is listed in the talk area, so the person
	// watching sees why the globe moved. What was said is there already.
	said := false
	for _, e := range acts {
		switch e.(type) {
		case effects.SayEffect, effects.ChartEffect:
			said = true
		}
	}
	if len(acts) > 0 && !said {
		m.feed.Ran(call.Raw, true)
	}

	reply := result.Text + m.aside
	if len(pages) > 0 {
		// The page is the answer; the one-line summary was for a status
		// line the caller does not have.
		reply = strings.Join(pages, "\n\n")
	}
	answer(reply + "\n")

	if len(acts) == 0 {
		return m, nil // a question: nothing on screen changes
	}
	beat := m.layerBeat()
	if result.Text != "" {
		next, cmd := m.showStatus(result.Text + m.aside)
		return next, tea.Batch(cmd, beat)
	}
	return m, tea.Batch(tick(), beat)
}

/**
 * sight - What the app can tell a tool about its own view
 *
 * Written into systemtools.Eyes before every tool runs; /look reads it.
 *
 * @param now - Wall-clock time
 * @returns systemtools.Sight - The view, and what is on it, in words
 */
func (m Model) sight(now time.Time) systemtools.Sight {
	lat, lon := globe.CenterCoord(m.globe)
	s := systemtools.Sight{
		Ready: m.phase == phaseInteractive,
		Lat:   lat, Lon: lon, Zoom: m.zoom, MaxZoom: maxZoom,
		Place:  m.locator.Locate(lat, lon, m.zoom),
		Flying: m.anim != nil,
		World:  m.census.World(),
	}
	// Zoomed in, the screen crops the Earth and the view has a size.
	if m.globe.Radius > 0 && globe.VisibleCap(m.globe) < math.Pi/2 {
		perCell := globe.DegreesPerCell(m.globe) * 111.2
		s.WidthKm = float64(m.globe.Width) * perCell
		s.HeightKm = float64(m.globe.Height) * perCell * 2
	}
	if m.mark != nil {
		s.Marked = m.mark.Name
	}
	if m.panel != nil {
		s.Panel = m.panel.title
	}
	toll := m.peopleLost(now)
	s.Affected, s.Dead, s.ReadoutHidden = toll.Affected, toll.Dead, m.hideToll
	if m.data != nil {
		s.Data = fmt.Sprintf("%q (%s)", m.data.Title, m.data.Summary())
		if m.data.Animated() {
			at := m.dataFrame(now)
			s.Data += fmt.Sprintf("   step %d of %d", at+1, m.data.Steps())
			if label := m.data.FrameLabel(at); label != "" {
				s.Data += " (" + label + ")"
			}
			if m.dataOnce {
				s.Data += "   plays once, " + m.dataPace
			} else {
				s.Data += "   loops, " + m.dataPace
			}
		}
	}
	s.Outbreak = m.outbreakInWords(now) // as the last heartbeat left it
	s.Focus = m.focusInWords()
	s.Flights = m.flightsInWords(now)
	if m.layers.IsOn(aviation.ID) {
		s.Airports = airportsInWords(m.painter.AirportsShown(), m.layers.Variant(aviation.ID) == aviation.OnlyHubs)
	}
	return s
}

/**
 * airportsInWords - How many airports are on screen, for /look
 *
 * @param shown - The count on screen for each aviation.Size
 * @param hubsOnly - The layer is showing only its hubs
 * @returns string - The counts by size, and what zooming in will add
 */
func airportsInWords(shown [3]int, hubsOnly bool) string {
	if shown == [3]int{} {
		return "none on screen"
	}
	var parts []string
	for size, n := range shown {
		if n == 1 {
			parts = append(parts, "1 "+aviation.Size(size).String())
		} else if n > 1 {
			parts = append(parts, fmt.Sprintf("%d %ss", n, aviation.Size(size)))
		}
	}
	if hubsOnly {
		return strings.Join(parts, ", ") + " on screen (three-letter codes appear as you zoom in)"
	}
	return strings.Join(parts, ", ") + " on screen (smaller ones and three-letter codes appear as you zoom in)"
}

/**
 * applyEffects - Does what a tool asked for
 *
 * The one place a tool's effects become changes to the app. A new effect
 * needs a case here.
 *
 * @param effs - The effects, in the order the tool gave them
 */
func (m *Model) applyEffects(effs []effects.Effect) {
	for _, e := range effs {
		switch ef := e.(type) {
		case effects.FocusEffect:
			m.applyFocus(ef)
		case effects.TeleportEffect:
			m.leaveFocus() // /tp is the globe's: it is shown the flight
			m.mark = nil   // a new destination; its own highlight, if any, follows
			m.startTeleport(ef)
		case effects.HighlightEffect:
			// Resolved through the same locator the tool used, so it is
			// the same place. The pointer is what the painter compares.
			if f, ok := m.locator.Find(ef.Place); ok {
				m.mark = &f
			}
		case effects.ShowTextEffect:
			// Reference the tool's (cached) lines — no copy.
			m.panel = &textPanel{title: ef.Title, lines: ef.Lines}
		case effects.LayerEffect:
			m.setLayer(ef.ID, ef.On, ef.Variant)
		case effects.QuakeEffect:
			lat, lon := ef.Lat, ef.Lon
			if ef.Here {
				lat, lon = globe.CenterCoord(m.globe)
			}
			// After a flight there, not during it — unless it is to
			// stay: then whatever flight is under way is someone else's.
			start := time.Now().Add(ef.After)
			if !ef.Stay {
				if m.anim != nil {
					start = start.Add(time.Duration(m.anim.total-m.anim.frame)*frameInterval + quakeLead)
				}
				m.animNext = nil
			}
			m.ruin.Forget(time.Now())
			quake := m.ruin.AddQuake(lat, lon, ef.Magnitude, start)
			m.aside = faultNote(m.ruin) + waveNote(quake)
		case effects.SayEffect:
			if ef.Clear {
				m.feed.Clear()
			} else {
				m.feed.Say(ef.Text, time.Now())
			}
		case effects.ChartEffect:
			m.feed.Chart(ef.Spec, time.Now())
		case effects.ReadoutEffect:
			m.hideToll = !ef.On
		case effects.DataEffect:
			m.data, m.dataSince = ef.Set, time.Now()
			m.dataBeat, m.dataOnce, m.dataPace = ef.Beat, ef.Once, ef.Pace
		case effects.StrikeEffect:
			m.ruin.Forget(time.Now())
			m.launchStrike(ef)
		case effects.RestoreEffect:
			m.ruin.Reset()
			m.endOutbreak(time.Now())
		case effects.OutbreakEffect:
			m.applyOutbreak(ef)
		case effects.FlightEffect:
			m.applyFlight(ef)
		}
	}
}

// ---------------------------------------------------------------------------
// World layers
// ---------------------------------------------------------------------------
//
// A live layer has to keep moving after the last key press: the sun travels,
// the lights sparkle. Interactive mode is otherwise tick-free, so layers get
// their own heartbeat, separate from the frame loop that drives teleports
// and the status line. It runs at the fastest rate anything live needs:
//
//   nothing live                       no beat at all
//   day/night, only daylight in view   every 10 s  (the sun still moves)
//   day/night, darkness or fading      every frame (lights are sparkling)
//   a data set playing                 one beat a step
//   flights, an outbreak, the focus
//   view, ruin                         each at its own beat (see layerBeat)

/**
 * setLayer - Switches a world layer
 *
 * This is the only place layer state is written; the /world tool only
 * ever asks for it through a LayerEffect. Switching the day/night cycle
 * starts its fade.
 *
 * @param id - The layer
 * @param on - The state it is to end up in
 * @param variant - Which form of the layer to show; set only when on
 */
func (m *Model) setLayer(id string, on bool, variant string) {
	if on {
		m.layers.SetVariant(id, variant)
	}
	if id == sky.DayNightID && on != m.layers.IsOn(id) {
		// Start the fade from wherever the previous one had got to, so a
		// quick off-then-on never jumps.
		now := time.Now()
		m.dncFrom = m.dncStrength(now)
		m.dncSince = now
	}
	m.layers.SetOn(id, on)
}

// dncStrength is how visible the day/night cycle is at an instant: 0 = not
// at all, 1 = full. It eases between the two for layerFade after a switch.
func (m Model) dncStrength(now time.Time) float64 {
	target := 0.0
	if m.layers.IsOn(sky.DayNightID) {
		target = 1
	}
	t := clamp(float64(now.Sub(m.dncSince))/float64(layerFade), 0, 1)
	return m.dncFrom + (target-m.dncFrom)*easeInOutCubic(t)
}

/**
 * layerBeat - Schedules the next heartbeat, at the rate the view needs
 *
 * It replaces any heartbeat already pending: the one scheduled here
 * carries a new sequence number, and an older one is dropped when it
 * arrives.
 *
 * @returns tea.Cmd - The heartbeat; nil when nothing live needs one, which
 *                    is what lets the loop stop
 */
func (m *Model) layerBeat() tea.Cmd {
	if !m.ready {
		return nil
	}
	now := time.Now()
	on := m.layers.IsOn(sky.DayNightID)
	fading := now.Sub(m.dncSince) < layerFade
	wrecking := m.ruin.Busy(now)
	playing := m.dataPlaying(now)
	flying := m.flightsShowing()
	spreading := m.plague.Running() // whether or not it is on screen
	looking := m.closeUp.live(now)
	if !on && !fading && !wrecking && !playing && !flying && !spreading && !looking {
		return nil
	}

	interval := layerSlowBeat
	if fading || (on && m.darkInView(now)) {
		interval = frameInterval
	}
	if playing {
		// A data set moves a step at a time: no faster than that is needed.
		interval = min(interval, max(m.dataBeat, frameInterval))
	}
	if flying {
		interval = min(interval, flightBeat)
	}
	if spreading {
		interval = min(interval, outbreakBeat)
	}
	if looking {
		interval = min(interval, focusBeat)
	}
	if wrecking {
		interval = ruinBeat
	}

	m.beatSeq++
	seq := m.beatSeq
	return tea.Tick(interval, func(time.Time) tea.Msg { return layerBeatMsg(seq) })
}

// darkInView reports whether any part of the Earth currently on screen is
// past sunset — i.e. whether there are lights to animate.
func (m Model) darkInView(now time.Time) bool {
	lat, lon := globe.CenterCoord(m.globe)
	return sky.SunAt(now).DarkVisible(lat, lon, globe.VisibleCap(m.globe))
}

// panelMaxH and panelMaxW are the most room a text panel may take. Key
// handling and drawing both ask here, so they always agree.
func (m Model) panelMaxH() int { return m.height - 4 }
func (m Model) panelMaxW() int { return m.width - 8 }

// startTeleport begins a flight to the target, dropping any flight planned
// to follow the current one.
func (m *Model) startTeleport(ef effects.TeleportEffect) {
	m.animNext = nil
	m.anim = m.flightTo(ef)
}

/**
 * flightTo - Plans a flight from the view as it is to a target
 *
 * The target rotation inverts globe.CenterCoord (lat = RotationX,
 * lon = -90° - RotationY), and the globe turns the short way round.
 *
 * @param ef - Where to, and the zoom to arrive at (0 keeps the zoom)
 * @returns *teleportAnim - The flight, counted in frames
 */
func (m *Model) flightTo(ef effects.TeleportEffect) *teleportAnim {
	fromY := m.globe.RotationY
	toY := (-90 - ef.Lon) * math.Pi / 180
	delta := math.Mod(toY-fromY, 2*math.Pi)
	if delta > math.Pi {
		delta -= 2 * math.Pi
	}
	if delta <= -math.Pi {
		delta += 2 * math.Pi
	}

	toZoom := m.zoom
	if ef.Zoom > 0 {
		toZoom = clamp(ef.Zoom, minZoom, maxZoom)
	}

	return &teleportAnim{
		fromX:    m.globe.RotationX,
		fromY:    fromY,
		fromZoom: m.zoom,
		toX:      clamp(ef.Lat*math.Pi/180, -maxPitch, maxPitch),
		toY:      fromY + delta,
		toZoom:   toZoom,
		total:    teleportFrames,
	}
}

/**
 * stepTeleport - Moves the flight under way on
 *
 * One frame for a counted flight; to the clock for a clocked one. When
 * the flight ends and another is planned, that one begins from here; and
 * a focus view waiting on the flight opens.
 *
 * @param now - Wall-clock time
 */
func (m *Model) stepTeleport(now time.Time) {
	a := m.anim
	var along float64
	if a.dur > 0 {
		along = float64(now.Sub(a.start)) / float64(a.dur)
		if along < 0 {
			return // not yet
		}
	} else {
		a.frame++
		along = float64(a.frame) / float64(a.total)
	}

	if along >= 1 {
		m.globe.RotationX, m.globe.RotationY = a.toX, a.toY
		m.zoom = a.toZoom
		m.applyZoom()
		m.anim = nil
		if next := m.animNext; next != nil {
			m.animNext = nil
			m.anim = m.flightTo(next.to)
			m.anim.start, m.anim.dur, m.anim.dip = next.start, next.dur, next.dip
		}
		m.focusLanded(now)
		return
	}
	t := easeInOutCubic(along)
	m.globe.RotationX = a.fromX + (a.toX-a.fromX)*t
	m.globe.RotationY = a.fromY + (a.toY-a.fromY)*t
	zoom := a.fromZoom + (a.toZoom-a.fromZoom)*t
	if a.dip > 0 && a.dip < zoom {
		// Furthest back half way, and back in again by the end.
		zoom += (a.dip - zoom) * math.Sin(math.Pi*t)
	}
	m.zoom = zoom
	m.applyZoom()
}

// tollKeeper remembers the last count of the people affected, and which
// state of the scars it was counted for. Shared by every copy of the model.
type tollKeeper struct {
	stamp   uint64
	counted bool
	toll    census.Toll
}

/**
 * peopleLost - The people /destruction has affected so far, estimated
 *
 * Counted again only when the scars have changed: every frame while one
 * is spreading (which is what makes the numbers run), never once they
 * have settled.
 *
 * @param now - Wall-clock time
 * @returns census.Toll - Zero in an untouched world
 */
func (m Model) peopleLost(now time.Time) census.Toll {
	if !m.ruin.Touched() {
		return census.Toll{}
	}
	k := m.toll
	if stamp := m.ruin.Stamp(now); !k.counted || k.stamp != stamp {
		reaches := m.ruin.Reaches()
		patches := make([]census.Patch, len(reaches))
		for i, r := range reaches {
			patches[i] = census.Patch{Lat: r.Lat, Lon: r.Lon, Degrees: r.Degrees}
		}
		k.toll, k.stamp, k.counted = m.census.Count(patches, m.ruin.Harm(now)), stamp, true
	}
	return k.toll
}

/**
 * tollLines - The readout at the top left, as two columns
 *
 * The people /destruction has affected and the outbreak's counts (unless
 * the readout is hidden), then the seismograph while the ground moves
 * and the clock of any wave still crossing the sea.
 *
 * @param now - Wall-clock time
 * @returns labels - The left column
 * @returns figures - The right column, in its own colour
 */
func (m Model) tollLines(now time.Time) (labels, figures []string) {
	toll := m.peopleLost(now)
	world := readoutRow{"WORLD POPULATION", m.census.World() - toll.Dead - m.plague.Report().World.Dead}
	rows := []readoutRow{
		world,
		{"IN THE RUINS", toll.Affected},
		{"LOST (ESTIMATED)", toll.Dead},
	}
	wide := len(grouped(m.census.World()))
	if m.hideToll || m.ruin.Scars() == 0 {
		rows = nil // the seismograph and a wave's clock are still shown
	}
	if !m.hideToll {
		if plague := m.outbreakRows(); len(plague) > 0 {
			if rows == nil {
				rows = append(rows, world)
			}
			rows = append(rows, plague...)
		}
	}
	for _, r := range rows {
		labels = append(labels, r.label)
		figures = append(figures, fmt.Sprintf("%*s", wide, grouped(r.n)))
	}
	// The seismograph, while the ground is moving and a little after.
	if readings, e := m.ruin.Seismogram(now, traceWidth, traceSpan); readings != nil {
		labels = append(labels, fmt.Sprintf("SEISMOGRAPH M%.1f", e.Magnitude))
		figures = append(figures, traceLine(readings))
	}
	// The clock of a wave still crossing the sea: hours since its
	// earthquake, an hour passing every second.
	for _, w := range m.ruin.Waves() {
		if h := w.Hours(now); h >= 0 && !w.Over(now) {
			labels = append(labels, "TSUNAMI")
			figures = append(figures, fmt.Sprintf("%*s", wide, fmt.Sprintf("T+%.1f H", h)))
		}
	}
	return labels, figures
}

// faultNote says, for the status line, which fault the latest earthquake
// broke.
func faultNote(r *ruin.State) string {
	marks := r.Epicentres()
	if len(marks) == 0 || marks[len(marks)-1].Kind == "" {
		return ""
	}
	e := marks[len(marks)-1]
	if e.Fault == "" {
		return "   on a " + e.Kind
	}
	return "   on the " + e.Fault + " " + e.Kind
}

// Seismograph: how many readings the trace shows and how much time they
// cover.
const (
	traceWidth = 28
	traceSpan  = 2800 * time.Millisecond
)

// traceLine draws a seismograph's readings as a row of bars.
func traceLine(readings []float64) string {
	bars := []rune("▁▂▃▄▅▆▇█")
	out := make([]rune, len(readings))
	for i, r := range readings {
		out[i] = bars[min(int(r*float64(len(bars))), len(bars)-1)]
	}
	return string(out)
}

// waveNote says, for the status line, what an earthquake did to the sea.
func waveNote(q ruin.Quake) string {
	switch {
	case q.Wave == nil && q.Magnitude >= ruin.LocalMagnitude:
		return "   no tsunami: " + q.NoWave
	case q.Wave == nil:
		return ""
	case q.Wave.ReachKm == 0:
		return "   tsunami: crossing the ocean"
	}
	return fmt.Sprintf("   tsunami: coasts within %.0f km", q.Wave.ReachKm)
}

// grouped writes a count with a comma every three digits: 7,654,092,021.
func grouped(n int64) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}

// The view a strike is watched from, and how the camera gets there.
const (
	// Zoom at the target = this / degrees the shockwave runs: 65 puts the
	// shockwave's reach at 40% of the screen's height.
	strikeWatchK    = 65.0
	strikeDipK      = 55.0 // zoom mid-flight = this / degrees flown
	strikeSiteZoom  = 5.0  // zoom on a launch site that had to be flown to
	strikeCountdown = 400 * time.Millisecond
)

/**
 * launchStrike - Starts a missile and sends the camera after it
 *
 * From where the user is looking, the camera simply travels with the
 * missile. From somewhere else it flies to the launch site first, so the
 * launch is seen; the missile leaves when it has arrived.
 *
 * @param ef - The launch site, the target and the size
 */
func (m *Model) launchStrike(ef effects.StrikeEffect) {
	here, hereLon := globe.CenterCoord(m.globe)
	if ef.FromHere {
		ef.FromLat, ef.FromLon = here, hereLon
	}
	if ef.Here {
		ef.Lat, ef.Lon = here, hereLon
	}
	m.mark = nil

	now := time.Now()
	flight := ruin.FlightTime(ef.FromLat, ef.FromLon, ef.Lat, ef.Lon)
	if flight == 0 {
		// Launched at the place it is aimed at: nothing to follow.
		m.ruin.AddStrike(ef.FromLat, ef.FromLon, ef.Lat, ef.Lon, ef.Km, now.Add(strikeCountdown), 0)
		return
	}

	launch := now.Add(strikeCountdown)
	if !ef.FromHere {
		m.startTeleport(effects.TeleportEffect{Lat: ef.FromLat, Lon: ef.FromLon, Zoom: strikeSiteZoom})
		launch = launch.Add(teleportFrames * frameInterval)
	}
	strike := m.ruin.AddStrike(ef.FromLat, ef.FromLon, ef.Lat, ef.Lon, ef.Km, launch, flight)

	follow := &plannedFlight{
		to: effects.TeleportEffect{
			Lat: ef.Lat, Lon: ef.Lon,
			Zoom: clamp(strikeWatchK/(strike.Shock*180/math.Pi), 1, maxZoom),
		},
		start: launch,
		dur:   flight,
		dip:   clamp(strikeDipK/math.Max(strike.Degrees(), 1), 0.9, maxZoom),
	}
	if m.anim != nil {
		m.animNext = follow // after the flight to the launch site
		return
	}
	m.anim = m.flightTo(follow.to)
	m.anim.start, m.anim.dur, m.anim.dip = follow.start, follow.dur, follow.dip
}

// showStatus writes the status line and keeps the frame loop going, so
// the line can run out and whatever was just started moves.
func (m Model) showStatus(text string) (tea.Model, tea.Cmd) {
	m.status = text
	m.statusUntil = time.Now().Add(statusDuration)
	return m, tick()
}

// easeInOutCubic eases a flight: slow away, fast between, slow to arrive.
func easeInOutCubic(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

/**
 * View - Paints the frame (tea.Model)
 *
 * Back to front: the Earth, or the focus view in its place, then the
 * floating UI.
 *
 * @returns string - The frame; "" on OLLIN's own screen, which has been
 *                   given it already
 */
func (m Model) View() string {
	defer m.releaseOnPanic()

	own := m.display != nil
	switch {
	case m.quitting && own, !m.ready && own:
		return ""
	case m.quitting:
		return "Goodbye.\n"
	case !m.ready:
		return loadingView(m.width, m.height)
	}

	var f *screen.Frame
	if own {
		f = m.display.Frame(m.styles, m.width, m.height) // recycled
	} else {
		f = screen.NewFrame(m.styles, m.width, m.height)
	}

	now := time.Now()
	if m.closeUp.showing() && m.phase == phaseInteractive {
		// The close view takes the globe's place; the floating UI stays.
		m.closeUp.world(m.layers, m.dncStrength(now), now)
		m.closeUp.view.ShowData(m.data, m.dataFrame(now))
		m.closeUp.view.Paint(f, m.closeUp.looks, now)
		overlay.Draw(f, m.interactiveElements())
		if own {
			m.display.Present(f)
			return ""
		}
		return f.ANSI()
	}
	m.painter.ShowFaults(m.layers.IsOn(faults.ID), m.layers.Variant(faults.ID))
	m.painter.ShowRelief(m.layers.IsOn(relief.ID))
	m.painter.ShowAirports(m.layers.IsOn(aviation.ID), m.layers.Variant(aviation.ID))
	switch {
	case !m.flightsShowing():
		m.painter.ShowFlights(false, nil, false)
	case m.layers.Variant(aviation.FlightsID) == aviation.OnlyTracked:
		m.painter.ShowFlights(true, m.skies.Tracked(now), true) // the rest of the sky need not be worked out
	default:
		m.painter.ShowFlights(true, m.skies.Flights(now), false)
	}
	m.painter.ShowOutbreak(m.layers.IsOn(outbreak.ID))
	m.painter.ShowData(m.data, m.dataFrame(now))
	m.painter.Paint(f, m.globe, m.dncStrength(now), now, m.twinkleClock(now), m.mark)
	if m.phase == phaseInteractive {
		overlay.Draw(f, m.interactiveElements())
	} else {
		overlay.Draw(f, m.splashElements())
	}

	if own {
		m.display.Present(f)
		return ""
	}
	return f.ANSI()
}

// releaseOnPanic gives the terminal back before a panic travels on. Bubble
// Tea catches the panic and prints it; without this the report would be
// written into the alternate screen and vanish with it.
func (m Model) releaseOnPanic() {
	if m.display == nil {
		return
	}
	if r := recover(); r != nil {
		m.display.Close()
		panic(r)
	}
}

/**
 * splashElements - The title screen's overlay
 *
 * Its instruments, the logo and a hint. While it is being left, what the
 * globe view will show is uncovered behind the first ring running out,
 * and the hint goes once that has begun.
 *
 * @returns []overlay.Element - The elements, back to front
 */
func (m Model) splashElements() []overlay.Element {
	var elems []overlay.Element
	hint := overlay.NewText(0, m.height-2, "#9DB4C0",
		[]string{centerStr("ENTER: explore   •   q / a: zoom   •   Ctrl+C: quit", m.width)})

	switch {
	case m.phase == phaseStopping:
		// Leaving: the logo lines up, beats and lets go, for exactly as
		// long as the globe takes to come to rest.
		p := m.stopProgress()
		elems = append(elems, m.hud.Leaving(m.width, m.height, p, titleReserve),
			m.logo.Leave(m.width, m.height, m.leftAt, p, titleReserve))
		if splash.Letting(p) {
			elems = append(elems, m.logo.Uncover(m.width, m.height, p, titleReserve, m.interactiveElements()))
		} else {
			elems = append(elems, hint)
		}
	default:
		elapsed := time.Since(m.started)
		m.hud.Track(m.titleFacts(time.Now()), m.width, m.height, elapsed, titleReserve)
		elems = append(elems, m.hud.Element(m.width, m.height, elapsed, titleReserve),
			m.logo.Element(m.width, m.height, elapsed, 1, titleReserve), hint)
	}
	return elems
}

/**
 * interactiveElements - The floating UI
 *
 * The header, the panel, the input, the readout, the data's key, the
 * status line and the talk area; or a text panel alone when one is open.
 * In the focus view the header and the readout are of the place the
 * camera is over.
 *
 * @returns []overlay.Element - The elements, back to front
 */
func (m Model) interactiveElements() []overlay.Element {
	// An open panel is shown alone, in the middle of the screen.
	if m.panel != nil {
		box := components.TextPanel(m.panel.title, m.panel.lines,
			m.panelMaxW(), m.panelMaxH(), m.panel.scroll)
		px := (m.width - overlay.Width(box)) / 2
		py := (m.height - overlay.Height(box)) / 2
		if px < 0 {
			px = 0
		}
		if py < 0 {
			py = 0
		}
		return []overlay.Element{overlay.NewSolidBox(px, py, box)}
	}

	lat, lon := globe.CenterCoord(m.globe)
	location := m.locator.Locate(lat, lon, m.zoom)
	if m.closeUp.showing() {
		lat, lon = m.closeUp.view.Cam.Lat, m.closeUp.view.Cam.Lon
		location = m.focusPlace()
	}
	coords := formatCoord(lat, lon)

	var elems []overlay.Element

	// Header (tab + underline, top).
	elems = append(elems, overlay.NewSolidBox(0, 0, components.Header(m.width, location, coords)))

	panelFocused := m.focus == focusPanel

	// Settings (top-right) — part of the right panel zone.
	settings := components.Settings(m.panelSel == 0, panelFocused)
	sx := m.width - overlay.Width(settings) - 1
	elems = append(elems, overlay.NewSolidBox(sx, 4, settings))

	// Toggles (bottom-right) — 1/2/3 hotkeys, selection shared with Settings.
	toggles := components.Toggles(m.panelSel, panelFocused, m.traffic, m.namesOn(), detailLabels[m.detail])
	tx := m.width - overlay.Width(toggles) - 1
	ty := m.height - overlay.Height(toggles) - 1
	elems = append(elems, overlay.NewSolidBox(tx, ty, toggles))

	// Input (bottom-left) with hints below.
	inputBox := m.input.RenderWithHints([]string{"Enter: Send", "Ctrl+J: New Line", "Tab: Navigate"})
	iy := m.height - overlay.Height(inputBox) - 1
	elems = append(elems, overlay.NewSolidBox(2, iy, inputBox))

	// The people /destruction has affected (top-left, under the header),
	// once the world carries a scar or an outbreak has begun.
	keyRow := tollRow
	if m.closeUp.showing() {
		// Close up, that corner says what the view is of instead.
		labels, figures := m.focusRows()
		elems = append(elems,
			overlay.NewText(3, tollRow, tollLabelColor, labels),
			overlay.NewText(3+tollLabelWidth, tollRow, tollFigureColor, figures))
		keyRow += len(labels) + 1
	} else if m.ruin.Touched() || m.plague.Begun() {
		labels, figures := m.tollLines(time.Now())
		elems = append(elems,
			overlay.NewText(3, tollRow, tollLabelColor, labels),
			overlay.NewText(3+tollLabelWidth, tollRow, tollFigureColor, figures))
		if len(labels) > 0 {
			keyRow += len(labels) + 1
		}
	}

	// What the data over the globe is, and what its colours mean (top-left,
	// under the readout when both are up).
	elems = append(elems, m.dataKey(keyRow, iy-2, time.Now())...)

	// Transient status line (command feedback, notices) above the input.
	// That row is kept for it: the data's key and the talk area end above.
	if m.status != "" && iy > 0 {
		elems = append(elems, overlay.NewText(3, iy-1, "#9DB4C0", []string{m.status}))
	}

	// The talk area: above the status row, as wide as the input, growing
	// upward from it. Its left edge lines up with the text in the input.
	if talk := m.feed.Render(overlay.Width(inputBox)-2, time.Now()); talk != "" {
		if ty := iy - 2 - overlay.Height(talk); ty > tollRow {
			elems = append(elems, overlay.NewSolidBox(3, ty, talk))
		}
	}

	return elems
}

// dataKeyWidth is the widest the data layer's key is written.
const dataKeyWidth = 40

/**
 * dataKey - The key to the data set showing
 *
 * Its title, what the values are counted in, the time step on screen, a
 * swatch for each colour and where the data is from. A solid box, so it
 * reads over a busy map.
 *
 * @param top - The key's first row
 * @param bottom - The row it must end above
 * @param now - Wall-clock time, for the time step
 * @returns []overlay.Element - The box; none without a data set or room
 */
func (m Model) dataKey(top, bottom int, now time.Time) []overlay.Element {
	if m.data == nil || bottom-top < 1 {
		return nil
	}
	type part struct{ color, text string }
	var rows [][]part
	title := strings.ToUpper(m.data.Title)
	if m.data.Unit != "" {
		title += "  (" + m.data.Unit + ")"
	}
	rows = append(rows, []part{{tollFigureColor, title}})
	if m.data.Animated() {
		at := m.dataFrame(now)
		step := fmt.Sprintf("%d/%d", at+1, m.data.Steps())
		if label := m.data.FrameLabel(at); label != "" {
			step = label + "   " + step
		}
		rows = append(rows, []part{{"#7FE0FF", step}})
	}
	palette := dataset.Palette()
	for _, k := range m.data.Legend {
		if int(k.Tone) >= 1 && int(k.Tone) <= len(palette) {
			rows = append(rows, []part{{palette[k.Tone-1], "██ "}, {tollLabelColor, k.Text}})
		}
	}
	if m.data.Note != "" {
		rows = append(rows, []part{{tollLabelColor, m.data.Note}})
	}
	if len(rows) > bottom-top {
		rows = rows[:bottom-top]
	}

	// Every row is cut to the key's width and padded to the widest, with
	// a column of air either side.
	width := 0
	for i, row := range rows {
		n := 0
		for j, p := range row {
			r := []rune(p.text)
			if n+len(r) > dataKeyWidth {
				r = r[:max(0, dataKeyWidth-n)]
				rows[i][j].text = string(r)
			}
			n += len(r)
		}
		width = max(width, n)
	}
	lines := make([]string, len(rows))
	for i, row := range rows {
		var b strings.Builder
		b.WriteByte(' ')
		n := 0
		for _, p := range row {
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(p.color)).Render(p.text))
			n += len([]rune(p.text))
		}
		b.WriteString(strings.Repeat(" ", width-n+1))
		lines[i] = b.String()
	}
	return []overlay.Element{overlay.NewSolidBox(2, top, strings.Join(lines, "\n"))}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// loadingView is the screen before the terminal's size is known.
func loadingView(width, height int) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(globe.Color)).
		Align(lipgloss.Center, lipgloss.Center).
		Width(width).
		Height(height).
		Render("Loading OLLIN...")
}

// formatCoord writes a position for the header: 17.0°N  96.7°W.
func formatCoord(lat, lon float64) string {
	ns := "N"
	if lat < 0 {
		ns, lat = "S", -lat
	}
	ew := "E"
	if lon < 0 {
		ew, lon = "W", -lon
	}
	return fmt.Sprintf("%.1f°%s  %.1f°%s", lat, ns, lon, ew)
}

// clamp holds a value between two limits.
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// centerStr pads a line on the left so it sits in the middle of a width.
func centerStr(s string, width int) string {
	pad := (width - len([]rune(s))) / 2
	if pad < 0 {
		pad = 0
	}
	return strings.Repeat(" ", pad) + s
}
