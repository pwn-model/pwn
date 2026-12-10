package sys

import (
	"math"
	"math/rand/v2"

	"github.com/mlange-42/ark-tools/resource"
	"github.com/mlange-42/ark/ecs"
	"github.com/pwn-model/pwn/comp"
	"github.com/pwn-model/pwn/config"
	"github.com/pwn-model/pwn/res"
	"github.com/pwn-model/pwn/util"
)

func init() {
	config.Register[BeetleMovementRobinet]()
}

// BeetleMovementRobinet system.
//
// Port of the dispersal model of Monochamus galloprovincialis by C. Robinet
// (INRA Orléans, 2018; see robinet_model.R and robinet_model.md): an
// uncorrelated random walk with daily steps, independent of trees.
//
// Each movement step is one day. Beetles rest for InitialRestingDays after
// emergence, and for RestingDays after each day on which flight is possible.
// As in the original, this rest schedule depends on age only, not on whether
// a beetle actually flew. On flight days, a beetle flies with a probability
// depending on its maturation status, an exponentially distributed distance
// in a uniformly random direction. Beetles leaving the world die.
//
// Each day, a beetle is in feeding mode during the maturation feeding period
// (DurationFeeding), and with FeedingProbability after it, else in egg
// laying mode. As in BeetleMovement, it is counted in FeedingInfectedBeetles
// if the cell it is in at the end of the day holds healthy trees (feeding
// mode) or damaged trees (egg laying mode), according to the presence grids
// of the tree attraction resources.
//
// Defaults of the original R code (function disp in robinet_model.R),
// translated to this system's parameters:
//
//	steps_per_tick:              7     # Daily steps in weekly ticks; implied by the daily time step.
//	distance_per_step_immature:  1340  # 0.67 * alpha, at emergence.
//	distance_per_step_mature:    2000  # alpha.
//	flight_probability_immature: 0.45  # pfimmat.
//	flight_probability_mature:   0.61  # pfmat.
//	duration_feeding:            3     # Maturation at age 20 days, rounded to whole weeks (21 days).
//	resting_days:                1     # repos.
//	initial_resting_days:        12    # reposini.
//
// The original increases the immature mean distance by 0.016 * alpha
// (32 m) per day, reaching 0.99 * alpha on the last immature day rather
// than alpha at maturation, as here. FeedingProbability has no counterpart
// in the original, which does not model feeding or egg laying. The
// original's adult longevity (agemax, 120 days) is not a parameter of this
// system (see BeetleEmergence).
type BeetleMovementRobinet struct {
	StepsPerTick int `yaml:"steps_per_tick"` // Movement steps (days) per tick.
	// Mean flight distance, in meters, of beetles at emergence. Increases
	// linearly with age to DistancePerStepMature at the end of maturation
	// feeding.
	DistancePerStepImmature float64 `yaml:"distance_per_step_immature"`
	// Mean flight distance, in meters, of mature beetles.
	DistancePerStepMature     float64 `yaml:"distance_per_step_mature"`
	FlightProbabilityImmature float64 `yaml:"flight_probability_immature"` // Per flight day.
	FlightProbabilityMature   float64 `yaml:"flight_probability_mature"`   // Per flight day.
	DurationFeeding           int     `yaml:"duration_feeding"`            // Maturation feeding period, in ticks.
	// FeedingProbability is the probability that a beetle past
	// DurationFeeding feeds on a given day.
	FeedingProbability float64 `yaml:"feeding_probability"`
	RestingDays        int     `yaml:"resting_days"`         // Rest days after each flight day.
	InitialRestingDays int     `yaml:"initial_resting_days"` // Rest days after emergence.

	timeRes ecs.Resource[res.Time]
	randRes ecs.Resource[resource.Rand]

	healthyFieldRes ecs.Resource[res.HealthyTreeAttraction]
	damagedFieldRes ecs.Resource[res.DamagedTreeAttraction]

	filter *ecs.Filter2[comp.BeetlePosition, comp.EmergenceTick]

	feedingInfected res.Grid[uint32]

	// toRemove is a reused buffer for beetles that left the world.
	toRemove []ecs.Entity

	distanceInCells    float64
	distanceImmInCells float64
	distanceSlope      float64 // Increase of the immature mean flight distance per day, in cells.
	feedingDays        int     // Maturation feeding period, in days.
}

// Initialize the system.
func (s *BeetleMovementRobinet) Initialize(world *ecs.World) {
	s.timeRes = s.timeRes.New(world)
	s.randRes = s.randRes.New(world)
	s.healthyFieldRes = s.healthyFieldRes.New(world)
	s.damagedFieldRes = s.damagedFieldRes.New(world)

	s.filter = s.filter.New(world)

	ws := ecs.GetResource[res.WorldSize](world)
	s.feedingInfected = res.NewGrid[uint32](ws.Width(), ws.Height(), ws.CellSize())

	ecs.AddResource(world, &res.FeedingInfectedBeetles{Grid: s.feedingInfected})

	s.feedingDays = s.DurationFeeding * s.StepsPerTick
	s.distanceInCells = s.DistancePerStepMature / float64(ws.CellSize())
	s.distanceImmInCells = s.DistancePerStepImmature / float64(ws.CellSize())
	s.distanceSlope = (s.distanceInCells - s.distanceImmInCells) / float64(s.feedingDays)
}

// Update the system.
func (s *BeetleMovementRobinet) Update(world *ecs.World) {
	tick := s.timeRes.Get().Tick
	src := s.randRes.Get()
	rng := rand.New(src)

	healthy := s.healthyFieldRes.Get().Presence
	damaged := s.damagedFieldRes.Get().Presence

	s.feedingInfected.Fill(0)

	q := s.filter.Query()
	for q.NextTable() {
		entities := q.Entities()
		positions, emergenceTicks := q.GetColumns()
		for i := range entities {
			pos := &positions[i]
			ageAtTickStart := (tick - emergenceTicks[i].TickOfEmergence) * s.StepsPerTick

			for step := range s.StepsPerTick {
				age := ageAtTickStart + step // In days. 0 on the day of emergence.
				immature := age < s.feedingDays

				if s.isFlightDay(age) {
					prob, meanDist := s.FlightProbabilityMature, s.distanceInCells
					if immature {
						prob = s.FlightProbabilityImmature
						meanDist = s.distanceImmInCells + s.distanceSlope*float64(age)
					}
					if rng.Float64() < prob {
						dist := util.ExpFloat64(src) * meanDist
						dx, dy := util.RandomDirection(rng)
						pos.X += int(math.Round(dx * dist))
						pos.Y += int(math.Round(dy * dist))
						if !s.feedingInfected.Contains(pos.X, pos.Y) {
							// The beetle left the world and dies.
							s.toRemove = append(s.toRemove, entities[i])
							break
						}
					}
				}

				presence := &damaged
				if immature || rng.Float64() < s.FeedingProbability {
					presence = &healthy
				}
				if presence.Get(pos.X, pos.Y) {
					s.feed(pos.X, pos.Y)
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

// isFlightDay returns whether beetles of the given age, in days, can fly:
// after the initial rest, every (RestingDays+1)-th day.
func (s *BeetleMovementRobinet) isFlightDay(age int) bool {
	return age >= s.InitialRestingDays && (age-s.InitialRestingDays)%(s.RestingDays+1) == 0
}

// feed counts a beetle feeding in cell (x, y).
func (s *BeetleMovementRobinet) feed(x, y int) {
	s.feedingInfected.Set(x, y, s.feedingInfected.Get(x, y)+1)
}
