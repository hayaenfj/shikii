package notebook

import (
	"strings"
	"testing"
)

// wiki lint lists the texts of pages that look garbled, and nothing else: ordinary Japanese, English and other languages are not.
func TestGarbledIn(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"", ""},
		{"plain text, with tabs\tand\r\nlines", ""},
		{"\u65e5\u672c\u8a9e\u306e\u6587\u7ae0\u3068 caf\u00e9, \u00e3 and \u00c9cole", ""}, // Japanese, and one or two letters that begin a pair
		{"S\u00e3o Paulo \u00e9 \u201cgrande\u201d", ""},
		{"\u7e67 is one kanji, \u7e5d another", ""},
		{"cut \ufffd here", "replacement-character"},
		{"a\x00b", "control-character"},
		{"red \x1b[31m", "control-character"},
		{"c1 \u0085 here", "control-character"},
		{"\u00e3\u0081\u201a\u00e3\u0081\u201e\u00e3\u0081\u2020", "utf8-read-as-latin1"},    // three kana saved through Windows-1252
		{"\u00e6\u0097\u00a5\u00e6\u009c\u00ac\u00e8\u00aa\u009e", "utf8-read-as-latin1"},    // through Latin-1: the continuation bytes are control characters too, and the pairs are named first
		{"\u00c3\u00a9t\u00c3\u00a9 \u00c3\u00a0 la", "utf8-read-as-latin1"},                 // French saved through Latin-1
		{"\u7e3a\u3084\uff4a\u7e3a\u7e67\u7e5d\uff6b\u7e67\uff64", "utf8-read-as-shift-jis"}, // kana saved through Shift_JIS
	} {
		if got, _ := garbledIn(c.text); got != c.want {
			t.Fatalf("garbledIn(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

func TestLintListsGarbledTextWithoutAnIssue(t *testing.T) {
	b := Book{Root: t.TempDir(), Scope: "/project"}
	clean, err := b.Ingest(draft(seed(t, b, 1), "A clean page"))
	if err != nil {
		t.Fatal(err)
	}
	d := draft(seed(t, b, 2), "A page saved through another encoding")
	body := strings.Repeat("ordinary words ", 10) + "\u00e3\u0081\u201a\u00e3\u0081\u201e\u00e3\u0081\u2020 after"
	d.Body = &body
	bad, err := b.Ingest(d)
	if err != nil {
		t.Fatal(err)
	}
	report, err := b.Lint()
	if err != nil || len(report.Issues) != 0 {
		t.Fatalf("garbled text is listed, not an issue that stops a save: %+v %v", report.Issues, err)
	}
	if len(report.Garbled) != 1 {
		t.Fatalf("only the garbled page is listed (the clean one is %s): %+v", clean.Page.ID, report.Garbled)
	}
	g := report.Garbled[0]
	if g.Page != bad.Page.ID || g.Field != "body" || g.Kind != "utf8-read-as-latin1" || !strings.Contains(g.Sample, "\u00e3\u0081\u201a") || !strings.HasSuffix(g.Sample, " after") || len(g.Sample) > 200 {
		t.Fatalf("the entry names the page, the field, the kind and the text around it: %+v", g)
	}
}
