package decide

import (
	"math"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
)

// The constants of a calibration block must be finite numbers, not only the temperature: a bias of .nan made the answer NaN with the mark
// "calibrated", and a temperature of +Inf made every input 0.5 (also marked "calibrated"). Such a block is not applied.
func TestACalibrationWithConstantsThatAreNotFiniteIsNotApplied(t *testing.T) {
	for name, c := range map[string]spec.Calibration{
		"platt bias NaN":         {Method: "platt", Bias: math.NaN(), Temperature: 1},
		"platt bias +Inf":        {Method: "platt", Bias: math.Inf(1), Temperature: 1},
		"platt temperature +Inf": {Method: "platt", Temperature: math.Inf(1)},
	} {
		sp := noulSpec()
		c.Model, c.SpecHash, c.N, c.FittedAt = "m", sp.Hash(), 5, "2026-12-01"
		sp.PutCalibration(c)
		got, calibrated := applyCalibration(sp, "m", map[string]float64{"yes": 0.8, "no": 0.2})
		if calibrated || got["yes"] != 0.8 || got["no"] != 0.2 {
			t.Errorf("%s: want the raw answer, not calibrated; got %v calibrated=%v", name, got, calibrated)
		}
	}
	sp := &spec.Spec{ID: "c", Type: spec.Choice, Question: "which?", Options: []spec.Option{{ID: "a"}, {ID: "b"}}, State: spec.State{Template: "{{ a }}", Required: []string{"a"}}, Thresholds: spec.Thresholds{Act: 0.7, Ask: 0.5}}
	sp.PutCalibration(spec.Calibration{Model: "m", SpecHash: sp.Hash(), Method: "vector", Temperature: 1, Biases: map[string]float64{"a": math.NaN()}, N: 5, FittedAt: "2026-12-01"})
	raw := map[string]float64{"a": 0.6, "b": 0.4}
	if got, calibrated := applyCalibration(sp, "m", raw); calibrated || got["a"] != 0.6 || got["b"] != 0.4 {
		t.Errorf("vector with a NaN bias: want the raw answer, not calibrated; got %v calibrated=%v", got, calibrated)
	}
	// a negative control: finite constants are applied
	ok := noulSpec()
	ok.PutCalibration(spec.Calibration{Model: "m", SpecHash: ok.Hash(), Method: "platt", Bias: 0.5, Temperature: 2, N: 5, FittedAt: "2026-12-01"})
	if got, calibrated := applyCalibration(ok, "m", map[string]float64{"yes": 0.8, "no": 0.2}); !calibrated || math.IsNaN(got["yes"]) || got["yes"] == 0.8 {
		t.Errorf("finite constants are applied: %v %v", got, calibrated)
	}
}
