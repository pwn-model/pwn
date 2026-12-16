package sys

import (
	"testing"

	"github.com/mlange-42/ark-tools/app"
	"github.com/mlange-42/ark/ecs"
	"github.com/pwn-model/pwn/res"
	"github.com/stretchr/testify/assert"
)

func TestInitFromTiff(t *testing.T) {
	app := app.New()

	s := InitFromTiff{
		Path: "../testdata/test.tif",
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
