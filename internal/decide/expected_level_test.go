package decide

import "testing"

// The expected level of a score is the sum of level times probability. An answer may add up to a little over one (1.02 is allowed, as
// MassAtOrAbove has it), and then the sum must not pass the highest level: the values are divided by their sum, as for P.
func TestExpectedLevelNeverPassesTheHighestLevel(t *testing.T) {
	for _, c := range []struct {
		name string
		m    map[string]float64
		want float64
	}{
		{"adds up to one", map[string]float64{"0": 0.2, "1": 0.3, "2": 0.5}, 1.3},
		{"adds up to a little under one", map[string]float64{"0": 0.2, "1": 0.3, "2": 0.49}, 0.3 + 0.98},
		{"all on the highest level, over one", map[string]float64{"0": 0, "1": 0, "2": 1.02}, 2},
		{"adds up to 1.02", map[string]float64{"0": 0, "1": 0.51, "2": 0.51}, 1.5},
	} {
		got := expectedLevel(c.m)
		if d := got - c.want; d > 1e-9 || d < -1e-9 {
			t.Errorf("%s: expectedLevel = %v, want %v", c.name, got, c.want)
		}
		if got > 2+1e-9 {
			t.Errorf("%s: expectedLevel %v passes the highest level (2)", c.name, got)
		}
	}
}
