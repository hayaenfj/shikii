package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Japanese documents keep no half-width space between Japanese and an ASCII letter or digit (the style guide of the documents; the
// Japanese screen text follows the same rule in web/scripts/test-i18n.mjs). The check reads Markdown prose only. It skips fenced blocks,
// the inside of inline code, link targets, bare URLs, html tags (but it reads the text of alt and title attributes) and the number that
// starts a heading ("2.1 ..."). An inline code and a link target count as one ASCII letter, so a space between them and Japanese is found.
const jaDocKana = `\x{3040}-\x{30ff}\x{4e00}-\x{9fff}`

var (
	jaDocSpaceAfterJapanese  = regexp.MustCompile(`[` + jaDocKana + `] +[A-Za-z0-9]`)
	jaDocSpaceBeforeJapanese = regexp.MustCompile(`[A-Za-z0-9%] +[` + jaDocKana + `]`)
	jaDocHeadingNumber       = regexp.MustCompile(`^#{1,6} +[0-9]+(?:\.[0-9]+)*\.? +`)
	jaDocLinkTarget          = regexp.MustCompile(`\]\([^)\s]*\)`)
	jaDocBareURL             = regexp.MustCompile(`https?://[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+`)
	jaDocHTMLTag             = regexp.MustCompile(`<[A-Za-z/!][^>]*>`)
	jaDocAltOrTitle          = regexp.MustCompile(`(?:alt|title)="([^"]*)"`)
)

// blankInlineCode replaces each inline code span (a run of N backticks closed by a run of exactly N backticks) with one letter.
func blankInlineCode(line string) string {
	var out strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '`' {
			out.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		end := -1
		for k := j; k < len(line); {
			if line[k] != '`' {
				k++
				continue
			}
			m := k
			for m < len(line) && line[m] == '`' {
				m++
			}
			if m-k == j-i {
				end = m
				break
			}
			k = m
		}
		if end < 0 {
			out.WriteString(line[i:j])
			i = j
			continue
		}
		out.WriteByte('x')
		i = end
	}
	return out.String()
}

// japaneseDocSpaces returns the places in the prose of a Markdown document where a space stands between Japanese and an ASCII letter or digit.
func japaneseDocSpaces(doc string) []string {
	var found []string
	fence := ""
	for _, line := range strings.Split(doc, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if len(line)-len(trimmed) <= 3 && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			mark := trimmed[:1]
			run := len(trimmed) - len(strings.TrimLeft(trimmed, mark))
			if fence == "" {
				fence = strings.Repeat(mark, run)
			} else if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, mark) == "" {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		prose := blankInlineCode(line)
		var texts []string
		for _, m := range jaDocAltOrTitle.FindAllStringSubmatch(prose, -1) {
			texts = append(texts, m[1])
		}
		prose = jaDocHTMLTag.ReplaceAllString(prose, "x")
		prose = jaDocLinkTarget.ReplaceAllString(prose, "]x")
		prose = jaDocBareURL.ReplaceAllString(prose, "x")
		prose = jaDocHeadingNumber.ReplaceAllString(prose, "# ")
		texts = append(texts, prose)
		for _, text := range texts {
			for _, re := range []*regexp.Regexp{jaDocSpaceAfterJapanese, jaDocSpaceBeforeJapanese} {
				for _, loc := range re.FindAllStringIndex(text, -1) {
					found = append(found, text[loc[0]:loc[1]])
				}
			}
		}
	}
	return found
}

// The Japanese documents kept in Git. docs/shikii-for-beginners.ja.md is not (.gitignore), so it is left out.
func japaneseDocFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, pattern := range []string{"docs/*.ja.md", "docs/audits/*.ja.md", "docs/examples/*.ja.md", "integrations/*.ja.md", "CHANGELOG_ja.md", "docs/readme/README_ja.md"} {
		matches, err := filepath.Glob(filepath.Join("..", "..", pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range matches {
			if filepath.Base(m) != "shikii-for-beginners.ja.md" {
				files = append(files, m)
			}
		}
	}
	return files
}

func TestJapaneseDocumentsKeepNoSpaceBetweenJapaneseAndAscii(t *testing.T) {
	files := japaneseDocFiles(t)
	if len(files) < 15 {
		t.Fatalf("the check found only %d Japanese documents: its patterns no longer reach them", len(files))
	}
	for _, file := range files {
		if found := japaneseDocSpaces(string(mustRead(t, file))); len(found) > 0 {
			if len(found) > 5 {
				found = found[:5]
			}
			t.Errorf("%s has a space between Japanese and ASCII letters or digits (first %d): %q", file, len(found), found)
		}
	}
}

// The negative cases of the check above: a space is found after Japanese, before Japanese, next to an inline code or a link, and in an
// alt text. It is not found in a fenced block (also a longer one), in an inline code, in a link target, in a bare URL, after a heading
// number, or between two ASCII words.
func TestJapaneseDocumentSpaceCheckFailsWhereItMust(t *testing.T) {
	const nihongo, ga = "\u65e5\u672c\u8a9e", "\u304c"
	for _, c := range []struct {
		name, doc string
		want      int
	}{
		{"after Japanese", nihongo + " AI", 1},
		{"before Japanese", "AI " + ga, 1},
		{"before a digit", nihongo + " 12", 1},
		{"after a percent", "70% " + ga, 1},
		{"next to an inline code", ga + " `x` " + ga, 2},
		{"after a link", "[" + nihongo + "](a.md) " + ga, 1},
		{"in an alt text", `<img alt="` + nihongo + ` AI" width="1">`, 1},
		{"in a fenced block", "```\n" + nihongo + " AI\n```", 0},
		{"in a longer fence", "````\n```\n" + nihongo + " AI\n````", 0},
		{"in an inline code", ga + "`a " + nihongo + " AI b`", 0},
		{"in a link target", "[" + nihongo + "](a.md#ab)" + ga, 0},
		{"next to a bare URL", nihongo + " https://example.com/a", 1},
		{"in a bare URL", nihongo + "https://example.com/a-b" + ga, 0},
		{"after a heading number", "### 2.1 " + nihongo, 0},
		{"two ASCII words", "The AI answers", 0},
		{"no space", "AI" + ga, 0},
	} {
		if got := len(japaneseDocSpaces(c.doc)); got != c.want {
			t.Errorf("%s: found %d places, want %d", c.name, got, c.want)
		}
	}
}
