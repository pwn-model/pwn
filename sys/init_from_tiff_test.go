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
		Path:  "../testdata/test.tif",
		AnyOf: []BandCriterion{{Band: "pine", Compare: util.Equal, Value: 1}},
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

func TestInitFromTiffNoCriteria(t *testing.T) {
	app := app.New()
	s := InitFromTiff{Path: "../testdata/test.tif"}
	assert.PanicsWithValue(t, "../testdata/test.tif: need at least one criterion in any_of", func() {
		s.Initialize(app.World)
	})
}

func TestInitFromTiffTrees(t *testing.T) {
	app := app.New().Seed(1)

	s := InitFromTiff{
		Path:             "../testdata/test.tif",
		AnyOf:            []BandCriterion{{Band: "pine", Compare: util.Equal, Value: 1}},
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
	s := InitFromTiff{Path: "../testdata/test.tif"}

	ds, err := geotiff.OpenFile(s.Path)
	require.NoError(t, err)
	defer func() { _ = ds.Close() }()

	pine, err := s.readBand(ds, "pine")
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
	genus, err := s.readBand(ds, "genus")
	require.NoError(t, err)
	assert.Equal(t, 6.0, genus.At(19, 66, 0))
	assert.True(t, math.IsNaN(genus.At(0, 66, 0)))

	_, err = s.readBand(ds, "oak")
	assert.EqualError(t, err,
		`../testdata/test.tif: no band "oak", available bands: ["canopy_cover" "forest" "genus" "pine" "loss_after"]`)
}

func TestInitFromTiffIsSelected(t *testing.T) {
	path := "../testdata/test.tif"

	pine := BandCriterion{Band: "pine", Compare: util.Equal, Value: 1}
	genusPine := BandCriterion{Band: "genus", Compare: util.Equal, Value: 2}
	genusOther := BandCriterion{Band: "genus", Compare: util.Greater, Value: 2}

	tests := []struct {
		name  string
		anyOf []BandCriterion
		opts  []geotiff.Option
		count int
	}{
		{"pine", []BandCriterion{pine}, nil, 755},
		{"genus", []BandCriterion{genusPine}, nil, 755},
		// All cells with genus > 2, but not those with NaN.
		{"NaN", []BandCriterion{genusOther}, nil, 226},
		// Overrides the nodata value, so that non-pine cells have no data.
		{"numeric nodata", []BandCriterion{{Band: "pine", Compare: util.LessOrEqual, Value: 1}},
			[]geotiff.Option{geotiff.WithNoData(0)}, 755},
		{"disjoint", []BandCriterion{pine, genusOther}, nil, 755 + 226},
		{"disjoint, reversed", []BandCriterion{genusOther, pine}, nil, 755 + 226},
		{"overlapping", []BandCriterion{pine, genusPine}, nil, 755},
		// Genus is NaN in non-forest cells, which must not exclude them.
		{"NaN in one band", []BandCriterion{genusPine, {Band: "forest", Compare: util.Equal, Value: 0}}, nil, 6206},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ds, err := geotiff.OpenFile(path, tt.opts...)
			require.NoError(t, err)
			defer func() { _ = ds.Close() }()
			s := InitFromTiff{Path: path, AnyOf: tt.anyOf}
			rasters, err := s.readBands(ds)
			require.NoError(t, err)

			count := 0
			for x := range ds.Width() {
				for y := range ds.Height() {
					if s.isSelected(ds, rasters, x, y) {
						count++
					}
				}
			}
			assert.Equal(t, tt.count, count)

			if len(tt.anyOf) == 1 && tt.anyOf[0].Band == "pine" {
				// Grid row 0 is the southern edge.
				assert.True(t, s.isSelected(ds, rasters, 0, 66))
				assert.False(t, s.isSelected(ds, rasters, 40, 66))
				assert.False(t, s.isSelected(ds, rasters, 0, 0))
				assert.True(t, s.isSelected(ds, rasters, 40, 0))
			}
		})
	}
}

func TestInitFromTiffConfig(t *testing.T) {
	parse := func(anyOf string) (config.SystemConfig, error) {
		var c config.SystemConfig
		err := yaml.Unmarshal([]byte("{type: InitFromTiff, path: a.tif, any_of: "+anyOf+
			", damage_prevalence: 0.1, beetle_prevalence: 0.2}"), &c)
		return c, err
	}

	c, err := parse("[{band: pine, compare: ge, value: 1}, {band: loss_after, compare: eq, value: 1}]")
	require.NoError(t, err)
	assert.Equal(t, []BandCriterion{
		{Band: "pine", Compare: util.GreaterOrEqual, Value: 1},
		{Band: "loss_after", Compare: util.Equal, Value: 1},
	}, c.System.(*InitFromTiff).AnyOf)

	_, err = parse("[{band: pine, compare: foo, value: 1}]")
	assert.ErrorContains(t, err, `line 1: unknown comparison "foo"`)

	_, err = parse("[{band: pine, value: 1}]")
	assert.ErrorContains(t, err, "missing field(s) compare")

	_, err = parse("[{band: pine, compare: eq, value: 1, foo: 1}]")
	assert.ErrorContains(t, err, "field foo not found")
}
