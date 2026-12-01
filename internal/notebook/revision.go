package notebook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/hayaenfj/shikii/internal/store"
)

func ordinaryDirectory(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("cannot check where wiki revisions are stored")
	}
	return path, nil
}

func (b Book) References() ([]store.KnowledgeReference, error) {
	pages, _, err := b.pages()
	if err != nil {
		return nil, err
	}
	out := []store.KnowledgeReference{}
	for _, p := range pages {
		if len(b.sourceIssues(p)) == 0 {
			out = append(out, store.KnowledgeReference{ID: p.ID, Revision: p.Revision})
		}
	}
	return out, nil
}

func (b Book) readRevision(query string) (Page, error) {
	b = b.scopedRead()
	parts := strings.Split(strings.TrimPrefix(query, "lesson:"), "@")
	if strings.Count(query, "lesson:") > 1 {
		return Page{}, errors.New("a query reads one article: send lesson:<id>@<revision> alone, once for each article (several ids in one query are read only as sources)")
	}
	if len(parts) != 2 || !idPattern.MatchString(parts[0]) || !idPattern.MatchString(parts[1]) {
		return Page{}, errors.New("invalid page ID or revision reference")
	}
	dir, err := b.directory(false, "pages")
	if err != nil {
		return Page{}, err
	}
	history, err := b.sharedCheck("history:"+dir, func() (string, error) {
		return ordinaryDirectory(filepath.Join(dir, "revisions"))
	})
	if err != nil {
		return Page{}, err
	}
	data, err := b.sharedArticle(filepath.Join(history, parts[0]+"-"+parts[1]+".md"))
	if err != nil {
		return Page{}, err
	}
	p, err := b.readPage(filepath.Join(history, parts[0]+"-"+parts[1]+".md"), data)
	if err != nil || p.ID != parts[0] || p.Revision != parts[1] || len(b.sourceIssues(p)) > 0 {
		return Page{}, errors.New("cannot check the page's past revision or its sources")
	}
	return p, nil
}
