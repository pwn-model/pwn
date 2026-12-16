package sys

import (
	"math"
	"testing"

	"github.com/jobrunner/geotiff"
	"github.com/mlange-42/ark-tools/app"
	"github.com/mlange-42/ark/ecs"
	"github.com/pwn-model/pwn/res"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitFromTiff(t *testing.T) {
	app := app.New()

	s := InitFromTiff{
		Path: "../testdata/test.tif",
		Band: "pine",
	}
	s.Initialize(app.World)

	ws := ecs.GetResource[res.WorldSize](app.World)
	trees := ecs.GetResource[res.TreeGrid](app.World)

	assert.Equal(t, 96, ws.Width())
	assert.Equal(t, 67, ws.Height())
	assert.Equal(t, 5, ws.CellSize())

	assert.Equal(t, ws.Width(), trees.Width())
	assert.Equal(t, ws.Height(), trees.Height())

	geo := ecs.GetResource[res.GeoReference](app.World)
	assert.Equal(t, res.GeoReference{XLL: 743100, YLL: 4460285, CellSize: 5}, *geo)
}

func TestInitFromTiffReadBand(t *testing.T) {
	s := InitFromTiff{Path: "../testdata/test.tif", Band: "pine"}

	ds, err := geotiff.OpenFile(s.Path)
	require.NoError(t, err)
	defer func() { _ = ds.Close() }()

	pine, err := s.readBand(ds)
	require.NoError(t, err)

	assert.Equal(t, 96, pine.Width)
	assert.Equal(t, 67, pine.Height)
	assert.Equal(t, 1, pine.Bands)

	count := 0
	for _, v := range pine.Float64s(0) {
		if v == 1 {
			count++
		}
	}
	assert.Equal(t, 755, count)

	// First row, i.e. the northern edge.
	assert.Equal(t, 1.0, pine.At(0, 0, 0))
	assert.Equal(t, 0.0, pine.At(40, 0, 0))
	// Last row, i.e. the southern edge.
	assert.Equal(t, 0.0, pine.At(0, 66, 0))
	assert.Equal(t, 1.0, pine.At(40, 66, 0))

	// A different band, with nodata values.
	s.Band = "genus"
	genus, err := s.readBand(ds)
	require.NoError(t, err)
	assert.Equal(t, 6.0, genus.At(19, 66, 0))
	assert.True(t, math.IsNaN(genus.At(0, 66, 0)))

	s.Band = "oak"
	_, err = s.readBand(ds)
	assert.EqualError(t, err,
		`../testdata/test.tif: no band "oak", available bands: ["canopy_cover" "forest" "genus" "pine" "loss_after"]`)
}
