package main

import (
	"fmt"
	"testing"
	"time"
)

// A lesson delivered within the hour must still count as seen after more deliveries are recorded in the same hour.
func TestKeepMemoriesHourRule(t *testing.T) {
	now := time.Now().UTC()
	var memories []memoryDelivery
	for i := 0; i < 17; i++ {
		memories = append(memories, memoryDelivery{Key: fmt.Sprintf("lesson:%016x:%016x", i, i), At: now.Add(time.Duration(-50+i) * time.Minute)})
	}
	kept := keepMemories(memories, now) // a new request starts now
	found := false
	for _, m := range kept {
		if m.Key == memories[0].Key {
			found = true
		}
	}
	if !found {
		t.Errorf("the delivery of 50 minutes ago was dropped: kept %d of %d, so the same revision is delivered again within the hour", len(kept), len(memories))
	}
}
