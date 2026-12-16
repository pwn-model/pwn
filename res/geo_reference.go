package res

import "math"

// GeoReference resource. Converts between map coordinates and cells of the
// tree grid.
//
// Cell (0, 0) is the lower-left (south-western) cell of the grid, so x and y
// increase with the map coordinates.
//
// Only present if the landscape is geo-referenced, e.g. when it was read from
// a GeoTIFF.
type GeoReference struct {
	XLL      float64 // X coordinate of the grid's outer lower-left corner, in meters.
	YLL      float64 // Y coordinate of the grid's outer lower-left corner, in meters.
	CellSize int     // Cell size of the tree grid in meters.
}

// ToCell returns the cell that contains the given map coordinates.
//
// The returned cell is outside the grid if the coordinates are.
func (g *GeoReference) ToCell(x, y float64) (int, int) {
	cs := float64(g.CellSize)
	// Floor instead of truncating, so that coordinates just outside the
	// western and southern edges don't end up in cell 0.
	return int(math.Floor((x - g.XLL) / cs)), int(math.Floor((y - g.YLL) / cs))
}

// ToMap returns the map coordinates of the center of the given cell.
func (g *GeoReference) ToMap(x, y int) (float64, float64) {
	cs := float64(g.CellSize)
	return g.XLL + (float64(x)+0.5)*cs, g.YLL + (float64(y)+0.5)*cs
}
