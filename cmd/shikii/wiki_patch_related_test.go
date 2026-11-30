package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// patchLinks sends a wiki patch that holds only related (no edits) through the wiki entry and returns the links the article has after it.
func patchLinks(t *testing.T, b notebook.Book, source, id string, related []string) []string {
	t.Helper()
	live, err := b.LiveWhere(func(p notebook.Page) bool { return p.ID == id })
	if err != nil || len(live) != 1 {
		t.Fatal(live, err)
	}
	patch := map[string]any{"id": id, "revision": live[0].Revision, "sources": []string{source}, "change_reason": "Fix the links.", "related": related}
	if _, err := improvementCall(t, b, map[string]any{"operation": "patch", "patch": patch}); err != nil {
		t.Fatalf("a patch that holds only related is accepted: %v", err)
	}
	live, err = b.LiveWhere(func(p notebook.Page) bool { return p.ID == id })
	if err != nil || len(live) != 1 {
		t.Fatal(live, err)
	}
	return live[0].Related
}

// The behavior the help, the skill and the MCP definition now describe: related alone replaces the whole list of links, and [] removes them.
func TestPatchWithRelatedAloneReplacesTheWholeListOfLinks(t *testing.T) {
	b, s := loopBook(t)
	a := loopPage(t, b, s, map[string]any{"title": "Article A"})
	c := loopPage(t, b, s, map[string]any{"title": "Article C", "lesson": "Keep C."})
	d := loopPage(t, b, s, map[string]any{"title": "Article D", "lesson": "Keep D."})
	if got := patchLinks(t, b, s, a.ID, []string{c.ID, d.ID}); !slices.Equal(got, []string{c.ID, d.ID}) {
		t.Fatalf("the two links are set: %v", got)
	}
	if got := patchLinks(t, b, s, a.ID, []string{d.ID}); !slices.Equal(got, []string{d.ID}) {
		t.Fatalf("a shorter list replaces the whole one: %v", got)
	}
	if got := patchLinks(t, b, s, a.ID, []string{}); len(got) != 0 {
		t.Fatalf("an empty list removes every link: %v", got)
	}
}

func lineWithText(t *testing.T, path, needle string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	t.Fatalf("no line of %s holds %q", path, needle)
	return ""
}

// An agent that wants to mend a link finds that related alone does it: in the help of the patch form, in the paragraph of the skill that
// names the link reasons, and in the MCP definition of the patch object.
func TestTheHelpTheSkillAndTheDefinitionSayRelatedAloneReplacesTheLinks(t *testing.T) {
	help, err := captureErr(func() error { return cliCall([]string{"wiki", "--help"}) })
	if err != nil {
		t.Fatal(err)
	}
	patchForm := ""
	for _, form := range agentUsages["wiki"].Forms {
		if form.Call == "wiki patch" {
			patchForm = form.When
		}
	}
	if !strings.Contains(help, patchForm) || !strings.Contains(patchForm, "related") || !strings.Contains(patchForm, "whole new list") || !strings.Contains(patchForm, "[]") {
		t.Errorf("the help of the patch form says that related, the whole new list ([] for none), replaces the links: %q", patchForm)
	}
	for _, path := range []string{"../../skills/shikii/references/wiki.md"} {
		line := lineWithText(t, path, "`related-gone`")
		for _, want := range []string{"`related` alone", "whole new list", "`[]`"} {
			if !strings.Contains(line, want) {
				t.Errorf("%s: the paragraph that names the link reasons lacks %q", path, want)
			}
		}
	}
	var description string
	for _, tool := range mcpTools {
		if tool["name"] != "shikii_wiki" {
			continue
		}
		patch := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)["patch"].(map[string]any)
		related := patch["properties"].(map[string]any)["related"].(map[string]any)
		description, _ = related["description"].(string)
	}
	if lower := strings.ToLower(description); !strings.Contains(lower, "whole new list") || !strings.Contains(lower, "[]") || !strings.Contains(lower, "no edits") {
		t.Errorf("the MCP definition says what related of a patch does: %q", description)
	}
}
