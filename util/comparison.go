package util

import (
	"fmt"

	yaml "go.yaml.in/yaml/v3"
)

// Comparison is a comparison operator, for use as a config parameter.
type Comparison string

// Comparison operators, named as in config files.
//
// There is intentionally no "not equal", as it would be true for NaN.
const (
	Equal          Comparison = "eq"
	Less           Comparison = "lt"
	LessOrEqual    Comparison = "le"
	Greater        Comparison = "gt"
	GreaterOrEqual Comparison = "ge"
)

// UnmarshalYAML reads the operator, and reports unknown ones.
func (c *Comparison) UnmarshalYAML(node *yaml.Node) error {
	switch v := Comparison(node.Value); v {
	case Equal, Less, LessOrEqual, Greater, GreaterOrEqual:
		*c = v
		return nil
	}
	return &yaml.TypeError{Errors: []string{
		fmt.Sprintf("line %d: unknown comparison %q, use one of eq, lt, le, gt, ge", node.Line, node.Value),
	}}
}

// Compare a to b, i.e. reports whether "a <operator> b" is true.
//
// Always false if a or b is NaN. Panics if the operator is unknown.
func (c Comparison) Compare(a, b float64) bool {
	switch c {
	case Equal:
		return a == b
	case Less:
		return a < b
	case LessOrEqual:
		return a <= b
	case Greater:
		return a > b
	case GreaterOrEqual:
		return a >= b
	}
	panic(fmt.Sprintf("unknown comparison %q", string(c)))
}
