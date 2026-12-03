package decide

import (
	"context"
	"testing"

	"github.com/hayaenfj/shikii/internal/spec"
)

// A score with thresholds.level adds the probabilities at or above the level. An answer whose values add up to more than one
// is not a distribution: the sum is not a probability, and with a verified (identity) line it reached act.
func TestLevelMassAboveOneIsNotAProbability(t *testing.T) {
	sp := threeLevels()
	sp.Thresholds.Level = 1
	sp.Calibration = []spec.Calibration{{Model: "m", SpecHash: sp.Hash(), Method: "identity"}}
	d, err := Decide(context.Background(), sp, map[string]string{"m": "x"}, Session{}, answerServer(t, `{"type":"score","probabilities":{"0":0.1,"1":0.7,"2":0.7}}`))
	if err == nil && d.P > 1 {
		t.Fatalf("p = %v (band %s): a sum above one was taken as a probability", d.P, d.Band)
	}
}
