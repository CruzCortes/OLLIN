// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Embedded Resources
//
// Embeds static resources (title art, world map data, night lights) into the
// binary so OLLIN runs self-contained from any working directory.

package res

import _ "embed"

// Title is the wordmark shown on the splash screen: block letters and a
// byline. Drawn by internal/ui/splash.
//
//go:embed art/ascii/Title.txt
var Title string

// Countries is the normalized country layer (NDJSON), produced by cmd/geobuild
// from Natural Earth 110m admin-0. One geo.Feature per line.
//
//go:embed data/borders/countries.ndjson
var Countries []byte

// States is the normalized state/province layer (NDJSON), produced by
// cmd/geobuild from Natural Earth 10m admin-1. One geo.Feature per line.
//
//go:embed data/borders/states.ndjson
var States []byte

// Lights is the night-lights brightness grid (0.25 degrees per cell),
// produced by cmd/lightsbuild from NASA's Black Marble 2016 image. Read by
// internal/world/sky for the day/night cycle layer.
//
//go:embed data/sky/lights.bin
var Lights []byte

// LightsDetail is the same map four times finer (0.0625 degrees per cell,
// about 7 km), also produced by cmd/lightsbuild. It is what the day/night
// layer reads once you zoom in far enough for the coarse grid to show as
// blocks; without it the layer still works, only blockier up close.
//
//go:embed data/sky/lights_detail.bin
var LightsDetail []byte

// Depth is the ocean-depth grid (0.5 degrees per cell; 0 = land),
// produced by cmd/depthbuild from NOAA's ETOPO 2022 relief model. Read by
// internal/world/ocean for /destruction's tsunamis.
//
//go:embed data/ocean/depth.bin
var Depth []byte

// Faults is the fault map: plate boundaries (Bird's PB2002) and active
// faults (GEM Global Active Faults Database, CC BY-SA 4.0), produced by
// cmd/faultbuild. Read by internal/world/faults for /world=faults and for
// the line an earthquake breaks along.
//
//go:embed data/faults/faults.bin
var Faults []byte

// Elevation is the land-height grid (0.25 degrees per cell; 0 = sea),
// produced by cmd/depthbuild from NOAA's ETOPO 2022 relief model. Read by
// internal/world/relief for /world=elevation.
//
//go:embed data/relief/elevation.bin
var Elevation []byte

// Airports is the list of airports with scheduled airline flights,
// produced by cmd/airportbuild from the public-domain OurAirports list.
// Read by internal/world/aviation for /world=airports.
//
//go:embed data/aviation/airports.bin
var Airports []byte

// Terrain is the ground the focus view stands on: the whole world at two
// arc-minutes per cell, the United States at one, New York at three
// arc-seconds. Produced by cmd/terrainbuild from NOAA's ETOPO 2022 relief
// model and, for New York, the USGS one arc-second model. Read by
// internal/world/terrain for /focus.
//
//go:embed data/terrain/terrain.bin
var Terrain []byte
