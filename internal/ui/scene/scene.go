// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Scene
//
// The Earth as cells: the globe and its world layers, painted into a
// screen.Frame ready for the floating UI to go on top.
//
// The point of this package is to NOT do that work on every frame. What
// the Earth looks like splits cleanly in two:
//
//   THE PICTURE AT REST   Where every border, grid dot and light is, and
//                         how dark each cell is. Depends only on the view
//                         (rotation, zoom, size), on where the sun is, and
//                         on how far a layer has faded in. Expensive:
//                         projecting every border and looking up every
//                         cell's place, sunlight and city lights.
//
//   WHAT MOVES            Which lights are flickering right now. Depends
//                         on the clock. Cheap: a few hundred cells.
//
// The Painter keeps the picture at rest for the view it last painted. While
// the view holds still — which is whenever you are looking rather than
// steering — a frame is a copy of that picture plus the lights that are
// twinkling at that instant. Nothing is projected, nothing is looked up,
// and (because the cells that did not twinkle are bit-for-bit the same as
// last frame) the screen sends the terminal only the lights that changed.
//
// The sun is advanced in steps of sunStep rather than continuously: the
// terminator crawls at a quarter of a degree a minute, so a finer step
// would rebuild the picture constantly to move nothing visible.
//
// One place can be MARKED (/tp ... -highlight): its outline is drawn in the
// mark's colour over everything else, and the globe's other lines are
// painted from a dulled palette so it stands out. Which place is marked is
// part of the view, so marking and unmarking rebuild the picture at rest.
//
// The world layers fall on the same two sides. The land's height, the
// fault lines and the airports hold still: they are part of the picture
// at rest, and switching one on or off is a change of view. A data set,
// the outbreak and the flights change with time: they are laid over
// every frame after the twinkle, in that order.
//
// /destruction adds a third thing to the split. Its SCARS are part of the
// picture at rest (lights out, map scorched) and are remembered by a
// stamp in the view; its EARTHQUAKES are what moves: they knock the globe
// off centre for a moment — which is simply another view — and their
// rings are drawn over the finished picture each frame. A missile and its
// explosion are drawn the same way, and its flash recolours the frame.
//
// Not safe for concurrent use: one Painter belongs to one render loop.

package scene

import (
	"math"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	"github.com/CruzCortes/OLLIN/internal/world/dataset"
	"github.com/CruzCortes/OLLIN/internal/world/faults"
	"github.com/CruzCortes/OLLIN/internal/world/outbreak"
	"github.com/CruzCortes/OLLIN/internal/world/relief"
	"github.com/CruzCortes/OLLIN/internal/world/ruin"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
)

// sunStep is how often the sun's position is brought up to date.
const sunStep = 10 * time.Second

// Painter paints the Earth, remembering the picture at rest between frames.
type Painter struct {
	world, states []geo.Feature
	dayNight      *sky.DayNight
	styles        *screen.Styles
	palette       []screen.Style  // style per tone; palette[0] is the globe's own
	receded       []screen.Style  // the same tones while a place is marked
	markStyle     screen.Style    // the marked place's outline
	ruin          *ruin.State     // what /destruction has done; nil = nothing can
	ruinTone      uint8           // where ruin's tones start in the palette
	faults        *faults.Set     // the fault map; nil = no such layer
	faultTone     uint8           // where its tones start in the palette
	showFaults    bool            // whether the layer is on
	faultVariant  string          // which of its lines show ("" = all)
	relief        *relief.Map     // the height of the land; nil = no such layer
	reliefTone    uint8           // where its tones start in the palette
	showRelief    bool            // whether the layer is on
	airports      *aviation.Set   // the airports; nil = no such layer
	airTone       uint8           // where their tones start in the palette
	outbreak      *outbreak.State // nil = no outbreak to draw
	outbreakTone  uint8           // where its tones start in the palette
	outbreakOn    bool            // /world=virus
	outbreakShown int             // screen cells the last frame marked
	outbreakKeep  []bool          // scratch: cells that belong to other layers
	showAirports  bool            // whether the layer is on
	airVariant    string          // which of them show ("" = all)
	flight        flightShow      // the flights to draw (flights.go)
	dataTone      uint8           // where the data layer's tones start in the palette
	data          *dataset.Set    // the data set showing over the globe; nil = none
	dataFrame     int             // which of its time steps

	held   *picture // the picture at rest for the last view painted
	builds int      // how many times the picture at rest has been worked out
}

// view is everything the picture at rest depends on. Two frames with equal
// views show the same picture at rest.
type view struct {
	globe    globe.Config
	strength float64      // how visible the day/night cycle is, 0..1
	sunStep  int64        // which step of the sun's travel (0 when the layer is off)
	mark     *geo.Feature // the place being pointed out; nil for none
	ruin     uint64       // which state the scars are in (ruin.State.Stamp)
	faults   bool         // whether the fault lines are showing
	variant  string       // which of them (faults.OnlyMain, ...; "" = all)
	relief   bool         // whether the land's height is showing
	airports bool         // whether the airports are showing
	hubsOnly bool         // only the largest of them
}

// picture is the picture at rest for one view, and what each frame needs
// to lay the moving things over it.
type picture struct {
	view   view
	base   *screen.Frame // the globe and layers at rest
	field  *sky.Field    // the day/night layer over this view; nil when not showing
	marked []int32       // cells of the marked place's outline, as indexes into base
	// Cells of the fault and airport layers, kept to be put back after the
	// twinkle: a light under a line, a mark or a label must not break it.
	pinned []pin
	// How many airports the picture shows, by size.
	airports [3]int
	// The place each cell shows (latitude, longitude; NaN off the globe
	// and on its rim),
	// worked out the first time a frame needs it: a wave crossing the sea
	// or the ground is drawn into every frame and must not unproject every
	// cell each time.
	places []float32
	// The data layer's cells for this view: worked out again only when
	// the set or its time step changes.
	dataSet   *dataset.Set
	dataFrame int
	dataCache dataset.Cache
	dataPins  []dataPin
}

// dataPin is one cell of the data layer.
type dataPin struct {
	at   int32
	cell screen.Cell
	fill bool // coloured-in ground: gives way to borders, lines and names
}

// pin is one cell that stays as it is whatever twinkles under it.
type pin struct {
	at   int32
	cell screen.Cell
}

/**
 * New - Creates a Painter
 * @param world, states - Border features, drawn by the globe
 * @param dayNight - The day/night layer's painter; nil = no such layer
 * @param styles - Style table shared with every frame that will be painted
 * @param palette - Style per tone: sky.Palette first, then the palette
 *                  of every layer given with a ...With method
 * @returns *Painter - The painter, holding no picture yet
 */
func New(world, states []geo.Feature, dayNight *sky.DayNight, styles *screen.Styles, palette []screen.Style) *Painter {
	return &Painter{world: world, states: states, dayNight: dayNight, styles: styles, palette: palette}
}

/**
 * RuinWith - Lets the painter draw what /destruction does
 *
 * @param state - The world's ruin, shared with whoever changes it
 * @param tone - Where ruin's tones start in the palettes: the palette
 *               given to New (and the receded one) must hold
 *               ruin.Palette() from this index on
 * @returns *Painter - The painter, for chaining
 */
func (p *Painter) RuinWith(state *ruin.State, tone uint8) *Painter {
	p.ruin, p.ruinTone = state, tone
	return p
}

/**
 * FaultsWith - Gives the painter the fault-line layer
 *
 * @param set - The fault map
 * @param tone - Where its tones start in the palettes, which must hold
 *               faults.Palette() from this index on
 * @returns *Painter - The painter, for chaining
 */
func (p *Painter) FaultsWith(set *faults.Set, tone uint8) *Painter {
	p.faults, p.faultTone = set, tone
	return p
}

// ShowFaults switches the fault-line layer on or off for the frames that
// follow, and says which of its lines to show: faults.OnlyMain,
// faults.OnlyOthers, or "" for both.
func (p *Painter) ShowFaults(on bool, variant string) { p.showFaults, p.faultVariant = on, variant }

/**
 * ReliefWith - Gives the painter the elevation layer
 *
 * @param m - The height of the land
 * @param tone - Where its tones start in the palettes, which must hold
 *               relief.Palette() from this index on
 * @returns *Painter - The painter, for chaining
 */
func (p *Painter) ReliefWith(m *relief.Map, tone uint8) *Painter {
	p.relief, p.reliefTone = m, tone
	return p
}

/**
 * DataWith - Tells the painter where the data layer's colours are
 * @param tone - Where its tones start in the palettes, which must hold
 *               dataset.Palette() from this index on. While it is 0 no
 *               data set is drawn.
 * @returns *Painter - The painter, for chaining
 */
func (p *Painter) DataWith(tone uint8) *Painter {
	p.dataTone = tone
	return p
}

// ShowData sets the data set drawn over the globe in the frames that
// follow, and which of its time steps; nil draws none.
func (p *Painter) ShowData(set *dataset.Set, frame int) { p.data, p.dataFrame = set, frame }

// ShowRelief switches the elevation layer on or off for the frames that
// follow.
func (p *Painter) ShowRelief(on bool) { p.showRelief = on }

/**
 * MarkWith - Sets how a marked place and the rest of the globe are drawn
 *
 * Without this, marking a place changes nothing.
 *
 * @param line - Style of the marked place's outline
 * @param receded - Style per tone for everything else, same order and
 *                  length as the palette given to New
 * @returns *Painter - The painter, for chaining
 */
func (p *Painter) MarkWith(line screen.Style, receded []screen.Style) *Painter {
	p.markStyle, p.receded = line, receded
	return p
}

/**
 * Paint - Paints the Earth into a frame
 *
 * The picture at rest is built again only when the view differs from the
 * one held. A frame of another size than the view gets that picture
 * clipped to it, without the data, the outbreak, the flights or the
 * waves.
 *
 * @param f - Blank frame to paint, normally the size of the view
 * @param cfg - The globe's view: rotation, zoom, size
 * @param strength - How visible the day/night cycle is: 0 = off, 1 = full;
 *                   in between while it fades
 * @param now - Wall-clock time: places the sun
 * @param seconds - Running time: drives the twinkle
 * @param mark - The place to point out, or nil. Keep passing the same
 *               pointer for as long as the same place is marked.
 */
func (p *Painter) Paint(f *screen.Frame, cfg globe.Config, strength float64, now time.Time, seconds float64, mark *geo.Feature) {
	v := view{globe: cfg}
	if len(p.receded) == len(p.palette) {
		v.mark = mark
	}
	if strength > 0 && p.dayNight != nil {
		v.strength = strength
		v.sunStep = now.UnixNano() / int64(sunStep)
	}
	if v.faults = p.showFaults && p.faults != nil; v.faults {
		v.variant = p.faultVariant
	}
	v.relief = p.showRelief && p.relief != nil
	if v.airports = p.showAirports && p.airports != nil; v.airports {
		v.hubsOnly = p.airVariant == aviation.OnlyHubs
	}
	if p.ruin != nil {
		v.ruin = p.ruin.Stamp(now)
		// An earthquake knocks the whole globe about: a different view.
		dx, dy := p.ruin.Shake(now)
		v.globe.CenterX += dx
		v.globe.CenterY += dy
	}
	if p.held == nil || p.held.view != v {
		p.build(v, now)
	}
	pic := p.held

	// The picture at rest...
	if f.W == pic.base.W && f.H == pic.base.H {
		copy(f.Cells, pic.base.Cells)
	} else {
		for y := 0; y < f.H && y < pic.base.H; y++ {
			n := min(f.W, pic.base.W)
			copy(f.Cells[y*f.W:y*f.W+n], pic.base.Cells[y*pic.base.W:y*pic.base.W+n])
		}
	}

	// ...plus what is moving right now.
	if pic.field != nil {
		pic.field.Twinkle(seconds, func(x, y int, tone uint8) {
			if int(tone) < len(p.palette) {
				f.SetStyle(x, y, p.palette[tone])
			}
		})
		f.RestAt(pic.field.NextRow(seconds))

		// A twinkling light under the marked outline has just been given
		// a light's colour; the outline stays whole.
		for _, i := range pic.marked {
			f.Set(int(i)%pic.base.W, int(i)/pic.base.W, markGlyph, p.markStyle)
		}
		if f.W == pic.base.W && f.H == pic.base.H {
			for _, pn := range pic.pinned {
				f.Cells[pn.at] = pn.cell
			}
		}
	}
	same := f.W == pic.base.W && f.H == pic.base.H

	// ...the data somebody asked to see, over the globe and its layers and
	// under whatever is being destroyed...
	if p.data != nil && same && p.dataTone != 0 {
		p.layData(f, pic)
	}

	// ...where the outbreak is...
	if p.outbreakOn && same && p.outbreak.Begun() {
		p.layOutbreak(f, pic)
	} else {
		p.outbreakShown = 0
	}

	// ...the aircraft in the air at this instant...
	if p.flight.on && same && p.airports != nil {
		p.layFlights(f, pic.view.globe)
	}

	moving := p.ruin != nil && same && (p.ruin.Washing(now) || p.ruin.Trembling(now))
	if moving && pic.places == nil {
		pic.places = placesOf(pic.view.globe, globe.NewUnprojector(pic.view.globe))
	}

	// ...the sea, where a wave is crossing it: only in empty cells, so the
	// map and the lights stay on top...
	if moving {
		if wash := p.ruin.Wash(now, globe.DegreesPerCell(cfg)*kmPerDegree); wash != nil {
			for i := range f.Cells {
				// Over the open sea, and over land the elevation layer
				// filled: the water covers the ground it floods.
				if c := &f.Cells[i]; c.R != 0 && c.R != ' ' && !(pic.view.relief && relief.IsMark(c.R)) {
					continue
				}
				lat := pic.places[2*i]
				if lat != lat { // NaN: off the globe
					continue
				}
				if glyph, tone, ok := wash(float64(lat), float64(pic.places[2*i+1])); ok {
					if t := int(p.ruinTone) + int(tone); t < len(p.palette) {
						f.Cells[i] = screen.Cell{R: glyph, Style: p.palette[t]}
					}
				}
			}
		}
	}

	// ...an earthquake's waves, which move all of that...
	if moving {
		p.heave(f, pic, now)
	}

	// ...what an earthquake has marked and whatever is being destroyed at
	// this instant, over everything...
	if p.ruin != nil && (p.ruin.Busy(now) || p.ruin.Marked()) {
		pr := globe.NewProjector(v.globe)
		p.ruin.Draw(now, 1/v.globe.Radius, pr.Vec, func(x, y int, r rune, tone uint8) {
			if i := int(p.ruinTone) + int(tone); i < len(p.palette) {
				f.Set(x, y, r, p.palette[i])
			}
		})

		// An explosion's flash: for an instant everything on screen is
		// the colour of the light falling on it.
		if tone, ok := p.ruin.Glare(now); ok {
			if i := int(p.ruinTone) + int(tone); i < len(p.palette) {
				glare := p.palette[i]
				for j := range f.Cells {
					if c := &f.Cells[j]; c.R != 0 && c.R != ' ' {
						c.Style = glare
					}
				}
			}
		}
	}
}

/**
 * layData - Draws the data layer into a frame
 *
 * The cells are traced once for a view, a set and a time step, and laid
 * again every frame after, since the twinkle below them is painted
 * afresh each time. Coloured-in ground goes only into fillable cells and
 * colours the borders it meets; markers, lines and names go over
 * anything but the rim.
 *
 * @param f - Frame being painted, the size of the picture
 * @param pic - The held picture, which keeps the traced cells
 */
func (p *Painter) layData(f *screen.Frame, pic *picture) {
	if pic.dataSet != p.data || pic.dataFrame != p.dataFrame {
		if pic.dataSet != p.data {
			pic.dataCache = dataset.Cache{}
		}
		if pic.places == nil {
			pic.places = placesOf(pic.view.globe, globe.NewUnprojector(pic.view.globe))
		}
		cfg := pic.view.globe
		marks := p.data.Trace(dataset.View{
			W: cfg.Width, H: cfg.Height,
			Places: pic.places,
			Point:  globe.NewProjector(cfg).Point,
			Span:   globe.DegreesPerCell(cfg),
		}, p.dataFrame, &pic.dataCache)

		pic.dataPins = pic.dataPins[:0]
		for _, m := range marks {
			tone := int(p.dataTone) + int(m.Tone) - 1
			if m.Tone == 0 || tone >= len(p.palette) || m.X < 0 || m.Y < 0 || m.X >= cfg.Width || m.Y >= cfg.Height {
				continue
			}
			pic.dataPins = append(pic.dataPins, dataPin{int32(m.Y*cfg.Width + m.X), screen.Cell{R: m.Glyph, Style: p.palette[tone]}, m.Fill})
		}
		pic.dataSet, pic.dataFrame = p.data, p.dataFrame
	}
	for _, dp := range pic.dataPins {
		c := &f.Cells[dp.at]
		switch {
		case c.R == rimGlyph:
			// Nothing is drawn on the edge of the Earth.
		case !dp.fill || fillable(c.R):
			*c = dp.cell
		case c.R == markGlyph:
			// A border inside coloured ground takes the colour and stays a
			// border: from far out a small country is nothing but border.
			c.Style = dp.cell.Style
		}
	}
}

// rimGlyph is the glyph the globe draws its edge with.
const rimGlyph = '•'

// fillable reports whether coloured-in ground may take a cell's place:
// empty ground, the globe's grid dots, the elevation layer's marks, city
// lights and the data layer's own fills. Fault lines and names stay as
// they are; borders stay and are coloured.
func fillable(r rune) bool {
	switch r {
	case 0, ' ', '·', '.', ':', '*', '░', '▒', '▓':
		return true
	}
	return relief.IsMark(r)
}

/**
 * heave - Moves the map as an earthquake's waves pass through it
 *
 * Where the ground is heaving, a cell takes what was drawn a few cells
 * to its side, in the breaking tone; where only the first faint wave is
 * passing, what is drawn takes the fainter tone and stays put. A blank
 * cell is never coloured: the wave is seen by what it moves.
 *
 * @param f - Frame being painted, the size of the picture
 * @param pic - The held picture; its places must be worked out already
 * @param now - The instant being painted
 */
func (p *Painter) heave(f *screen.Frame, pic *picture, now time.Time) {
	tremor := p.ruin.Tremor(now, 1/pic.view.globe.Radius)
	hard, faint := int(p.ruinTone)+int(ruin.ToneBreak), int(p.ruinTone)+int(ruin.ToneBroken)
	if tremor == nil || hard >= len(p.palette) || faint >= len(p.palette) {
		return
	}
	row := make([]screen.Cell, f.W)
	for y := 0; y < f.H; y++ {
		cells := f.Cells[y*f.W : (y+1)*f.W]
		copy(row, cells)
		for x := range cells {
			lat := pic.places[2*(y*f.W+x)]
			if lat != lat { // NaN: off the globe
				continue
			}
			level, shift := tremor(geo.UnitVector(float64(lat), float64(pic.places[2*(y*f.W+x)+1])))
			if level == ruin.Still {
				continue
			}
			c := row[x]
			if from := x - shift; shift != 0 && from >= 0 && from < f.W {
				c = row[from]
			}
			if c.R != 0 && c.R != ' ' {
				c.Style = p.palette[faint]
				if level == ruin.Heave {
					c.Style = p.palette[hard]
				}
			}
			cells[x] = c
		}
	}
}

// kmPerDegree is the length of a degree of the Earth's surface.
const kmPerDegree = 111.2

/**
 * placesOf - Lists the place every cell of a view shows
 *
 * @param cfg - The view
 * @param un - The view's unprojector
 * @returns []float32 - Latitude and longitude of each cell, row by row,
 *                      two numbers a cell; the latitude is NaN off the
 *                      globe and on its rim
 */
func placesOf(cfg globe.Config, un globe.Unprojector) []float32 {
	places := make([]float32, 2*cfg.Width*cfg.Height)
	nan := float32(math.NaN())
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			i := 2 * (y*cfg.Width + x)
			if lat, lon, edge, ok := un.At(x, y); ok && !edge {
				places[i], places[i+1] = float32(lat), float32(lon)
			} else {
				places[i] = nan
			}
		}
	}
	return places
}

/**
 * scorch - Draws the scars into the picture at rest
 *
 * Inside a scar the globe's lines turn to ash, ground the elevation
 * layer filled is bare again, and the places people lived are left as
 * rubble: some of it still smouldering where a bomb fell, none where the
 * ground only shook. This holds by day as well as by night; the lights
 * themselves were already put out by the day/night layer
 * (sky.DayNight.Outage).
 *
 * @param grid - The globe's glyphs, with the layers laid so far; rubble
 *               is written into it
 * @param tones - Tone per cell so far; nil = none yet
 * @param ground - What the elevation layer filled; nil = layer off
 * @param un - The view's unprojector
 * @param span - Degrees of ground a cell spans, for sampling the lights
 * @param burn - How far a place is ruined (0 = untouched), and whether
 *               by fire
 * @returns [][]uint8 - The tones, with the ash and embers added
 */
func (p *Painter) scorch(grid [][]rune, tones, ground [][]uint8, un globe.Unprojector, span float64, burn func(lat, lon float64) (out float64, fire bool)) [][]uint8 {
	if tones == nil {
		tones = make([][]uint8, len(grid))
		for y := range grid {
			tones[y] = make([]uint8, len(grid[y]))
		}
	}
	ash, ember := p.ruinTone+ruin.ToneAsh, p.ruinTone+ruin.ToneEmber
	for y, row := range grid {
		for x, glyph := range row {
			if glyph == '•' { // the rim stays a rim
				continue
			}
			lat, lon, edge, ok := un.At(x, y)
			if !ok || edge {
				continue
			}
			out, fire := burn(lat, lon)
			if out <= 0 {
				continue
			}
			// Ground the elevation layer filled is bare ground again where
			// it burnt: the scar shows as a hole in the terrain, with
			// whatever rubble belongs there.
			if relief.IsMark(glyph) && ground != nil && ground[y][x] != 0 {
				if out < 0.25 {
					continue
				}
				row[x], tones[y][x], glyph = ' ', 0, ' '
			}
			if glyph == '▪' || glyph == '·' {
				if out >= 0.25 {
					tones[y][x] = ash
				}
				continue
			}
			if glyph != ' ' || out < 0.5 {
				continue // a light that survived, or not hit hard enough
			}
			settled, cell := p.dayNight.Settled(lat, lon, span)
			if !settled {
				continue
			}
			switch chance := ruin.Chance(cell); {
			case fire && chance < 0.07*out:
				row[x], tones[y][x] = ':', ember
			case chance < 0.55:
				row[x], tones[y][x] = '.', ash
			}
		}
	}
	return tones
}

// How close the view must be before the faults inside the plates are
// drawn (there are thousands; from far out they would be a smear) and
// before those are named, in degrees of ground per screen column.
const (
	otherFaultsWithin = 0.9
	faultNamesWithin  = 0.3
)

/**
 * traceFaults - Works out the fault layer's cells for a view
 *
 * @param cfg - The view
 * @param variant - Which lines to show (faults.OnlyMain, ...; "" = all)
 * @param grid - The globe's glyphs: names go only over blank cells and
 *               the elevation layer's marks, and nothing goes on the rim
 * @returns []pin - The layer's cells, in the layer's tones
 */
func (p *Painter) traceFaults(cfg globe.Config, variant string, grid [][]rune) []pin {
	lat, lon := globe.CenterCoord(cfg)
	span := globe.DegreesPerCell(cfg)
	pr := globe.NewProjector(cfg)
	marks := p.faults.Trace(faults.View{
		W: cfg.Width, H: cfg.Height,
		Point:    pr.Point,
		Centre:   geo.UnitVector(lat, lon),
		Reach:    globe.VisibleCap(cfg) + 0.05,
		NoMajors: variant == faults.OnlyOthers,
		Others:   span <= otherFaultsWithin && variant != faults.OnlyMain,
		Names:    span <= faultNamesWithin,
	}, func(x, y int) bool { return grid[y][x] == ' ' || relief.IsMark(grid[y][x]) })

	pinned := make([]pin, 0, len(marks))
	for _, m := range marks {
		tone := int(p.faultTone) + int(m.Tone)
		if tone >= len(p.palette) || m.X < 0 || m.Y < 0 || m.X >= cfg.Width || m.Y >= cfg.Height {
			continue
		}
		// Lines keep to the Earth; a label may hang past its edge.
		if grid[m.Y][m.X] == '•' {
			continue
		}
		pinned = append(pinned, pin{int32(m.Y*cfg.Width + m.X), screen.Cell{R: m.Glyph, Style: p.palette[tone]}})
	}
	return pinned
}

// markGlyph is the glyph the globe draws borders with.
const markGlyph = '▪'

/**
 * outline - Finds the cells a place's outline falls on in a view
 *
 * It is the globe drawn with that one place and nothing else, so the
 * place is hidden here whenever the globe would hide it.
 *
 * @param cfg - The view
 * @param mark - The place
 * @returns []int32 - The cells, as indexes into a frame of the view's size
 */
func outline(cfg globe.Config, mark *geo.Feature) []int32 {
	cfg.ShowGrid, cfg.ShowOutline = false, false
	var cells []int32
	for y, row := range globe.Grid(cfg, []geo.Feature{*mark}) {
		for x, r := range row {
			if r != ' ' {
				cells = append(cells, int32(y*cfg.Width+x))
			}
		}
	}
	return cells
}

/**
 * build - Works out the picture at rest for a view and holds on to it
 *
 * In order: the globe's grid, the land's height, the day/night layer and
 * its lights, the scars, the marked place, the fault lines, the airports.
 *
 * @param v - The view to build for
 * @param now - Wall-clock time: which scars there are (the sun is placed
 *              by the view's own step)
 */
func (p *Painter) build(v view, now time.Time) {
	p.builds++
	grid := globe.Grid(v.globe, p.world, p.states)

	un := globe.NewUnprojector(v.globe)
	// A cell is one column wide but two tall; 1.4 is the side of the
	// square of equal area.
	span := globe.DegreesPerCell(v.globe) * 1.4

	var outage func(lat, lon float64) float64
	var burn func(lat, lon float64) (float64, bool)
	if p.ruin != nil {
		outage, burn = p.ruin.Outage(now), p.ruin.Burn(now)
	}
	if p.dayNight != nil {
		p.dayNight.Outage = outage
	}

	// The land's height goes down first, into the cells the globe left
	// blank. What follows treats it as ground: a city's light replaces the
	// mark under it, and the night darkens it like any other line.
	var ground [][]uint8
	if v.relief {
		ground = p.relief.Lay(grid, un.At, span) // writes its marks into grid
	}

	var field *sky.Field
	var tones [][]uint8
	if v.strength > 0 {
		sun := sky.SunAt(time.Unix(0, v.sunStep*int64(sunStep)))
		field = p.dayNight.Lay(grid, un.At, span, sun, v.strength) // writes light glyphs into grid
		tones = field.Tones
	}
	if ground != nil {
		if tones == nil {
			tones = make([][]uint8, len(grid))
			for y := range grid {
				tones[y] = make([]uint8, len(grid[y]))
			}
		}
		// In daylight a mark wears its height's colour; where the night
		// has already toned it, or a light has taken its place, it keeps
		// what it was given.
		for y, row := range ground {
			for x, t := range row {
				if t != 0 && tones[y][x] == 0 && relief.IsMark(grid[y][x]) {
					tones[y][x] = p.reliefTone + t - 1
				}
			}
		}
	}
	if burn != nil {
		tones = p.scorch(grid, tones, ground, un, span, burn)
	}

	// Reuse the previous picture's cells: the old picture is never needed
	// again once the view has moved on.
	var base *screen.Frame
	if p.held != nil {
		base = p.held.base
		base.Reset(v.globe.Width, v.globe.Height)
	} else {
		base = screen.NewFrame(p.styles, v.globe.Width, v.globe.Height)
	}

	// A marked place: everything else steps back, then its outline goes on
	// top — over lights too, so the outline is never broken. While it is
	// off screen (or still hidden at this zoom) nothing is dulled.
	var marked []int32
	if v.mark != nil {
		marked = outline(v.globe, v.mark)
	}
	if len(marked) > 0 {
		paintGrid(base, grid, tones, p.receded)
		for _, i := range marked {
			base.Cells[i] = screen.Cell{R: markGlyph, Style: p.markStyle}
		}
	} else {
		paintGrid(base, grid, tones, p.palette)
	}

	// The fault lines go over everything else at rest: they are what was
	// asked for.
	var pinned []pin
	if v.faults {
		pinned = p.traceFaults(v.globe, v.variant, grid)
		for _, pn := range pinned {
			base.Cells[pn.at] = pn.cell
		}
	}

	// The airports go over the fault lines: a mark is one cell, and a line
	// with one cell missing is still a line.
	var onScreen [3]int
	if v.airports {
		from := len(pinned)
		pinned, onScreen = p.traceAirports(v.globe, v.hubsOnly, grid, pinned)
		for _, pn := range pinned[from:] {
			base.Cells[pn.at] = pn.cell
		}
	}

	p.held = &picture{view: v, base: base, field: field, marked: marked, pinned: pinned, airports: onScreen}
}

/**
 * paintGrid - Turns the globe's rune grid and the layers' tones into cells
 *
 * Blanks are skipped (the frame is blank already). A cell without a
 * tone, or with one the palette does not hold, gets tone 0: the globe's
 * own colour.
 *
 * @param f - Blank frame to write into
 * @param grid - Glyph per cell
 * @param tones - Tone per cell; may be nil or smaller than the grid
 * @param palette - Style per tone
 */
func paintGrid(f *screen.Frame, grid [][]rune, tones [][]uint8, palette []screen.Style) {
	for y := 0; y < len(grid) && y < f.H; y++ {
		row := f.Cells[y*f.W : (y+1)*f.W]
		var rowTones []uint8
		if y < len(tones) {
			rowTones = tones[y]
		}
		for x, r := range grid[y] {
			if x >= f.W {
				break
			}
			if r == ' ' {
				continue
			}
			st := palette[0]
			if x < len(rowTones) && int(rowTones[x]) < len(palette) {
				st = palette[rowTones[x]]
			}
			row[x] = screen.Cell{R: r, Style: st}
		}
	}
}

// Builds reports how many times the picture at rest has been worked out.
// A frame that reuses the held picture does not count.
func (p *Painter) Builds() int { return p.builds }

// Lights reports how many lights the held picture shows and how many of
// them are animating.
func (p *Painter) Lights() (lit, twinkling int) {
	if p.held == nil || p.held.field == nil {
		return 0, 0
	}
	return p.held.field.Lit, p.held.field.Twinkling()
}
