# OLLIN — The Earth, in motion, in your terminal.
# Copyright (C) 2026 Cruz Cortes LLC
# SPDX-License-Identifier: AGPL-3.0-only
# Author: Gonzalo Cruz Cortes

BINARY := bin/ollin
PKG := ./cmd/ollin
NE := https://raw.githubusercontent.com/nvkelso/natural-earth-vector/master/geojson

.PHONY: build run listen tidy fmt vet clean geo geo-fetch geo-inspect lights lights-fetch depth depth-fetch terrain faults faults-fetch airports airports-fetch

build:
	go build -o $(BINARY) $(PKG)

# Re-download raw Natural Earth source data (gitignored).
geo-fetch:
	mkdir -p res/data/source
	curl -fsSL -o res/data/source/ne_10m_admin_1_states_provinces.geojson \
		$(NE)/ne_10m_admin_1_states_provinces.geojson

# Normalize raw GeoJSON -> res/data/borders/*.ndjson (bbox, centroid, area).
geo:
	go run ./cmd/geobuild

# Re-download NASA's Black Marble night-lights image (gitignored, public
# domain). To use a newer map, point this at it and re-run `make lights`.
BLACKMARBLE := https://assets.science.nasa.gov/content/dam/science/esd/eo/images/imagerecords/144000/144897/BlackMarble_2016_3km_gray.jpg
lights-fetch:
	mkdir -p res/data/source/blackmarble
	curl -fsSL -o res/data/source/blackmarble/BlackMarble_2016_3km_gray.jpg $(BLACKMARBLE)

# Shrink the night-lights image -> res/data/sky/lights.bin (0.25-degree grid)
# and res/data/sky/lights_detail.bin (0.0625-degree grid, for zooming in).
lights:
	go run ./cmd/lightsbuild

# Re-download NOAA's ETOPO 2022 global relief model, 60 arc-second ice
# surface (gitignored, 466 MB, CC0 1.0; cite doi:10.25921/fd45-gt74).
ETOPO := https://www.ngdc.noaa.gov/mgg/global/relief/ETOPO2022/data/60s/60s_surface_elev_gtif/ETOPO_2022_v1_60s_N90W180_surface.tif
depth-fetch:
	mkdir -p res/data/source/etopo
	curl -fsSL -o res/data/source/etopo/ETOPO_2022_v1_60s_N90W180_surface.tif $(ETOPO)

# Shrink the relief model -> res/data/ocean/depth.bin (0.5-degree grid of ocean
# depths, for /destruction's tsunamis) and res/data/relief/elevation.bin
# (0.25-degree grid of land heights, for /world=elevation).
depth:
	go run ./cmd/depthbuild

# Cut the ground /focus stands on out of the same relief model ->
# res/data/terrain/terrain.bin (the whole world; the United States at one
# arc-minute per cell, the rest at two). New York is cut finer from USGS
# files that are not kept: `make terrain USGS=<folder>` cuts it afresh,
# plain `make terrain` carries it over (see cmd/terrainbuild/fine.go).
terrain:
	go run ./cmd/terrainbuild $(if $(USGS),-usgs=$(USGS))

# Re-download the fault data (gitignored): plate boundaries from Peter
# Bird's PB2002 model, and the GEM Global Active Faults Database
# (CC BY-SA 4.0).
PB2002 := http://peterbird.name/oldFTP/PB2002/PB2002_steps.dat.txt
GEMGAF := https://raw.githubusercontent.com/GEMScienceTools/gem-global-active-faults/master/geojson/gem_active_faults_harmonized.geojson
faults-fetch:
	mkdir -p res/data/source/faults
	curl -fsSL -o res/data/source/faults/PB2002_steps.dat.txt $(PB2002)
	curl -fsSL -o res/data/source/faults/gem_active_faults_harmonized.geojson $(GEMGAF)

# Join and shrink them -> res/data/faults/faults.bin (for /world=faults and the
# lines earthquakes break along).
faults:
	go run ./cmd/faultbuild

# Re-download the OurAirports list of every airfield in the world
# (gitignored, 13 MB, public domain).
OURAIRPORTS := https://davidmegginson.github.io/ourairports-data/airports.csv
airports-fetch:
	mkdir -p res/data/source/airports
	curl -fsSL -o res/data/source/airports/airports.csv $(OURAIRPORTS)

# Keep the airports airlines fly to -> res/data/aviation/airports.bin (for
# /world=airports).
airports:
	go run ./cmd/airportbuild

# Quick look at the raw one-line GeoJSON without drowning in it.
geo-inspect:
	@echo "features: $$(jq '.features|length' res/data/borders/world-110m.geojson)"
	@jq -r '.features[].properties.NAME' res/data/borders/world-110m.geojson | sort | head -40

run: build
	./$(BINARY)

# Run OLLIN taking commands from outside (`bin/ollin send "/look"` from
# another terminal; see res/docs/commands/agent-commands.txt).
listen: build
	./$(BINARY) -listen

tidy:
	go mod tidy

fmt:
	gofmt -w .

vet:
	go vet ./...

clean:
	rm -rf bin
