package main

import (
	"strings"
	"testing"
)

// What an agent that reads only one text is told: the next action of a batch of a complete upgrade says where the maintenance_ref of a
// fixed article is taken from and that an article that cannot be checked is declared blocked; the memory nap says that way too; the help
// of the patch form says where the ref of its reply is sent; the MCP definition says what the sources of a links-only patch are.

func TestTheBatchOfACompleteUpgradeSaysWhichRefRecordsAFixedArticleAndHowToBlockOne(t *testing.T) {
	repo, root, b, _, _ := structureUpgradeFixture(t, 2)
	_, bundle, ids, _ := upgradeBundle(t, repo, root, b, "next-ref")
	next, _ := bundle["next_action"].(string)
	if len(ids) == 0 {
		t.Fatalf("articles wait: %v", bundle)
	}
	for _, want := range []string{"in a work record", "maintenance_ref of that reply", "wiki patch or classify", "blocked:true", "leaves the count"} {
		if !strings.Contains(next, want) {
			t.Errorf("the next action lacks %q: %s", want, next)
		}
	}
	if len(next) > 560 {
		t.Errorf("the sentence stays short (%d bytes): %s", len(next), next)
	}
}

func TestTheNapSaysAnArticleItCannotCheckIsDeclaredBlocked(t *testing.T) {
	for _, want := range []string{"declared blocked in the record", "maintenance:[{ref,reason,blocked:true}]", "leaves both counts"} {
		if !strings.Contains(napNextAction, want) {
			t.Errorf("the next action of the nap lacks %q", want)
		}
	}
}

func TestTheHelpOfThePatchFormSaysWhereTheRefOfItsReplyGoes(t *testing.T) {
	form := ""
	for _, f := range agentUsages["wiki"].Forms {
		if f.Call == "wiki patch" {
			form = f.When
		}
	}
	for _, want := range []string{"maintenance_ref", "maintenance:[{ref,reason}]", "work record"} {
		if !strings.Contains(form, want) {
			t.Errorf("the help of the patch form lacks %q: %s", want, form)
		}
	}
	if len(form) > 637 {
		t.Errorf("the line of the patch form is not longer than it was (637 bytes): %d", len(form))
	}
}

func TestTheMCPDefinitionOfAPatchSaysASupportingSourceDoesForLinksToo(t *testing.T) {
	description := ""
	for _, tool := range mcpTools {
		if tool["name"] == "shikii_wiki" {
			patch := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)["patch"].(map[string]any)
			description, _ = patch["description"].(string)
		}
	}
	if !strings.Contains(description, "links-only: one that supports it or the article already cites") {
		t.Errorf("the definition says what the sources of a links-only patch are: %s", description)
	}
}
