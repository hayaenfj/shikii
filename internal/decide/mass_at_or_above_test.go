package decide

import (
	"context"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
	"github.com/hayaenfj/shikii/internal/systemone"
)

// A score decided by thresholds.level takes answers whose values add up to a little over one (up to 1.02: a model that rounds each value
// to two decimals). The mass at or above the level is a probability, so it must never pass one: the values are divided by their sum when the
// sum is over one. A sum of one or less is used as it is (a model may leave some mass out).
func TestMassAtOrAboveIsNeverMoreThanOne(t *testing.T) {
	cases := []struct {
		name string
		m    map[string]float64
		k    int
		want float64
	}{
		{"sum 1.02, all of it at or above the level", map[string]float64{"0": 0, "1": 0.51, "2": 0.51}, 1, 1},
		{"sum 1.02, spread over three levels", map[string]float64{"0": 0.34, "1": 0.34, "2": 0.34}, 1, 0.68 / 1.02},
		{"sum 1.01, the level splits it", map[string]float64{"0": 0.2, "1": 0.3, "2": 0.51}, 1, 0.81 / 1.01},
		{"sum exactly 1 is used as it is", map[string]float64{"0": 0.1, "1": 0.2, "2": 0.7}, 1, 0.9},
		{"sum under 1 is used as it is", map[string]float64{"0": 0.1, "1": 0.2, "2": 0.5}, 1, 0.7},
	}
	for _, c := range cases {
		got := MassAtOrAbove(c.m, c.k)
		if got > 1 || abs(got-c.want) > 1e-9 {
			t.Errorf("%s: MassAtOrAbove(%v, %d) = %v, want %v (and never over 1)", c.name, c.m, c.k, got, c.want)
		}
	}
}

// Through Decide: the p that is recorded is a probability, and the band follows it.
func TestScoreLevelDecisionRecordsAProbabilityWhenTheAnswerAddsUpToALittleOverOne(t *testing.T) {
	f := newFake(t, "m", systemone.Answer{Type: "score", Score: 1.5, Confidence: 0.5,
		Probabilities: map[string]float64{"0": 0, "1": 0.51, "2": 0.51}})
	eps := []Endpoint{{Kind: "local", Client: systemone.New(f.srv.URL, "", "m")}}
	sp := &spec.Spec{
		ID: "s", Type: spec.Score, Question: "how related?",
		Levels:     []string{"unrelated", "same domain", "same case"},
		State:      spec.State{Template: "{{ m }}", Required: []string{"m"}},
		Policy:     spec.Policy{SendTo: []string{"local"}},
		Thresholds: spec.Thresholds{Act: 0.75, Ask: 0.5, Level: 1},
	}
	sp.Calibration = []spec.Calibration{{Model: "m", SpecHash: sp.Hash(), Method: "identity"}}
	d, err := Decide(context.Background(), sp, map[string]string{"m": "x"}, Session{}, eps)
	if err != nil {
		t.Fatal(err)
	}
	if d.P > 1 || abs(d.P-1) > 1e-9 || d.Band != Act {
		t.Fatalf("P(level>=1) of an answer adding up to 1.02 must be 1 (not over it), in the act band: %+v", d)
	}
}
