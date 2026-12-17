package sys

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/jobrunner/geotiff"
	"github.com/mlange-42/ark-tools/resource"
	"github.com/mlange-42/ark/ecs"
	"github.com/pwn-model/pwn/comp"
	"github.com/pwn-model/pwn/config"
	"github.com/pwn-model/pwn/res"
	"github.com/pwn-model/pwn/util"
)

// maxTiffBytes is the memory limit for reading a TIFF band.
//
// Sufficient for landscapes of 100x100 km with 5 m cells (400 million cells)
// of up to 8 bytes each. The library's default is 512 MiB.
const maxTiffBytes = 4 << 30

func init() {
	config.Register[InitFromTiff]()
}

// BandCriterion is a criterion for selecting cells by the value of a TIFF band.
//
// It is fulfilled where "<band value> <Compare> <Value>" is true, e.g.
// "canopy_cover gt 0.5". It is never fulfilled in cells where the band has no
// data.
type BandCriterion struct {
	Band    string          `yaml:"band"`    // Name (GDAL description) of the band.
	Compare util.Comparison `yaml:"compare"` // Operator for comparing band values to Value.
	Value   float64         `yaml:"value"`   // Value to compare band values to.
}

// InitFromTiff system initializes the world size, the tree grid and the trees
// from one or more bands of a GeoTIFF file.
//
// A tree is created in each cell that fulfills at least one of the criteria in
// AnyOf. Damage and beetle colonization of trees are initialized like in
// [InitTrees].
type InitFromTiff struct {
	Path             string          `yaml:"path"`              // Path to the GeoTIFF file.
	AnyOf            []BandCriterion `yaml:"any_of"`            // Criteria for cells with trees, at least one.
	DamagePrevalence float64         `yaml:"damage_prevalence"` // Probability of a tree to be damaged.
	BeetlePrevalence float64         `yaml:"beetle_prevalence"` // Probability of a damaged tree to be colonized.

	worldSize res.WorldSize
	geo       res.GeoReference
	trees     res.TreeGrid
}

// Initialize the system.
func (s *InitFromTiff) Initialize(world *ecs.World) {
	if len(s.AnyOf) == 0 {
		panic(fmt.Sprintf("%s: need at least one criterion in any_of", s.Path))
	}

	// TODO: For systematic experiments with multiple model runs from a single
	// startup, read and process the TIFF data only once, and re-use it when
	// initializing the individual runs.
	ds, err := geotiff.OpenFile(s.Path, geotiff.WithMaxOperationBytes(maxTiffBytes))
	if err != nil {
		panic(err)
	}
	defer func() { _ = ds.Close() }()

	s.initResources(world, ds)

	rasters, err := s.readBands(ds)
	if err != nil {
		panic(err)
	}

	s.initTrees(world, ds, rasters)
}

func (s *InitFromTiff) initResources(world *ecs.World, ds *geotiff.Dataset) {
	proj, err := ds.Projection()
	if err != nil {
		panic(err)
	}
	if proj.IsGeographic() {
		panic(fmt.Sprintf("%s: CRS is in degrees, need a projected CRS in metres", s.Path))
	}
	dx, dy, err := ds.Resolution()
	if err != nil {
		panic(err)
	}
	cellSize := int(math.Round(dx))
	if cellSize <= 0 || math.Abs(dx-float64(cellSize)) > 1e-6 || math.Abs(dy-dx) > 1e-6 {
		panic(fmt.Sprintf("%s: need square cells with a whole-metre size, got %g x %g", s.Path, dx, dy))
	}

	bounds, err := ds.Bounds()
	if err != nil {
		panic(err)
	}

	s.worldSize = res.NewWorldSize(ds.Width()*cellSize, ds.Height()*cellSize, cellSize)
	ecs.AddResource(world, &s.worldSize)

	s.geo = res.GeoReference{XLL: bounds.MinX, YLL: bounds.MinY, CellSize: cellSize}
	ecs.AddResource(world, &s.geo)

	s.trees = res.TreeGrid{
		Grid: res.NewGrid[ecs.Entity](s.worldSize.Width(), s.worldSize.Height(), s.worldSize.CellSize()),
	}
	ecs.AddResource(world, &s.trees)
}

// initTrees creates trees in all selected cells.
func (s *InitFromTiff) initTrees(world *ecs.World, ds *geotiff.Dataset, rasters []*geotiff.Raster) {
	rand := rand.New(ecs.GetResource[resource.Rand](world))

	builderDefault := ecs.NewMap1[comp.Position](world)
	builderDamaged := ecs.NewMap2[comp.Position, comp.Damaged](world)
	builderColonized := ecs.NewMap3[comp.Position, comp.Damaged, comp.Colonized](world)

	// Not pre-allocated for all cells, as landscapes can be large but sparse.
	var cells, damaged, colonized []comp.Position

	// Row by row, as the raster is stored that way.
	for y := range s.trees.Height() {
		for x := range s.trees.Width() {
			if !s.isSelected(ds, rasters, x, y) {
				continue
			}
			r := rand.Float64()
			if r < s.DamagePrevalence {
				if r < s.DamagePrevalence*s.BeetlePrevalence {
					colonized = append(colonized, comp.Position{X: x, Y: y})
				} else {
					damaged = append(damaged, comp.Position{X: x, Y: y})
				}
			} else {
				cells = append(cells, comp.Position{X: x, Y: y})
			}
		}
	}

	cnt := 0
	builderDefault.NewBatchFn(len(cells), func(e ecs.Entity, p *comp.Position) {
		*p = cells[cnt]
		s.trees.Set(p.X, p.Y, e)
		cnt++
	})

	cnt = 0
	builderDamaged.NewBatchFn(len(damaged), func(e ecs.Entity, p *comp.Position, _ *comp.Damaged) {
		*p = damaged[cnt]
		s.trees.Set(p.X, p.Y, e)
		cnt++
	})

	cnt = 0
	builderColonized.NewBatchFn(len(colonized), func(e ecs.Entity, p *comp.Position, _ *comp.Damaged, _ *comp.Colonized) {
		*p = colonized[cnt]
		s.trees.Set(p.X, p.Y, e)
		cnt++
	})
}

// readBands reads the band of each criterion, see readBand.
func (s *InitFromTiff) readBands(ds *geotiff.Dataset) ([]*geotiff.Raster, error) {
	rasters := make([]*geotiff.Raster, len(s.AnyOf))
	for i, c := range s.AnyOf {
		raster, err := s.readBand(ds, c.Band)
		if err != nil {
			return nil, err
		}
		rasters[i] = raster
	}
	return rasters, nil
}

// readBand reads the band with the given name.
//
// The returned raster contains only that band, at band index 0. Values are as
// in the file, incl. nodata values (e.g. NaN), and row 0 is the northern edge.
func (s *InitFromTiff) readBand(ds *geotiff.Dataset, name string) (*geotiff.Raster, error) {
	band, err := findBand(ds, name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.Path, err)
	}
	raster, err := ds.ReadWindow(context.Background(),
		geotiff.Window{Width: ds.Width(), Height: ds.Height()},
		geotiff.Bands(band))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.Path, err)
	}
	return raster, nil
}

// isSelected reports whether the grid cell (x, y) fulfills any criterion. The
// rasters must be as returned by readBands.
func (s *InitFromTiff) isSelected(ds *geotiff.Dataset, rasters []*geotiff.Raster, x, y int) bool {
	for i := range s.AnyOf {
		if s.AnyOf[i].isFulfilled(ds, rasters[i], x, y) {
			return true
		}
	}
	return false
}

// isFulfilled reports whether the grid cell (x, y) has data and fulfills the
// criterion. The raster must be as returned by readBand.
func (c *BandCriterion) isFulfilled(ds *geotiff.Dataset, raster *geotiff.Raster, x, y int) bool {
	// Row 0 is the northern edge in the TIFF, but the southern edge in the grid.
	row := raster.Height - 1 - y
	if raster.Mask != nil && raster.Mask[row*raster.Width+x] == 0 {
		return false
	}
	return !ds.NoDataAt(raster, x, row) && c.Compare.Compare(raster.At(x, row, 0), c.Value)
}

// findBand returns the zero-based index of the band with the given name.
func findBand(ds *geotiff.Dataset, name string) (int, error) {
	names := make([]string, ds.BandCount())
	for i := range names {
		names[i] = ds.Band(i).Description
		if names[i] == name {
			return i, nil
		}
	}
	return 0, fmt.Errorf("no band %q, available bands: %q", name, names)
}

// Update the system.
func (s *InitFromTiff) Update(_ *ecs.World) {}

// Finalize the system.
func (s *InitFromTiff) Finalize(_ *ecs.World) {}
