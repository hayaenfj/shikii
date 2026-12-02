package decide

import (
	"math"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
)

// A calibration block with a temperature that is not a positive number is not applied: the answer stays the raw one and is not marked
// calibrated. `Temperature <= 0` let NaN (.nan in the YAML) through, and the answer became NaN with the mark "calibrated".
func TestACalibrationWithANaNTemperatureIsNotApplied(t *testing.T) {
	for name, temperature := range map[string]float64{"NaN": math.NaN(), "zero": 0, "negative": -1} {
		sp := noulSpec()
		sp.PutCalibration(spec.Calibration{Model: "m", SpecHash: sp.Hash(), Method: "platt", Bias: 0, Temperature: temperature, N: 5, FittedAt: "2026-12-01"})
		got, calibrated := applyCalibration(sp, "m", map[string]float64{"yes": 0.8, "no": 0.2})
		if calibrated || got["yes"] != 0.8 || got["no"] != 0.2 {
			t.Errorf("%s temperature: want the raw answer, not calibrated; got %v calibrated=%v", name, got, calibrated)
		}
	}
	sp := noulSpec()
	sp.PutCalibration(spec.Calibration{Model: "m", SpecHash: sp.Hash(), Method: "platt", Bias: 0, Temperature: 1, N: 5, FittedAt: "2026-12-01"})
	if got, calibrated := applyCalibration(sp, "m", map[string]float64{"yes": 0.8, "no": 0.2}); !calibrated || math.IsNaN(got["yes"]) {
		t.Errorf("a plain temperature of 1 is applied: %v %v", got, calibrated)
	}
}
