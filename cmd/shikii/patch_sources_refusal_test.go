package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

// A patch that only fixes links (or a scene, or a kind) still needs sources, as every change of an article needs the evidence it rests on.
// An agent that sent sources: [] was told "patch needs sources, a change_reason and 1 to 16 edits or interpreted passages", which does not
// say which source to name or that related alone is a change; one that copied the {id,hash} of a query reply into sources was told "wiki
// ids must be 16 lowercase hexadecimal characters" with no field. The refusals now say what the field holds and which source to name, and
// what is sent is left as it was (what sources a patch needs is the same as before).

func runWikiPatch(t *testing.T, input string) error {
	t.Helper()
	var err error
	var out bytes.Buffer
	was := stdout
	stdout = &out
	defer func() { stdout = was }()
	withStdin(t, input, func() { err = cliCall([]string{"wiki", "patch"}) })
	return err
}

func patchInput(id, revision, sources, reason, rest string) string {
	if reason != "" {
		reason = fmt.Sprintf(`,"change_reason":%q`, reason)
	}
	return fmt.Sprintf(`{"id":%q,"revision":%q,"sources":%s%s%s}`, id, revision, sources, reason, rest)
}

func requireAll(t *testing.T, what, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %q: %s", what, w, text)
		}
	}
}

func TestAPatchWithoutSourcesSaysWhatSourcesAreAndWhichOneToName(t *testing.T) {
	_, _, _, draft, rev := memoryEffectFixture(t)
	err := runWikiPatch(t, patchInput(draft.ID, rev, `[]`, "Fix the links.", `,"related":[]`))
	if err == nil {
		t.Fatal("a patch without sources is refused")
	}
	requireAll(t, "the refusal of a patch without sources", err.Error(),
		"patch needs sources", "source ids", "16 lowercase hexadecimal", "{id,hash}", "links, kind or scene", "already cites", "sources[].id")
	if strings.Contains(err.Error(), "interpreted passages") || strings.Contains(err.Error(), "change_reason") {
		t.Errorf("the refusal is about sources, and names nothing else that is in order: %s", err)
	}
}

func TestAPatchWithoutAReasonOrAChangeSaysSo(t *testing.T) {
	_, _, _, draft, rev := memoryEffectFixture(t)
	source := fmt.Sprintf("[%q]", draft.Sources[0])
	err := runWikiPatch(t, patchInput(draft.ID, rev, source, "", `,"related":[]`))
	if err == nil {
		t.Fatal("a patch without a change_reason is refused")
	}
	requireAll(t, "the refusal of a patch without a reason", err.Error(), "patch needs change_reason", "why the article changes")
	if strings.Contains(err.Error(), "sources") || strings.Contains(err.Error(), "edits") {
		t.Errorf("the refusal names the reason alone, which is what is missing: %s", err)
	}
	err = runWikiPatch(t, patchInput(draft.ID, rev, source, "Fix the links.", ""))
	if err == nil {
		t.Fatal("a patch that changes nothing is refused")
	}
	requireAll(t, "the refusal of a patch that changes nothing", err.Error(), "patch needs a change", "1 to 16 edits", "related", "[] for none", "passages", "learning")
	if strings.Contains(err.Error(), "sources") {
		t.Errorf("the refusal names the change alone: %s", err)
	}
	both := runWikiPatch(t, patchInput(draft.ID, rev, `[]`, "", ""))
	if both == nil {
		t.Fatal("a patch with nothing in it is refused")
	}
	requireAll(t, "the refusal of an empty patch", both.Error(), "sources", "change_reason", "a change")
}

func TestAPatchWithMoreThanSixteenEditsIsToldTheNumber(t *testing.T) {
	_, _, _, draft, rev := memoryEffectFixture(t)
	edits := make([]string, 17)
	for i := range edits {
		edits[i] = fmt.Sprintf(`{"field":"body","before":"a%d","after":"b%d"}`, i, i)
	}
	err := runWikiPatch(t, patchInput(draft.ID, rev, fmt.Sprintf("[%q]", draft.Sources[0]), "Many edits.", `,"edits":[`+strings.Join(edits, ",")+`]`))
	if err == nil {
		t.Fatal("seventeen edits are refused")
	}
	requireAll(t, "the refusal of seventeen edits", err.Error(), "at most 16 edits", "17", "another patch")
}

// The {id,hash} of a query reply is the thing an agent copies: the refusal says the field takes the id alone, as a string, and shows how.
func TestASourceSentAsTheObjectOfAQueryReplyIsToldToSendTheIdAlone(t *testing.T) {
	_, _, _, draft, rev := memoryEffectFixture(t)
	err := runWikiPatch(t, patchInput(draft.ID, rev, fmt.Sprintf(`[{"id":%q,"hash":"abc"}]`, draft.Sources[0]), "Fix the links.", `,"related":[]`))
	if err == nil {
		t.Fatal("a source sent as an object is refused")
	}
	requireAll(t, "the refusal of a source sent as an object", err.Error(), "sources[0]", "object", "send the id", "string")
	text := runWikiPatch(t, patchInput(draft.ID, rev, `["0000000000000001:abc"]`, "Fix the links.", `,"related":[]`))
	if text == nil {
		t.Fatal("a source sent as id:hash is refused")
	}
	requireAll(t, "the refusal of a source sent as id:hash", text.Error(), "16 lowercase hexadecimal", "sources[0]", `"0000000000000001:abc"`, "without its hash")
	related := runWikiPatch(t, patchInput(draft.ID, rev, fmt.Sprintf("[%q]", draft.Sources[0]), "Fix the links.", `,"related":["not-an-id"]`))
	if related == nil {
		t.Fatal("a link that is not an id is refused")
	}
	requireAll(t, "the refusal of a link that is not an id", related.Error(), "16 lowercase hexadecimal", "related[0]", `"not-an-id"`)
	if strings.Contains(related.Error(), "without its hash") {
		t.Errorf("the hint about the hash belongs to sources only: %s", related)
	}
}

// Negative: what was accepted stays accepted. A patch that holds only related, naming a source the article already cites, is saved,
// and the same sources written as before pass the same checks.
func TestAPatchOfLinksWithASourceTheArticleCitesIsStillSaved(t *testing.T) {
	_, _, _, draft, rev := memoryEffectFixture(t)
	if err := runWikiPatch(t, patchInput(draft.ID, rev, fmt.Sprintf("[%q]", draft.Sources[0]), "Fix the links.", `,"related":[]`)); err != nil {
		t.Fatalf("the patch is saved: %v", err)
	}
}

// The help of the form, the skill's page and the MCP definition say the same: what sources holds, also for links alone (the MCP
// definition is held to 27,000 bytes, so it says it once, on the patch).
func TestTheHelpTheSkillAndTheDefinitionSayWhatSourcesOfAPatchHold(t *testing.T) {
	form := ""
	for _, f := range agentUsages["wiki"].Forms {
		if f.Call == "wiki patch" {
			form = f.When
		}
	}
	requireAll(t, "the help of the patch form", form, "source ids", "{id,hash}", "links, kind or scene", "already cites")
	data, err := os.ReadFile("../../skills/shikii/references/wiki.md")
	if err != nil {
		t.Fatal(err)
	}
	line := ""
	for _, l := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(l, "For a small correction to an existing article") {
			line = l
		}
	}
	requireAll(t, "the paragraph of wiki.md that describes a patch", line, "`sources` is a list of source ids", "`{id,hash}`", "only fixes links, kind or scene", "already cites")
	description := ""
	for _, tool := range mcpTools {
		if tool["name"] != "shikii_wiki" {
			continue
		}
		patch := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)["patch"].(map[string]any)
		description, _ = patch["description"].(string)
	}
	requireAll(t, "the MCP definition of a patch", description, "sources: source ids", "{id,hash}", "links-only", "already cites")
}
