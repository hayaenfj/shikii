package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Right before a command prints a file to standard output (PreToolUse Bash), a file that is binary or text in another encoding
// than UTF-8 gets one line of context; every other command gets nothing from this check.

// outputFixture is toolLessonFixture with files to print: a binary, Shift_JIS text, UTF-16 text, UTF-8 text (short, and longer
// than the sample so that the sample ends inside a character), and the same binary in a folder.
func outputFixture(t *testing.T) string {
	t.Helper()
	_, scope, _, _ := toolLessonFixture(t)
	files := map[string]string{
		"image.png":     "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00",
		"sjis.txt":      "\x93\xfa\x96\x7b\x8c\xea\n",
		"utf16.txt":     "\xff\xfea\x00b\x00",
		"utf8.txt":      "\xe6\x97\xa5\xe6\x9c\xac\xe8\xaa\x9e\n",
		"long-utf8.txt": strings.Repeat("\xe3\x81\x82", outputSample),
		"sub/image.png": "\x89PNG\x00",
		"empty.txt":     "",
	}
	for name, body := range files {
		file := filepath.Join(scope, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return scope
}

func TestToolOutputNoticeBeforePrintingBinaryOrOtherEncoding(t *testing.T) {
	scope := outputFixture(t)
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "out", "cwd": scope, "prompt": toolPrompt})
	for _, c := range []struct{ command, file, says string }{
		{"cat image.png", "image.png", "binary"},
		{"head -c 100 image.png", "image.png", "binary"},
		{"cat " + filepath.Join(scope, "image.png"), "image.png", "binary"},
		{"cat utf8.txt image.png", "image.png", "binary"},
		{"ls -la && cat image.png 2>/dev/null || true", "image.png", "binary"},
		{"FOO=1 /bin/cat image.png &", "image.png", "binary"},
		{"cd sub; cat " + filepath.Join(scope, "sub", "image.png"), "image.png", "binary"},
		{"cat sjis.txt", "sjis.txt", "not UTF-8 text"},
		{"tail -n 5 sjis.txt", "sjis.txt", "iconv -f <encoding> -t UTF-8"},
		{"cat utf16.txt", "utf16.txt", "iconv -f UTF-16 -t UTF-8"},
	} {
		out := toolHook(t, scope, "out", "", "Bash", map[string]any{"command": c.command})
		ctx := feedbackContext(t, out)
		if !strings.Contains(ctx, "prints ") || !strings.Contains(ctx, c.file+" to standard output") || !strings.Contains(ctx, c.says) {
			t.Fatalf("%q is about to print %s, and the context says %q:\n%s", c.command, c.file, c.says, out)
		}
	}
}

func TestToolOutputNoticeNothingElse(t *testing.T) {
	scope := outputFixture(t)
	runHook(t, "user-prompt-submit", map[string]any{"session_id": "quiet", "cwd": scope, "prompt": toolPrompt})
	for _, c := range []struct {
		tool  string
		input map[string]any
	}{
		{"Bash", map[string]any{"command": "cat utf8.txt"}},
		{"Bash", map[string]any{"command": "cat long-utf8.txt"}}, // the sample ends inside a character
		{"Bash", map[string]any{"command": "cat empty.txt"}},
		{"Bash", map[string]any{"command": "cat image.png > copy.png"}},
		{"Bash", map[string]any{"command": "cat image.png >> copy.png"}},
		{"Bash", map[string]any{"command": "cat image.png 1>copy.png"}},
		{"Bash", map[string]any{"command": "cat image.png &> copy.png"}},
		{"Bash", map[string]any{"command": "cat image.png | xxd | head"}},
		{"Bash", map[string]any{"command": "cat sjis.txt | iconv -f SHIFT_JIS -t UTF-8"}},
		{"Bash", map[string]any{"command": "size=$(cat image.png | wc -c)"}},
		{"Bash", map[string]any{"command": "x=$(cat image.png)"}},
		{"Bash", map[string]any{"command": "x=`cat image.png`"}},
		{"Bash", map[string]any{"command": "(cat image.png) > copy.png"}},
		{"Bash", map[string]any{"command": "xxd image.png"}},  // a program that is not on the list
		{"Bash", map[string]any{"command": "file image.png"}}, // the same
		{"Bash", map[string]any{"command": "iconv -f SHIFT_JIS -t UTF-8 sjis.txt"}},
		{"Bash", map[string]any{"command": `echo "cat image.png"`}}, // named only inside an argument
		{"Bash", map[string]any{"command": "cat missing.png"}},
		{"Bash", map[string]any{"command": "cat sub"}},                 // a folder
		{"Bash", map[string]any{"command": "cd sub && cat utf8.txt"}},  // after a cd a relative path is not this folder's file
		{"Bash", map[string]any{"command": "cd sub && cat image.png"}}, // the same, though the name is there too
		{"Bash", map[string]any{"command": "cat $FILE *.png ~/image.png"}},
		{"Bash", map[string]any{"command": "cat <<EOF\ncat image.png\nEOF"}}, // a line of a here-document
		{"Bash", map[string]any{"command": "ls # cat image.png"}},
		{"Read", map[string]any{"file_path": filepath.Join(scope, "image.png")}},
		{"Write", map[string]any{"file_path": filepath.Join(scope, "copy.png"), "command": "cat image.png"}},
	} {
		if out := toolHook(t, scope, "quiet", "", c.tool, c.input); out != "" {
			t.Fatalf("%s %v prints no binary and no text in another encoding, and gets nothing:\n%s", c.tool, c.input, out)
		}
	}
}

func TestOutputTrouble(t *testing.T) {
	for _, c := range []struct {
		sample string
		whole  bool
		want   string
	}{
		{"", true, ""},
		{"plain\n", true, ""},
		{"\xef\xbb\xbfwith a UTF-8 mark", true, ""},
		{"\x1b[31mred\x1b[0m\n", true, ""},
		{"a\x00b", true, "binary"},
		{"\xfe\xff\x00a", true, "utf16"},
		{"\xff\xfea\x00", true, "utf16"},
		{"caf\xe9\n", true, "encoding"},
		{"\xe3\x81\x82\xe3\x81", false, ""},        // cut inside a character by the end of the sample
		{"\xe3\x81\x82\xe3\x81", true, "encoding"}, // the whole file ends there
		{"\xe9 caf\xe3\x81", false, "encoding"},    // not UTF-8 earlier than the end
		{"caf\xe9", false, ""},                     // a last byte that may begin a character of UTF-8: not counted
		{"caf\x80", false, "encoding"},             // a last byte that begins none
	} {
		if got := outputTrouble([]byte(c.sample), c.whole); got != c.want {
			t.Fatalf("outputTrouble(%q, whole %v) = %q, want %q", c.sample, c.whole, got, c.want)
		}
	}
}

// The separators around each command decide whether its output is shown; shellSegments still returns the same words.
func TestShellCommandsSeparators(t *testing.T) {
	got := shellCommands("a x | b || c && d &> f; (e) `g`\nh |& i")
	want := []struct {
		word          string
		before, after byte
	}{{"a", 0, 'p'}, {"b", 'p', 'o'}, {"c", 'o', '&'}, {"d", '&', 'r'}, {">", 'r', ';'}, {"e", '(', ')'}, {"g", '`', '`'}, {"h", '\n', 'p'}, {"i", '&', 0}}
	if len(got) != len(want) {
		t.Fatalf("commands: %+v", got)
	}
	for i, w := range want {
		if got[i].words[0] != w.word || got[i].before != w.before || got[i].after != w.after {
			t.Fatalf("command %d: %+v, want %q between %q and %q", i, got[i], w.word, w.before, w.after)
		}
	}
}
