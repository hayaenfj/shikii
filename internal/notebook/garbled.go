package notebook

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Garbled is a text of a page that holds characters no one wrote: what is left when bytes that were not text (a binary sent to
// standard output and captured) or text in another encoding were saved as the page. wiki lint lists them; nothing is refused or
// repaired, as only a reader can tell a broken text from one that quotes broken text on purpose.
type Garbled struct {
	Page   string `json:"page"`
	Field  string `json:"field"`  // title, lesson, applies_to, scene, body or rationale
	Kind   string `json:"kind"`   // replacement-character, control-character, utf8-read-as-latin1 or utf8-read-as-shift-jis
	Sample string `json:"sample"` // the text around the first such character
}

// continuationShown is what a continuation byte of UTF-8 (80 to BF) is shown as when read as Latin-1 or Windows-1252.
const continuationShown = "[\u0080-\u00bf\u20ac\u201a\u0192\u201e\u2026\u2020\u2021\u02c6\u2030\u0160\u2039\u0152\u017d\u2018\u2019\u201c\u201d\u2022\u2013\u2014\u02dc\u2122\u0161\u203a\u0153\u017e\u0178]"

var (
	// UTF-8 read as Latin-1 or Windows-1252: a lead byte shown as a letter, followed by every continuation byte of its character. A
	// two-byte character (C2 or C3) is a pair; a three-byte one (E3 to E9, as all of Japanese) is the letter and two more. One such
	// letter before a single no-break space, quote, dash or ellipsis is ordinary writing (French, a typographic apostrophe) and is not counted.
	latin1Pair = regexp.MustCompile("[\u00c2\u00c3]" + continuationShown + "|[\u00e3-\u00e9]" + continuationShown + "{2}")
	// UTF-8 read as Shift_JIS: the bytes E3 81, E3 82 and E3 83, which begin every kana, are shown as these three kanji. In garbled
	// text they stand at most two characters apart, kana after kana; a word written with one of them, used three times in a text, does not.
	shiftJISRun = regexp.MustCompile("(?s)[\u7e3a\u7e67\u7e5d].{0,2}[\u7e3a\u7e67\u7e5d].{0,2}[\u7e3a\u7e67\u7e5d]")
)

// garbledPairs is how many such characters read as Latin-1 make a text garbled: one or two can be a word of a language that writes them.
const garbledPairs = 3

// garbledIn reports the kind of garbled text in s and where it first is, or "".
func garbledIn(s string) (kind string, at int) {
	if at = strings.IndexRune(s, utf8.RuneError); at >= 0 {
		return "replacement-character", at
	}
	if found := latin1Pair.FindAllStringIndex(s, garbledPairs); len(found) == garbledPairs {
		return "utf8-read-as-latin1", found[0][0]
	}
	if found := shiftJISRun.FindStringIndex(s); found != nil {
		return "utf8-read-as-shift-jis", found[0]
	}
	// after the pairs: text read as Latin-1 holds control characters too (the bytes 80 to 9F), and the pairs say more about it
	for i, r := range s {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r >= 0x7f && r <= 0x9f {
			return "control-character", i
		}
	}
	return "", 0
}

// garbledSample is up to 20 characters before and 40 from the place found.
func garbledSample(s string, at int) string {
	start := at
	for n := 0; n < 20 && start > 0; n++ {
		_, size := utf8.DecodeLastRuneInString(s[:start])
		start -= size
	}
	end := at
	for n := 0; n < 40 && end < len(s); n++ {
		_, size := utf8.DecodeRuneInString(s[end:])
		end += size
	}
	return s[start:end]
}

// garbledTexts lists the garbled texts of the pages, in page order and then in the order of the fields.
func garbledTexts(pages []Page) []Garbled {
	var out []Garbled
	for _, p := range pages {
		for _, f := range []struct{ name, text string }{{"title", p.Title}, {"lesson", p.Lesson}, {"applies_to", p.AppliesTo}, {"scene", p.Scene}, {"body", p.Body}, {"rationale", p.Rationale}} {
			if kind, at := garbledIn(f.text); kind != "" {
				out = append(out, Garbled{Page: p.ID, Field: f.name, Kind: kind, Sample: garbledSample(f.text, at)})
			}
		}
	}
	return out
}
