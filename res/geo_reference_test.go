package res

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGeoReferenceToCell(t *testing.T) {
	g := GeoReference{XLL: 1000, YLL: 2000, CellSize: 5}

	tests := []struct {
		name         string
		x, y         float64
		cellX, cellY int
	}{
		{"lower-left corner", 1000, 2000, 0, 0},
		{"inside first cell", 1004.9, 2004.9, 0, 0},
		{"cell boundary", 1005, 2010, 1, 2},
		{"just outside west and south", 999.9, 1999.9, -1, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := g.ToCell(tt.x, tt.y)
			assert.Equal(t, tt.cellX, x)
			assert.Equal(t, tt.cellY, y)
		})
	}
}

func TestGeoReferenceToMap(t *testing.T) {
	g := GeoReference{XLL: 1000, YLL: 2000, CellSize: 5}

	x, y := g.ToMap(0, 0)
	assert.Equal(t, 1002.5, x)
	assert.Equal(t, 2002.5, y)

	cx, cy := g.ToCell(g.ToMap(7, 11))
	assert.Equal(t, 7, cx)
	assert.Equal(t, 11, cy)
}
