package notebook

import (
	"strings"
	"testing"
)

// wiki lint lists the texts of pages that hold a character no one writes, and nothing else: no ordinary text of any language is listed.
func TestGarbledIn(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"", ""},
		{"plain text, with tabs\tand\r\nlines", ""},
		{"\u65e5\u672c\u8a9e\u306e\u6587\u7ae0\u3068 caf\u00e9, \u00e3 and \u00c9cole", ""},
		{"S\u00e3o Paulo \u00e9 \u201cgrande\u201d", ""},
		{"Il a d\u00e9cid\u00e9\u00a0! C'est l'\u00e9t\u00e9\u00a0; le caf\u00e9\u00a0?", ""},
		{"Il a dit \u00ab\u00a0c\u2019est pass\u00e9\u00a0\u00bb, puis \u00ab\u00a0termin\u00e9\u00a0\u00bb, enfin \u00ab\u00a0r\u00e9gl\u00e9\u00a0\u00bb.", ""},
		{"the caf\u00e9\u2019s menu, the caf\u00e9\u2019s door, the caf\u00e9\u2019s cat", ""},
		{"\u201cCaf\u00e9\u201d \u2014 \u201cOl\u00e9\u201d \u2014 \u201cR\u00e9sum\u00e9\u201d\u2026 \u00e9\u2014 \u00e9\u2026", ""},
		{"\u7cf8\u306e\u7e3a\u308c\u3092\u89e3\u304f\u3002\u8a71\u304c\u7e3a\u308c\u308b\u3002\u8db3\u304c\u7e3a\u308c\u305f\u3002", ""},
		{"\u8a71\u306f\u7e3a\u308c\u306b\u7e3a\u308c\u3001\u7e3a\u308c\u305f\u7cf8\u306e\u3088\u3046\u3060\u3063\u305f\u3002", ""},
		{"Ti\u1ebfng Vi\u1ec7t, \u0395\u03bb\u03bb\u03b7\u03bd\u03b9\u03ba\u03ac, \u043a\u0438\u0440\u0438\u043b\u043b\u0438\u0446\u0430, \ud55c\uad6d\uc5b4", ""},
		{"cut \ufffd here", "replacement-character"},
		{"a\x00b", "control-character"},
		{"red \x1b[31m", "control-character"},
		{"del \x7f here", "control-character"},
		{"c1 \u0085 here", "control-character"},
		{"\u00e6\u0097\u00a5\u00e6\u009c\u00ac\u00e8\u00aa\u009e", "control-character"}, // Japanese saved through Latin-1: the continuation bytes 80 to 9F are control characters
		{"\u00e3\u0081\u201a\u00e3\u0081\u201e\u00e3\u0081\u2020", "control-character"}, // kana saved through Windows-1252: the byte 81 has no character there and stays a control character
		{"\ufffd\u0085", "replacement-character"},                                       // the replacement character is named first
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
	if g.Page != bad.Page.ID || g.Field != "body" || g.Kind != "control-character" || !strings.Contains(g.Sample, "\u00e3\u0081\u201a") || !strings.HasSuffix(g.Sample, " after") || len(g.Sample) > 200 {
		t.Fatalf("the entry names the page, the field, the kind and the text around it: %+v", g)
	}
}
