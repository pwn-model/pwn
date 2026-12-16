package util

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	yaml "go.yaml.in/yaml/v3"
)

func TestComparisonCompare(t *testing.T) {
	tests := []struct {
		op                     Comparison
		smaller, equal, larger bool // Result for a smaller than, equal to and larger than b.
	}{
		{Equal, false, true, false},
		{Less, true, false, false},
		{LessOrEqual, true, true, false},
		{Greater, false, false, true},
		{GreaterOrEqual, false, true, true},
	}
	for _, tt := range tests {
		t.Run(string(tt.op), func(t *testing.T) {
			assert.Equal(t, tt.smaller, tt.op.Compare(1, 2))
			assert.Equal(t, tt.equal, tt.op.Compare(2, 2))
			assert.Equal(t, tt.larger, tt.op.Compare(3, 2))
			assert.False(t, tt.op.Compare(math.NaN(), 2))
		})
	}

	assert.Panics(t, func() { Comparison("").Compare(1, 2) })
}

func TestComparisonUnmarshalYAML(t *testing.T) {
	var ops []Comparison
	require.NoError(t, yaml.Unmarshal([]byte("[eq, lt, le, gt, ge]"), &ops))
	assert.Equal(t, []Comparison{Equal, Less, LessOrEqual, Greater, GreaterOrEqual}, ops)

	err := yaml.Unmarshal([]byte("- eq\n- ne\n"), &ops)
	assert.ErrorContains(t, err, `line 2: unknown comparison "ne"`)
}
