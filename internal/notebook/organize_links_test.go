package notebook

import (
	"slices"
	"testing"
)

// Moving a passage to a new article (wiki organize) leaves the source article naming the destination as lesson:<id>, and links both
// ways, so the source is not asked to link what it names (related-missing) afterwards.
func TestOrganizeLinksTheSourceAndTheDestinationBothWays(t *testing.T) {
	b, source := growthIndependentFixture(t)
	quote := "One complete unique synthetic passage."
	p := growthIndependentPage(t, b, source, "Synthetic link source", quote+"\n\nWhat stays here.")
	plan, err := b.Organize(Organization{Reason: "Move one passage", Sources: []OrganizationSource{{ID: p.ID, Revision: p.Revision, Lesson: "Read the related synthetic passage"}}, Targets: []Draft{{Title: "Synthetic link destination", Lesson: "Destination", AppliesTo: "Synthetic workflow", Kind: "fact", Scene: "Synthetic work", Body: &quote}}, Moves: []KnowledgeMove{{From: p.ID, Quote: quote, To: "Synthetic link destination"}}})
	if err != nil {
		t.Fatal(err)
	}
	destination, err := b.Ingest(plan.Creates[0].Draft)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(destination.Page.Related, []string{p.ID}) {
		t.Fatalf("the destination links the article it was moved from: %v", destination.Page.Related)
	}
	saved, err := b.Patch(plan.Patches[0])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(saved.Page.Related, destination.Page.ID) {
		t.Fatalf("the source links the destination its text names: %v", saved.Page.Related)
	}
	task, ok := taskOf(t, b, *saved.Page)
	if !ok || slices.Contains(task.Reasons, "related-missing") {
		t.Fatalf("the source is not asked to link what it names: %+v", task)
	}
}
