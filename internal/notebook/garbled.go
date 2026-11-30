package notebook

import (
	"strings"
	"unicode/utf8"
)

// Garbled is a text of a page that holds a character no one writes: what is left when bytes that were not text (a binary sent to
// standard output and captured) or text in another encoding were saved as the page. wiki lint lists them; nothing is refused or
// repaired, as only a reader can tell a broken text from one that quotes broken text on purpose.
//
// Only two kinds are listed, the ones no ordinary text holds. The shapes UTF-8 takes when it is read as Latin-1, Windows-1252 or
// Shift_JIS were also guessed at first (pairs of letters, three kanji), and two audits in a row found ordinary French and Japanese
// those guesses took for garbled text, while tightening them lost text that was garbled: the guesses were removed (0.45.1). Japanese
// read as Latin-1 is still found, by the control characters its bytes 80 to 9F become, and so is text an encoding could not hold,
// by the replacement character.
type Garbled struct {
	Page   string `json:"page"`
	Field  string `json:"field"`  // title, lesson, applies_to, scene, body or rationale
	Kind   string `json:"kind"`   // replacement-character or control-character
	Sample string `json:"sample"` // the text around the first such character
}

// garbledIn reports the kind of garbled text in s and where it first is, or "": the replacement character (U+FFFD), or a control
// character other than a tab and the ends of a line (U+0000 to U+001F, U+007F to U+009F).
func garbledIn(s string) (kind string, at int) {
	if at = strings.IndexRune(s, utf8.RuneError); at >= 0 {
		return "replacement-character", at
	}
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
