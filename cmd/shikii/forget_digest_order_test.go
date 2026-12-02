package main

import "testing"

// The digest of a plan is what the MCP forget compares between the question and the person's yes ("what would be removed changed after the
// plan was made"). Two subagent-only ids put "<child> (under <session>)" into plan.Children in the order of a map, so the same records gave
// different digests from one run to the next, and about half of the answered questions were refused as changed.
func TestForgetTheDigestOfAPlanDoesNotDependOnMapOrder(t *testing.T) {
	w := newForgetWorld(t)
	w.ageRecords()
	digests := map[string]bool{}
	orders := map[string]bool{}
	for i := 0; i < 80; i++ {
		run := &forgetRun{root: w.root, scope: w.scope, st: w.st, book: w.book, ids: []string{w.childA, w.childB}}
		if err := run.execute(false, ""); err != nil {
			t.Fatal(err)
		}
		digests[run.digest()] = true
		orders[joinForgetChildren(run.plan.Children)] = true
	}
	if len(orders) != 1 {
		t.Errorf("the children of one plan came in %d different orders: %v", len(orders), orders)
	}
	if len(digests) != 1 {
		t.Errorf("the digest of the same plan took %d different values over 80 runs", len(digests))
	}
}

func joinForgetChildren(children []string) string {
	out := ""
	for _, c := range children {
		out += c + " | "
	}
	return out
}
