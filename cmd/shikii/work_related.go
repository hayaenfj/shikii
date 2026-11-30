package main

import (
	"slices"

	"github.com/hayaenfj/shikii/internal/notebook"
)

// relatedArticlesMax is the most linked articles one knowledge entry names.
const relatedArticlesMax = 4

// relatedArticle is what a knowledge entry says of an article its article links to: enough for an agent to decide whether the link
// is worth a read (its exact revision is read by the query lesson:<id>).
type relatedArticle struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// attachRelatedArticles gives each knowledge entry the articles its article links to (related, in the order the article holds them) as
// related_articles, when they are live: not withdrawn or deleted, not replaced, with their sources intact (Book.LiveWhere, which the
// search uses too), whatever their kind. At most relatedArticlesMax, and an entry with no live link has no key. links says, by the
// ref of each entry, the ids its article names. One read of the wiki serves every entry. limitWorkPreparation leaves the key out
// before it shortens any entry (dropKnowledgeLinks), so the links never cost the text, a summary or a condition of an article.
func attachRelatedArticles(book notebook.Book, entries []any, links map[string][]string) error {
	wanted := map[string]bool{}
	for _, ids := range links {
		for _, id := range ids {
			wanted[id] = true
		}
	}
	titles := map[string]string{}
	if len(wanted) > 0 {
		live, err := book.LiveWhere(func(p notebook.Page) bool { return wanted[p.ID] })
		if err != nil {
			return err
		}
		for _, p := range live {
			titles[p.ID] = p.Title
		}
	}
	for _, raw := range entries {
		e, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		ref, _ := e["ref"].(string)
		id, _ := e["id"].(string)
		named := []relatedArticle{}
		seen := map[string]bool{id: true}
		for _, linked := range links[ref] {
			title, live := titles[linked]
			if !live || seen[linked] {
				continue
			}
			seen[linked] = true
			if named = append(named, relatedArticle{ID: linked, Title: title}); len(named) == relatedArticlesMax {
				break
			}
		}
		if len(named) > 0 {
			e["related_articles"] = named
		} else {
			delete(e, "related_articles")
		}
	}
	return nil
}

// dropKnowledgeLinks leaves the links of the entries (related_articles) out, the last entry first and one entry at a time, until fits
// says the reply fits. fits is given the names output holds by then, omitted and, once a link has gone, omittedKnowledgeLinks (named
// once); the links say where else to read, and what an article itself says is what the agent needs first, so this goes before any
// entry loses its text. It returns the names and whether the reply fits. A reply whose entries name no link takes none of this (fits is
// not asked, nothing is named); when the reply still does not fit with every link gone, the links stay out and the caller goes on (it
// tries the reply as written without them, and without output, before it shortens anything).
func dropKnowledgeLinks(entries []any, omitted []string, fits func([]string) bool) ([]string, bool) {
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i].(map[string]any)
		if _, named := e["related_articles"]; !named {
			continue
		}
		delete(e, "related_articles")
		if !slices.Contains(omitted, omittedKnowledgeLinks) {
			omitted = append(omitted, omittedKnowledgeLinks)
		}
		if fits(omitted) {
			return omitted, true
		}
	}
	return omitted, false
}
