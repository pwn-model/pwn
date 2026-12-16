package sys

import (
	"fmt"
	"math"

	"github.com/jobrunner/geotiff"
	"github.com/mlange-42/ark/ecs"
	"github.com/pwn-model/pwn/config"
	"github.com/pwn-model/pwn/res"
)

func init() {
	config.Register[InitFromTiff]()
}

// InitFromTiff system
type InitFromTiff struct {
	Path      string
	worldSize res.WorldSize
	geo       res.GeoReference
	trees     res.TreeGrid
}

// Initialize the system.
func (s *InitFromTiff) Initialize(world *ecs.World) {
	ds, err := geotiff.OpenFile(s.Path)
	if err != nil {
		panic(err)
	}
	defer ds.Close()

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

// Update the system.
func (s *InitFromTiff) Update(_ *ecs.World) {}

// Finalize the system.
func (s *InitFromTiff) Finalize(_ *ecs.World) {}
