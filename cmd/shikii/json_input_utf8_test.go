package main

import (
	"strings"
	"testing"
)

// encoding/json reads a byte that is not UTF-8 as U+FFFD, without an error. An observation is a source that is kept as it was seen, so a record
// whose text had a latin-1 byte in it was saved as "caf�" and reported complete: the evidence was not what the agent had sent. The one reader
// of the JSON an agent sends now refuses input that is not UTF-8, and says where the first bad byte is.
func TestDecodeStrictObjectRefusesInputThatIsNotUTF8(t *testing.T) {
	for name, data := range map[string]string{
		"a latin-1 byte in a value": "{\"query\":\"caf\xe9 raw\"}",
		"a lone 0xff byte":          "{\"query\":\"a\xffb\"}",
		"a cut multibyte sequence":  "{\"query\":\"a\xe3\x81\"}",
		"a bad byte in a key":       "{\"qu\xe9ry\":\"x\"}",
	} {
		var req workRequest
		err, _ := decodeStrictObject([]byte(data), &req)
		if err == nil {
			t.Errorf("%s: the input is not UTF-8 and must be refused, got query=%q", name, req.Query)
			continue
		}
		if !strings.Contains(err.Error(), "UTF-8") || !strings.Contains(err.Error(), "byte") {
			t.Errorf("%s: the refusal must say it is not UTF-8 and where: %v", name, err)
		}
	}
	// the ordinary cases stay (a negative control): Japanese text, a byte order mark, and an escape
	for name, data := range map[string]string{
		"japanese text":         "{\"query\":\"\u65e5\u672c\u8a9e\"}",
		"a byte order mark":     "\xef\xbb\xbf{\"query\":\"x\"}",
		"an escaped code point": `{"query":"\u65e5"}`,
	} {
		var req workRequest
		if err, _ := decodeStrictObject([]byte(data), &req); err != nil || req.Query == "" {
			t.Errorf("%s is valid UTF-8 and must be read: %v %q", name, err, req.Query)
		}
	}
}
