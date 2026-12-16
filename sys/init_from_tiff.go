package sys

import (
	"context"
	"fmt"
	"math"

	"github.com/jobrunner/geotiff"
	"github.com/mlange-42/ark/ecs"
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

// InitFromTiff system
//
// Cells are selected if "<band value> <Compare> <Value>" is true, e.g.
// "canopy_cover gt 0.5". Cells without data are never selected.
type InitFromTiff struct {
	Path    string          // Path to the GeoTIFF file.
	Band    string          // Name (GDAL description) of the band to read.
	Compare util.Comparison // Operator for comparing band values to Value.
	Value   float64         // Value to compare band values to.

	worldSize res.WorldSize
	geo       res.GeoReference
	trees     res.TreeGrid
}

// Initialize the system.
func (s *InitFromTiff) Initialize(world *ecs.World) {
	ds, err := geotiff.OpenFile(s.Path, geotiff.WithMaxOperationBytes(maxTiffBytes))
	if err != nil {
		panic(err)
	}
	defer func() { _ = ds.Close() }()

	s.initResources(world, ds)

	raster, err := s.readBand(ds)
	if err != nil {
		panic(err)
	}

	width, height := s.worldSize.Width(), s.worldSize.Height()
	for x := range width {
		for y := range height {
			// TODO: create trees in selected cells.
			_ = s.isSelected(ds, raster, x, y)
		}
	}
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

// readBand reads the selected band.
//
// The returned raster contains only that band, at band index 0. Values are as
// in the file, incl. nodata values (e.g. NaN), and row 0 is the northern edge.
func (s *InitFromTiff) readBand(ds *geotiff.Dataset) (*geotiff.Raster, error) {
	band, err := findBand(ds, s.Band)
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

// isSelected reports whether the grid cell (x, y) has data and fulfills the
// criterion. The raster must be as returned by readBand.
func (s *InitFromTiff) isSelected(ds *geotiff.Dataset, raster *geotiff.Raster, x, y int) bool {
	// Row 0 is the northern edge in the TIFF, but the southern edge in the grid.
	row := raster.Height - 1 - y
	if raster.Mask != nil && raster.Mask[row*raster.Width+x] == 0 {
		return false
	}
	return !ds.NoDataAt(raster, x, row) && s.Compare.Compare(raster.At(x, row, 0), s.Value)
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
