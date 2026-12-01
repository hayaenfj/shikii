package notebook

import (
	"strings"
	"testing"
)

// Several articles in one query are refused with the form that works: one lesson:<id>@<revision> for each article. The older text said
// only that the reference was invalid, and an agent that had just read several sources in one call could not tell what to change.
func TestAQueryOfSeveralArticlesIsRefusedWithTheFormThatWorks(t *testing.T) {
	b := Book{Root: t.TempDir()}
	_, err := b.readRevision("lesson:aaaaaaaaaaaaaaaa@bbbbbbbbbbbbbbbb lesson:cccccccccccccccc@dddddddddddddddd")
	if err == nil || !strings.Contains(err.Error(), "a query reads one article") || !strings.Contains(err.Error(), "once for each article") {
		t.Fatal("the refusal says to send one article for each query", err)
	}
	if _, err := b.readRevision("lesson:aaaaaaaaaaaaaaaa"); err == nil || strings.Contains(err.Error(), "one article") {
		t.Fatal("a single malformed reference keeps its own refusal", err)
	}
}
