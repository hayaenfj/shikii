package notebook

import (
	"slices"
	"testing"
)

// A term article is an article of kind fact whose title is one word. When that word stands in the request, the automatic delivery
// takes the article whatever the length of the request (the title-only path of the gate needs a request of 2 content words or fewer).
// These tests go in through RecallRanking and RecallDetailed, with pages built in memory so that each case changes one thing.

// termArticleScene is long on purpose: the page-side match rate of the gate (matched words over the rare words of the page) stays low,
// so no older path of the gate can deliver the article and only the term path can.
const termArticleScene = "倉庫での発注と入荷検品、出荷指示、返品処理、廃棄ロス、補充計画、欠品対応、配送枠の相談をする時"

// termArticleRequest is a request of many content words (more than 5 runs), with the word at one place.
func termArticleRequest(word string) string {
	return "来月の日程と担当者の割り当てを決めてから、" + word + "の手順書と報告書の様式を見直してください"
}

func termArticleWiki(kind, title string, others ...Page) []Page {
	pages := []Page{
		{ID: "f1", Title: "コミットの書き方", AppliesTo: "git commit でメッセージを書く時", Kind: "rule"},
		{ID: "f2", Title: "リリースの手順", AppliesTo: "バージョンを出す時 CHANGELOG を直す時", Kind: "rule"},
		{ID: "f3", Title: "画面の色", AppliesTo: "画面の色や幅を決める時", Kind: "rule"},
		{ID: "f4", Title: "テストの流し方", AppliesTo: "make test を流す時", Kind: "rule"},
		{ID: "f5", Title: "翻訳の決まり", AppliesTo: "英語と日本語の文書を揃える時", Kind: "rule"},
	}
	pages = append(pages, others...)
	return append(pages, Page{ID: "term", Title: title, Lesson: "その語の定義", AppliesTo: termArticleScene, Kind: kind})
}

func termArticleDelivered(pages []Page, request string) bool {
	ranked, _ := RecallRanking(pages, request)
	for _, p := range ranked {
		if p.ID == "term" {
			return true
		}
	}
	return false
}

// requestContentRuns is the count the gate uses for the length of a request: the runs of content words.
func requestContentRuns(request string) int {
	content := map[string]bool{}
	for term := range searchTerms(request) {
		if isContentTerm(term) {
			content[term] = true
		}
	}
	return contentClusters([]rune(searchText(request)), content)
}

func TestRecallDeliversATermArticleWhenItsWordStandsInALongRequest(t *testing.T) {
	for _, c := range []struct {
		name, title, word string
	}{
		{"kanji of 2 characters", "在庫", "在庫"},
		{"katakana of 4 characters", "ログイン", "ログイン"},
		{"katakana with the long-vowel mark", "サーバー", "サーバー"},
		{"alphanumeric word", "api", "api"},
		{"alphanumeric word in another case", "OAuth", "oauth"},
		{"kanji word inside a longer kanji word", "在庫", "在庫管理"},
		{"kanji and katakana mixed", "再ログイン", "再ログイン"},
		{"mixed title with a kanji before it", "在庫サーバ", "新在庫サーバ"},
		{"title with a trailing space", "在庫 ", "在庫"},
	} {
		request := termArticleRequest(c.word)
		if runs := requestContentRuns(request); runs < 6 {
			t.Fatalf("%s: the request must be long enough that the title path of the gate (2 words or fewer) cannot deliver: %d runs", c.name, runs)
		}
		if !termArticleDelivered(termArticleWiki("fact", c.title), request) {
			t.Errorf("%s: the term article %q is not delivered to a long request holding %q", c.name, c.title, c.word)
		}
		// The same page as a rule is not delivered (so the older paths of the gate do not deliver it, and only the term path did above)
		if termArticleDelivered(termArticleWiki("rule", c.title), request) {
			t.Errorf("%s: the same article as a rule is delivered to a long request", c.name)
		}
	}
}

func TestRecallDoesNotDeliverAnArticleThatIsNotATermArticle(t *testing.T) {
	for _, c := range []struct {
		name, kind, title, word string
	}{
		{"kind howto", "howto", "在庫", "在庫"},
		{"kind criteria", "criteria", "在庫", "在庫"},
		{"no kind (saved before 0.9.0)", "", "在庫", "在庫"},
		{"title with a space", "fact", "在庫 管理", "在庫 管理"},
		{"title with hiragana", "fact", "在庫の管理", "在庫の管理"},
		{"title with a symbol", "fact", "在庫・管理", "在庫・管理"},
		{"title of two English words", "fact", "api key", "api key"},
		{"title of a word and kanji", "fact", "api仕様", "api仕様"},
		{"alphanumeric of 2 characters", "fact", "ai", "ai"},
		{"digits only", "fact", "2026", "2026"},
		{"kanji of 1 character", "fact", "庫", "庫"},
	} {
		request := termArticleRequest(c.word)
		if termArticleDelivered(termArticleWiki(c.kind, c.title), request) {
			t.Errorf("%s: %q (kind %q) is delivered to the long request %q", c.name, c.title, c.kind, request)
		}
	}
}

func TestRecallDoesNotDeliverATermArticleWhoseWordIsNotThereAsAWord(t *testing.T) {
	for _, c := range []struct {
		name, title, request string
	}{
		{"the word is not in the request", "在庫", termArticleRequest("備品")},
		{"only parts of the word are in the request", "ログイン", termArticleRequest("ログ") + "。インターネットも確認する"},
		{"katakana word with a long-vowel mark in the request, not the title", "サーバ", termArticleRequest("サーバー")},
		{"katakana word with a long-vowel mark in the title, not the request", "サーバー", termArticleRequest("サーバ")},
		{"katakana word at the end of a longer katakana word", "バー", termArticleRequest("サーバー")},
		{"English word with a letter more", "api", termArticleRequest("apis")},
		{"English word with a letter before", "api", termArticleRequest("myapi")},
		{"English word with an underscore after", "api", termArticleRequest("api_v2")},
		{"English word with a digit after", "api", termArticleRequest("api2")},
		{"mixed title, katakana end continues", "在庫サーバ", termArticleRequest("在庫サーバー")},
	} {
		if runs := requestContentRuns(c.request); runs < 6 {
			t.Fatalf("%s: the request is too short to isolate the term path: %d runs", c.name, runs)
		}
		if termArticleDelivered(termArticleWiki("fact", c.title), c.request) {
			t.Errorf("%s: %q is delivered to %q", c.name, c.title, c.request)
		}
	}
}

func TestRecallDoesNotDeliverATermArticleWhoseWordIsInMoreThanHalfTheWiki(t *testing.T) {
	// 5 other pages name the word in their applies-to: with the article that is 6 of the 11 pages, more than half
	common := []Page{}
	for i, verb := range []string{"棚に並べる", "数える", "報告する", "調べ直す", "引き当てる"} {
		common = append(common, Page{ID: "c" + string(rune('1'+i)), Title: "決まり" + string(rune('A'+i)), AppliesTo: "在庫を" + verb + "時", Kind: "rule"})
	}
	request := termArticleRequest("在庫")
	if termArticleDelivered(termArticleWiki("fact", "在庫", common...), request) {
		t.Error("a word found in more than half of the pages is not rare, and its term article is delivered")
	}
	// With 4 such pages the word is in 5 of 10 pages, which is half and still rare: the same wiki read from the other side
	if !termArticleDelivered(termArticleWiki("fact", "在庫", common[:4]...), request) {
		t.Error("a word found in at most half of the pages is rare, and its term article is not delivered")
	}
}

// A wiki of one article has nothing to compare the word with: the gate counts every term of a one-page wiki as rare, but the term path
// needs the word in at most half of the pages, and a word in the only page is in all of them. With a second page that does not name the
// word it is in one of two, which is exactly half, and the article is delivered.
func TestRecallDoesNotDeliverATermArticleOfAOneArticleWiki(t *testing.T) {
	request := termArticleRequest("在庫")
	only := []Page{{ID: "term", Title: "在庫", Lesson: "その語の定義", AppliesTo: termArticleScene, Kind: "fact"}}
	if termArticleDelivered(only, request) {
		t.Error("the only article of the wiki is a term article, and its word, which is in every page, is delivered to a long request")
	}
	pair := append(only, Page{ID: "f3", Title: "画面の色", AppliesTo: "画面の色や幅を決める時", Kind: "rule"})
	if !termArticleDelivered(pair, request) {
		t.Error("a word in one page of two is in at most half of the pages, and its term article is not delivered")
	}
}

// The path belongs to the automatic delivery only: a search by words (a wiki query) does not take the article for a long text,
// and the explanation of the match names the title.
func TestTermArticlePathIsOnlyForTheAutomaticDelivery(t *testing.T) {
	pages := termArticleWiki("fact", "在庫")
	request := termArticleRequest("在庫")
	found, matches := rankPages(pages, request, true)
	at := slices.IndexFunc(found, func(p Page) bool { return p.ID == "term" })
	if at < 0 {
		t.Fatal("the term article is not delivered")
	}
	if !slices.Contains(matches[at].Fields, "title") || !slices.Contains(matches[at].Terms, "在庫") {
		t.Fatalf("the match of the term article does not say that the title word matched: %+v", matches[at])
	}
	if found, _ := rankPages(pages, request, false); slices.ContainsFunc(found, func(p Page) bool { return p.ID == "term" }) {
		t.Fatal("a search by words takes the term article for a long text")
	}
}

// Through a wiki on disk: an article saved as a fact titled by one word reaches a long request through RecallDetailed,
// and the delivery case records it as a candidate.
func TestRecallDetailedDeliversASavedTermArticle(t *testing.T) {
	for _, c := range []struct {
		kind string
		want bool
	}{{"fact", true}, {"rule", false}} {
		b := Book{Root: t.TempDir(), Scope: "/project"}
		source := seed(t, b, 1)
		for i, title := range []string{"コミットの書き方", "リリースの手順", "画面の色", "テストの流し方", "翻訳の決まり"} {
			d := draft(source, title)
			d.Lesson, d.AppliesTo = "決まり "+string(rune('A'+i)), []string{"git commit でメッセージを書く時", "バージョンを出す時", "画面の色や幅を決める時", "make test を流す時", "英語と日本語の文書を揃える時"}[i]
			if _, err := b.Ingest(d); err != nil {
				t.Fatal(err)
			}
		}
		d := draft(source, "在庫")
		d.Kind, d.Lesson, d.AppliesTo = c.kind, "倉庫にある物の数。帳簿の数ではなく棚で数えた数を指す。", termArticleScene
		saved, err := b.Ingest(d)
		if err != nil {
			t.Fatal(err)
		}
		pages, delivery, err := b.RecallDetailed(termArticleRequest("在庫"))
		if err != nil {
			t.Fatal(err)
		}
		got := slices.ContainsFunc(pages, func(p Page) bool { return p.ID == saved.Page.ID })
		if got != c.want {
			t.Fatalf("kind %s: delivered=%v, want %v: %+v", c.kind, got, c.want, pages)
		}
		if c.want {
			state := ""
			for _, e := range delivery.Entries {
				if e.ID == saved.Page.ID {
					state = e.Retrieval
				}
			}
			if state != "candidate" {
				t.Fatalf("the delivery case does not record the term article as a candidate: %q", state)
			}
		}
	}
}

// wordStandsIn on its own: the boundary of each kind of word, and that a later place in the text can make up for an earlier one that is
// inside a longer word. (Through the gate the terms of the request also have to match, which already refuses most English cases; this
// pins the rule itself.)
func TestWordStandsInKeepsTheBoundaryOfEachKindOfWord(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       bool
	}{
		{"an api here", "api", true},
		{"apiの仕様", "api", true},
		{"the apis", "api", false},
		{"myapi", "api", false},
		{"api_v2", "api", false},
		{"api2", "api", false},
		{"apis and api", "api", true},
		{"apis and apis", "api", false},
		{"サーバ", "サーバ", true},
		{"サーバを直す", "サーバ", true},
		{"サーバ管理", "サーバ", true},
		{"サーバー", "サーバ", false},
		{"サーバーの", "バー", false},
		{"在庫管理", "在庫", true},
		{"新在庫", "在庫", true},
		{"在庫サーバー", "在庫サーバ", false},
		{"新在庫サーバの", "在庫サーバ", true},
		{"", "api", false},
	} {
		if got := wordStandsIn(c.text, c.word); got != c.want {
			t.Errorf("wordStandsIn(%q, %q) = %v, want %v", c.text, c.word, got, c.want)
		}
	}
}
