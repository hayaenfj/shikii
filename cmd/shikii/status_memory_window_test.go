package main

import "testing"

// The corrections line of shikii status says how many recent deliveries the counts are over, and /v1/status gives the same number, so a
// reader of the JSON does not take the counts for the whole history.
func TestStatusMemoryJSONSaysHowManyDeliveriesTheCountsAreOver(t *testing.T) {
	got := memoryEffectSummary{Window: 256}.json()
	if got["window"] != 256 {
		t.Fatalf("summary.memory.window = %v, want 256: %v", got["window"], got)
	}
	// not known (0): no key, as the line leaves the window out
	if v, ok := (memoryEffectSummary{}).json()["window"]; ok {
		t.Errorf("a window that is not known is not shown, got %v", v)
	}
}
