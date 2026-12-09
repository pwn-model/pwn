package sys

import (
	"math/rand/v2"

	"github.com/mlange-42/ark-tools/resource"
	"github.com/mlange-42/ark/ecs"
	"github.com/pwn-model/pwn/comp"
	"github.com/pwn-model/pwn/config"
	"github.com/pwn-model/pwn/res"
)

func init() {
	config.Register[BeetleMovementRobinet]()
}

// BeetleMovementRobinet system.
type BeetleMovementRobinet struct {
	StepsPerTick            int     `yaml:"steps_per_tick"`
	DistancePerStepImmature float64 `yaml:"distance_per_step_immature"`
	DistancePerStepMature   float64 `yaml:"distance_per_step_mature"`
	DurationFeeding         int     `yaml:"duration_feeding"`
	RestingDays             int     `yaml:"resting_days"`
	InitialRestingDays      int     `yaml:"initial_resting_days"`

	timeRes ecs.Resource[res.Time]
	randRes ecs.Resource[resource.Rand]

	filter *ecs.Filter2[comp.BeetlePosition, comp.EmergenceTick]

	feedingInfected res.Grid[uint32]

	// toRemove is a reused buffer for beetles that left the world.
	toRemove []ecs.Entity

	distanceInCells    float64
	distanceImmInCells float64
	distanceSlope      float64
	width              int
	height             int
}

// Initialize the system.
func (s *BeetleMovementRobinet) Initialize(world *ecs.World) {
	s.timeRes = s.timeRes.New(world)
	s.randRes = s.randRes.New(world)

	s.filter = s.filter.New(world)

	ws := ecs.GetResource[res.WorldSize](world)
	s.width, s.height = ws.Width(), ws.Height()
	s.feedingInfected = res.NewGrid[uint32](ws.Width(), ws.Height(), ws.CellSize())

	ecs.AddResource(world, &res.FeedingInfectedBeetles{Grid: s.feedingInfected})

	s.distanceInCells = s.DistancePerStepMature / float64(ws.CellSize())
	s.distanceImmInCells = s.DistancePerStepImmature / float64(ws.CellSize())
	s.distanceSlope = (s.distanceInCells - s.distanceImmInCells) / (float64)(s.DurationFeeding*s.StepsPerTick)
}

// Update the system.
func (s *BeetleMovementRobinet) Update(world *ecs.World) {
	tick := s.timeRes.Get().Tick
	src := s.randRes.Get()
	rng := rand.New(src)

	s.feedingInfected.Fill(0)

	q := s.filter.Query()
	for q.NextTable() {
		entities := q.Entities()
		positions, emergenceTicks := q.GetColumns()
		for i := range entities {
			pos, et := positions[i], emergenceTicks[i]

			for step := range s.StepsPerTick {
				ageDays := (tick-et.TickOfEmergence)*s.StepsPerTick + step

				if ageDays < s.InitialRestingDays ||
					(ageDays-s.InitialRestingDays)%(s.RestingDays+1) != 0 {
					continue // rest day, no flight
				}
			}
		}
	}

	for _, e := range s.toRemove {
		world.RemoveEntity(e)
	}
	s.toRemove = s.toRemove[:0]
}

// Finalize the system.
func (s *BeetleMovementRobinet) Finalize(_ *ecs.World) {}

// feed counts a beetle feeding in cell (x, y).
func (s *BeetleMovementRobinet) feed(x, y int) {
	s.feedingInfected.Set(x, y, s.feedingInfected.Get(x, y)+1)
}
