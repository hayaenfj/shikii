package notebook

import (
	"testing"
)

// A search of a word of one kanji finds no article, even one titled by that kanji, and the miss it records never closes.
func TestSingleKanjiSearch(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/work/hunt-c"}
	ingestForSearch(t, b, "\u578b", "\u578b\u306f\u691c\u67fb\u3067\u6c7a\u3081\u308b", "\u578b")
	ingestForSearch(t, b, "other page", "unrelated words here", "unrelated")
	v, err := b.QueryPage("\u578b", "")
	if err != nil {
		t.Fatal(err)
	}
	if v.Search == nil || v.Search.Total == 0 {
		t.Errorf("search of one kanji found nothing although an article is titled by it: total=%v", v.Search)
	}
}
