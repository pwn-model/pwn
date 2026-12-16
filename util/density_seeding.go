package util

import (
	"math"

	"github.com/pwn-model/pwn/res"
)

// DensitySeeding scales the seeds of attraction sources by their local
// density: each source cell's seed is set to its local occupancy fraction
// (the number of source cells within densityRadius, divided by the number
// of cells that fit in that radius -- so always in (0, 1]) raised to
// densityWeight. Used by TreeAttraction; see its docs for the meaning of
// DensityRadius and DensityWeight.
type DensitySeeding struct {
	densityWeight float64

	// radiusCells is densityRadius expressed in grid cells. Left at 0 when
	// densityWeight is 0.
	radiusCells int

	// maxCount is the number of cells in a full (2*radiusCells+1) square
	// window, i.e. the largest LocalCount can ever be. Dividing by it turns
	// a raw neighbour count into an occupancy fraction in (0, 1]. Left at 0
	// when densityWeight is 0.
	maxCount float64

	// sat is a reused (width+1)*(height+1) summed-area-table buffer for
	// counting each source's local density, laid out the same row-major way
	// as res.Grid, with an extra leading zero row/column. Left
	// unallocated when densityWeight is 0, since SeedDensity never touches
	// it then.
	sat []float64
}

// NewDensitySeeding creates a DensitySeeding for a world of size ws.
//
// At densityWeight 0, occupancy^0 is 1 regardless of local density, so
// densityRadius is never consulted: it is not required to be valid, and
// the buffer that only the density count needs is not allocated.
func NewDensitySeeding(densityWeight float64, densityRadius int, ws *res.WorldSize) DensitySeeding {
	if densityWeight == 0 {
		return DensitySeeding{densityWeight: densityWeight}
	}
	if densityRadius%ws.CellSize() != 0 {
		panic("DensityRadius of the dispersal submodel must be a multiple of the world's base cell size.")
	}
	radiusCells := densityRadius / ws.CellSize()
	return DensitySeeding{
		densityWeight: densityWeight,
		radiusCells:   radiusCells,
		maxCount:      float64((2*radiusCells + 1) * (2*radiusCells + 1)),
		sat:           make([]float64, (ws.Width()+1)*(ws.Height()+1)),
	}
}

// RadiusCells returns densityRadius expressed in grid cells, 0 when
// densityWeight is 0.
func (d *DensitySeeding) RadiusCells() int { return d.radiusCells }

// MaxCount returns the number of cells in a full (2*RadiusCells+1) square
// window, by which local counts are divided to get occupancy fractions. 0
// when densityWeight is 0.
func (d *DensitySeeding) MaxCount() float64 { return d.maxCount }

// SeedDensity sets the seed of every source cell (marked in presence) in
// seeds to its local occupancy fraction raised to densityWeight. Leaves
// seeds untouched at densityWeight 0, where every seed is final at 1
// already (occupancy^0 is 1 for any occupancy).
//
// Computes a summed-area table of presence (counting each occupied cell as
// 1) into d.sat, so that LocalCount can answer a windowed count in O(1)
// instead of O(radius^2) per source, and sets the seed of every source
// from it. Both happen in the same pass over the grid: a source's
// LocalCount only needs the table up to row y+radiusCells+1, so the
// sources of each row are seeded as soon as that table row is complete,
// lagging radiusCells+1 rows behind, plus all remaining rows once the last
// table row is done.
func (d *DensitySeeding) SeedDensity(presence *res.Grid[bool], seeds *res.Grid[float64]) {
	if d.densityWeight == 0 {
		return
	}

	w, h := presence.Width(), presence.Height()
	stride := w + 1
	idx := func(x, y int) int { return y*stride + x }

	sat := d.sat
	for x := 0; x <= w; x++ {
		sat[idx(x, 0)] = 0
	}
	for y := 0; y <= h; y++ {
		sat[idx(0, y)] = 0
	}

	r := d.radiusCells
	next := 0 // next grid row to seed
	for y := 1; y <= h; y++ {
		for x := 1; x <= w; x++ {
			var v float64
			if presence.Get(x-1, y-1) {
				v = 1
			}
			sat[idx(x, y)] = v + sat[idx(x, y-1)] + sat[idx(x-1, y)] - sat[idx(x-1, y-1)]
		}

		last := y - 1 - r
		if y == h {
			last = h - 1
		}
		for ; next <= last; next++ {
			for x := range w {
				if presence.Get(x, next) {
					occupancy := d.LocalCount(presence, x, next) / d.maxCount
					seeds.Set(x, next, math.Pow(occupancy, d.densityWeight))
				}
			}
		}
	}
}

// LocalCount returns the number of source cells within densityRadius of
// (x, y), inclusive of (x, y) itself (so the result is always >= 1 when
// called on an actual source cell), via the summed-area table built by
// SeedDensity.
func (d *DensitySeeding) LocalCount(presence *res.Grid[bool], x, y int) float64 {
	w, h := presence.Width(), presence.Height()
	stride := w + 1
	idx := func(xx, yy int) int { return yy*stride + xx }

	r := d.radiusCells
	x1, x2 := max(x-r, 0), min(x+r, w-1)
	y1, y2 := max(y-r, 0), min(y+r, h-1)

	sat := d.sat
	return sat[idx(x2+1, y2+1)] - sat[idx(x1, y2+1)] - sat[idx(x2+1, y1)] + sat[idx(x1, y1)]
}
