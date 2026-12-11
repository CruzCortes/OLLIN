# Data licenses

OLLIN's code is licensed under AGPL-3.0 (see [LICENSE](LICENSE)). The data
sets below come from other organizations and stay under their own licenses.

The "Status" column says whether the terms have been checked against the
source. Every row must read "Confirmed" before a data set ships in a release.
Terms were last checked on 2026-12-11.

| Source | Used for | Built files | License | Status |
|---|---|---|---|---|
| [GEM Global Active Faults](https://github.com/GEMScienceTools/gem-global-active-faults) | Active faults | `faults.bin` | CC BY-SA 4.0 | Confirmed |
| [Natural Earth](https://www.naturalearthdata.com/about/terms-of-use/) | Borders of countries and states | `world-110m.geojson`, `countries.ndjson`, `states.ndjson` | Public domain | Confirmed |
| [OurAirports](https://ourairports.com/data/) | Airports | `airports.bin` | Public domain | Confirmed |
| [USGS 3DEP](https://www.usgs.gov/3d-elevation-program) | Ground heights for New York | `terrain.bin` | US government work, not subject to copyright in the United States | Confirmed |
| [NASA Black Marble 2016](https://science.nasa.gov/earth/earth-observatory/night-light-maps-open-up-new-applications-90008) | Night lights | `lights.bin`, `lights_detail.bin` | US government work, not subject to copyright in the United States | Confirmed |
| [NOAA ETOPO 2022](https://www.ncei.noaa.gov/products/etopo-global-relief-model) | Ground heights, sea depth and land elevation | `terrain.bin`, `depth.bin`, `elevation.bin` | Terms for the 2022 version not yet found | To confirm |
| Bird's plate boundary model (PB2002) | Plate boundaries | `faults.bin` | Unknown | To check before launch |

`faults.bin` mixes GEM and PB2002 data in one file. It stays out of the repo
and out of releases until the PB2002 terms are known, or until it is rebuilt
without PB2002.

## Required credits and citations

### GEM Global Active Faults

License: CC BY-SA 4.0. The fault data stays under CC BY-SA 4.0, not AGPL,
including any modified version of it that OLLIN distributes.

OLLIN's fault file is a reduced, re-encoded version of this data.

Citation: Styron, R., and Pagani, M. (2020). The GEM Global Active Faults
Database. *Earthquake Spectra*, 36(1_suppl), 160–180.
doi:10.1177/8755293020944182

### Natural Earth

Made with Natural Earth. Free vector and raster map data at
naturalearthdata.com.

OLLIN uses only the borders and states layers.

### OurAirports

Airport data from OurAirports (ourairports.com).

### USGS elevation

Product: USGS 3D Elevation Program (3DEP) one arc-second model, tiles
n41w074 and n41w075.

Credit: U.S. Geological Survey.

### NASA Black Marble

NASA Earth Observatory images by Joshua Stevens, using Suomi NPP VIIRS data
from Miguel Román, NASA GSFC.

NASA is the source of this data. NASA does not endorse OLLIN, and OLLIN does
not use the NASA logo.

### NOAA ETOPO

Citation: NOAA National Centers for Environmental Information. 2022: ETOPO
2022 15 Arc-Second Global Relief Model. NOAA National Centers for
Environmental Information. DOI: 10.25921/fd45-gt74. Accessed [date].

The use terms for the 2022 version have not been confirmed.

### Bird's plate boundary model

Bird, P. (2003). An updated digital model of plate boundaries. *Geochemistry,
Geophysics, Geosystems*, 4(3), 1027. doi:10.1029/2001GC000252

The redistribution terms for this data set have not been checked. Do not ship
it until they are.
