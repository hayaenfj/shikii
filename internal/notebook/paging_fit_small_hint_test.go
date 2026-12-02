package notebook

import (
	"strings"
	"testing"
	"time"
)

// fitSourcePart doubles from the hint while the part still fits. When the doubled size is moved back to a character boundary and lands on
// the size it started from (a small hint next to a 4-byte character), the size stopped growing and the loop never ended. The callers pass
// a hint of 4096 or more, which cannot do this, so it was only waiting for the change that lowers the hint.
func TestFitSourcePartEndsWhenTheDoubledSizeFallsBackToTheSame(t *testing.T) {
	text := "\u6f22\U0001f600" + strings.Repeat("a", 20)
	done := make(chan error, 1)
	go func() { done <- fitSourcePart(text, func(n int) bool { return n <= 10 }, 6) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a part of 10 bytes fits: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fitSourcePart does not end for a small hint")
	}
}
