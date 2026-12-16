package sys

import (
	"math"
	"testing"

	"github.com/jobrunner/geotiff"
	"github.com/mlange-42/ark-tools/app"
	"github.com/mlange-42/ark/ecs"
	"github.com/pwn-model/pwn/comp"
	"github.com/pwn-model/pwn/config"
	"github.com/pwn-model/pwn/res"
	"github.com/pwn-model/pwn/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	yaml "go.yaml.in/yaml/v3"
)

func TestInitFromTiff(t *testing.T) {
	app := app.New()

	s := InitFromTiff{
		Path:    "../testdata/test.tif",
		Band:    "pine",
		Compare: util.Equal,
		Value:   1,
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

func TestInitFromTiffTrees(t *testing.T) {
	app := app.New().Seed(1)

	s := InitFromTiff{
		Path:             "../testdata/test.tif",
		Band:             "pine",
		Compare:          util.Equal,
		Value:            1,
		DamagePrevalence: 0.4,
		BeetlePrevalence: 0.5,
	}
	s.Initialize(app.World)

	trees := ecs.GetResource[res.TreeGrid](app.World)

	total, damaged, colonized := 0, 0, 0
	damagedMap := ecs.NewMap1[comp.Damaged](app.World)
	colonizedMap := ecs.NewMap1[comp.Colonized](app.World)
	q := ecs.NewFilter1[comp.Position](app.World).Query()
	for q.Next() {
		pos := q.Get()
		e := q.Entity()
		assert.Equal(t, e, trees.Get(pos.X, pos.Y))

		total++
		if damagedMap.HasAll(e) {
			damaged++
		}
		if colonizedMap.HasAll(e) {
			colonized++
			assert.True(t, damagedMap.HasAll(e))
		}
	}

	assert.Equal(t, 755, total)
	assert.InDelta(t, 755*0.4, damaged, 755*0.4*0.25)
	assert.InDelta(t, 755*0.4*0.5, colonized, 755*0.4*0.5*0.25)

	// Grid row 0 is the southern edge.
	assert.False(t, trees.Get(0, 66).IsZero())
	assert.True(t, trees.Get(40, 66).IsZero())
	assert.True(t, trees.Get(0, 0).IsZero())
	assert.False(t, trees.Get(40, 0).IsZero())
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

func TestInitFromTiffIsSelected(t *testing.T) {
	path := "../testdata/test.tif"

	tests := []struct {
		name  string
		sys   InitFromTiff
		opts  []geotiff.Option
		count int
	}{
		{"pine", InitFromTiff{Path: path, Band: "pine", Compare: util.Equal, Value: 1}, nil, 755},
		{"genus", InitFromTiff{Path: path, Band: "genus", Compare: util.Equal, Value: 2}, nil, 755},
		// All cells with genus > 2, but not those with NaN.
		{"NaN", InitFromTiff{Path: path, Band: "genus", Compare: util.Greater, Value: 2}, nil, 226},
		// Overrides the nodata value, so that non-pine cells have no data.
		{"numeric nodata", InitFromTiff{Path: path, Band: "pine", Compare: util.LessOrEqual, Value: 1},
			[]geotiff.Option{geotiff.WithNoData(0)}, 755},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ds, err := geotiff.OpenFile(path, tt.opts...)
			require.NoError(t, err)
			defer func() { _ = ds.Close() }()
			raster, err := tt.sys.readBand(ds)
			require.NoError(t, err)

			count := 0
			for x := range raster.Width {
				for y := range raster.Height {
					if tt.sys.isSelected(ds, raster, x, y) {
						count++
					}
				}
			}
			assert.Equal(t, tt.count, count)

			if tt.sys.Band == "pine" {
				// Grid row 0 is the southern edge.
				assert.True(t, tt.sys.isSelected(ds, raster, 0, 66))
				assert.False(t, tt.sys.isSelected(ds, raster, 40, 66))
				assert.False(t, tt.sys.isSelected(ds, raster, 0, 0))
				assert.True(t, tt.sys.isSelected(ds, raster, 40, 0))
			}
		})
	}
}

func TestInitFromTiffConfig(t *testing.T) {
	var c config.SystemConfig
	err := yaml.Unmarshal([]byte("{type: InitFromTiff, path: a.tif, band: pine, compare: ge, value: 1, damage_prevalence: 0.1, beetle_prevalence: 0.2}"), &c)
	require.NoError(t, err)

	err = yaml.Unmarshal([]byte("{type: InitFromTiff, path: a.tif, band: pine, compare: foo, value: 1, damage_prevalence: 0.1, beetle_prevalence: 0.2}"), &c)
	assert.ErrorContains(t, err, `line 1: unknown comparison "foo"`)

	err = yaml.Unmarshal([]byte("{type: InitFromTiff, path: a.tif, band: pine, value: 1, damage_prevalence: 0.1, beetle_prevalence: 0.2}"), &c)
	assert.ErrorContains(t, err, "missing field(s) compare")
}
