package notebook

import (
	"strings"
	"testing"
)

// The message of an upgrade that stopped says how many of the pages it cannot review. It was written "1 / 2 pages" with a half-width space between
// the digits and the Japanese, which the style of the Japanese texts forbids and which does not say that 1 is the part and 2 the whole.
func TestTheStoppedUpgradeMessageSaysHowManyOfTheWholeCannotBeReviewed(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	tasks := startUpgrade(t, b, "Reviewed", "Blocked")
	reviewUpgradeTask(t, b, tasks["Reviewed"])
	blockUpgradeTask(t, b, tasks["Blocked"])
	u, err := b.MemoryUpgrade()
	if err != nil || u.Status != "blocked" || u.Total != 2 {
		t.Fatalf("the upgrade stops with one page blocked: %+v %v", u, err)
	}
	// "\u5168" 2 "\u30da\u30fc\u30b8\u306e\u3046\u3061" 1 "\u30da\u30fc\u30b8\u3092\u898b\u76f4\u305b\u307e\u305b\u3093": the whole is 2 pages and 1 of them cannot be reviewed
	want := "\u5168" + "2\u30da\u30fc\u30b8\u306e\u3046\u3061" + "1\u30da\u30fc\u30b8\u3092\u898b\u76f4\u305b\u307e\u305b\u3093"
	if !strings.Contains(u.Message, want) {
		t.Errorf("the message does not say that 1 of the 2 pages cannot be reviewed (%q): %q", want, u.Message)
	}
	if strings.Contains(u.Message, " / ") || strings.Contains(u.Message, "2 \u30da") || strings.Contains(u.Message, "1 \u30da") {
		t.Errorf("the message keeps a half-width space next to a number: %q", u.Message)
	}
}
