package notebook

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// A term article is an article of kind fact whose title is one word (a word of this project: a kanji word for stock, a katakana word for a server, webhook). The title path of the automatic-delivery
// gate takes a one-word match only for a request of 2 content words or fewer, so a term in a long request never reached its article. termArticleStands is the
// extra path of that gate: when the word stands in the request, and the wiki does not use it everywhere, the article is a candidate whatever the length of the request.

// The kinds of letter that decide where a word ends in the request. They follow the split of searchTermsFor: Han, Hiragana and Katakana (with the long-vowel mark)
// end a word of other letters, and letters, digits and the underscore make one word.
const (
	runeOther = iota
	runeHan
	runeHiragana
	runeKatakana
	runeWord
)

func wordRuneKind(r rune) int {
	switch {
	case unicode.In(r, unicode.Han):
		return runeHan
	case unicode.In(r, unicode.Hiragana):
		return runeHiragana
	case unicode.In(r, unicode.Katakana) || r == '\u30fc': // the long-vowel mark has Script Common, so it is named, as searchTermsFor does
		return runeKatakana
	case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
		return runeWord
	}
	return runeOther
}

// termArticleWord is the word a title is, or "" when the title is not one word: in the form the search compares (searchText) without the spaces around it, either
// an identifier (3 or more letters, digits and underscores, with a letter in it) or a run of 2 or more kanji and katakana (the long-vowel mark included).
// A space, a symbol or a hiragana makes it more than one word.
func termArticleWord(title string) string {
	word := strings.TrimSpace(searchText(title))
	if isIdentifierTerm(word) {
		return word
	}
	if utf8.RuneCountInString(word) < 2 {
		return ""
	}
	for _, r := range word {
		if kind := wordRuneKind(r); kind != runeHan && kind != runeKatakana {
			return ""
		}
	}
	return word
}

// wordStandsIn reports whether word is in text as a word. A word of letters or of katakana must not go on into more letters or katakana of the same kind
// on either side (a katakana word without the long-vowel mark is not in the same word with it, api is not in apis), and a kanji word may have kanji next to it (a kanji word for stock is in the compound that begins with it). A word that begins or ends
// with another kind is looked at at each end by the kind of that end. Both strings are in the form searchText gives.
func wordStandsIn(text, word string) bool {
	first, firstSize := utf8.DecodeRuneInString(word)
	last, _ := utf8.DecodeLastRuneInString(word)
	firstKind, lastKind := wordRuneKind(first), wordRuneKind(last)
	for from := 0; from < len(text); {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return false
		}
		start := from + at
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[start+len(word):])
		if !continuesWord(firstKind, before) && !continuesWord(lastKind, after) {
			return true
		}
		from = start + firstSize
	}
	return false
}

// continuesWord reports whether r, next to an end of a word whose letter there is of kind, belongs to the same word. Kanji never continue a word (kanji words may be
// inside longer kanji words), and the end of the text (utf8.RuneError) is of no kind.
func continuesWord(kind int, r rune) bool {
	return kind != runeHan && wordRuneKind(r) == kind
}

// termArticleStands reports whether p is a term article whose word stands in the request (text in the form searchText gives): of kind fact, titled by one word,
// the word in the request as a word, and every term of the title in at most half of the pages of this wiki (inHalfOrFewer says so, so a word used all over the wiki does not
// deliver; the gate's rare is not used, because it counts every term of a wiki of one page as rare). titleTerms are the terms of the title as the gate split them.
func termArticleStands(p Page, titleTerms map[string]bool, text string, inHalfOrFewer func(string) bool) bool {
	if p.Kind != "fact" || len(titleTerms) == 0 {
		return false
	}
	word := termArticleWord(p.Title)
	if word == "" || !wordStandsIn(text, word) {
		return false
	}
	for term := range titleTerms {
		if !inHalfOrFewer(term) {
			return false
		}
	}
	return true
}
