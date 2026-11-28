package main

// hook tool-lesson also looks at what a command is about to print (PreToolUse Bash): a command that prints a file to standard
// output whose first bytes are binary, or text in another encoding than UTF-8, gets one line of context that says so and names the
// command to use instead. The agent would otherwise read unreadable bytes or garbled characters as the file's content. It reads the
// command and the first bytes of the files it names, calls no model, keeps nothing, and only adds context: the command still runs.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// outputPrinters are the programs that print the files they are given to standard output as they are (an allowlist: a program not
// listed here, such as xxd, file, strings or iconv, is never looked at).
var outputPrinters = map[string]bool{"cat": true, "head": true, "tail": true, "less": true, "more": true, "bat": true, "nl": true}

var (
	stdoutRedirect = regexp.MustCompile(`^[1&]?>`)       // > out, >> out, 1> out, &> out, >&2: standard output goes elsewhere
	otherRedirect  = regexp.MustCompile(`^[0-9]*[<>]`)   // 2> err, < in: not a file the program prints by name
	bareRedirect   = regexp.MustCompile(`^[0-9]*[<>]+$`) // the operator alone: its file is the next word
)

// outputSample is how much of a file is read to tell what it holds.
const outputSample = 8 << 10

// printedFiles are the files a command line prints to standard output by name, as the agent wrote them: the word arguments of an
// outputPrinters program whose output is not piped, redirected or captured ($(...), backticks, a subshell). A word with a
// variable, a glob or a ~ is not a path that can be read here. relative says whether relative paths can be trusted: not after a cd.
func printedFiles(command string) (files []string, relative bool) {
	relative = true
	for _, c := range shellCommands(readablePart(command)) {
		words := c.words
		for len(words) > 0 && assignment.MatchString(words[0]) {
			words = words[1:]
		}
		if len(words) == 0 {
			continue
		}
		switch words[0] {
		case "cd", "pushd", "popd":
			relative = false
		}
		shown := strings.IndexByte("\x00;&\no", c.after) >= 0 && strings.IndexByte("\x00;&\nop", c.before) >= 0
		if !shown || !outputPrinters[path.Base(words[0])] {
			continue
		}
		var named []string
		redirected := false
		for i := 1; i < len(words); i++ {
			w := words[i]
			switch {
			case stdoutRedirect.MatchString(w):
				redirected = true
			case otherRedirect.MatchString(w):
				if bareRedirect.MatchString(w) {
					i++
				}
			case strings.HasPrefix(w, "-") || strings.ContainsAny(w, "$*?[~"):
			default:
				named = append(named, w)
			}
		}
		if !redirected {
			files = append(files, named...)
		}
	}
	return files, relative
}

// outputTrouble says what the first bytes of a file are when they are not UTF-8 text: "binary" (a NUL byte), "utf16" (the byte
// order mark of UTF-16) or "encoding" (bytes that are not UTF-8, as Shift_JIS, EUC-JP or Latin-1 text has), and "" for UTF-8 text.
// whole says the sample is the whole file; otherwise a character cut by the end of the sample is not counted.
func outputTrouble(sample []byte, whole bool) string {
	if bytes.HasPrefix(sample, []byte{0xFF, 0xFE}) || bytes.HasPrefix(sample, []byte{0xFE, 0xFF}) {
		return "utf16"
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return "binary"
	}
	for i := len(sample) - 1; !whole && i >= 0 && i > len(sample)-utf8.UTFMax; i-- {
		if utf8.RuneStart(sample[i]) {
			if !utf8.FullRune(sample[i:]) {
				sample = sample[:i] // the beginning of a character whose rest is past the sample
			}
			break
		}
	}
	if !utf8.Valid(sample) {
		return "encoding"
	}
	return ""
}

// fileTrouble is outputTrouble of a regular file's first bytes, and "" for anything that cannot be read as one (a folder, a
// device, a pipe, a file that is not there).
func fileTrouble(file string) string {
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	sample, err := io.ReadAll(io.LimitReader(f, outputSample))
	if err != nil {
		return ""
	}
	return outputTrouble(sample, int64(len(sample)) >= info.Size())
}

// toolOutputNotice is the line for a Bash call that is about to print a binary file or a file in another encoding than UTF-8 to
// standard output (the first such file the command names), or "".
func toolOutputNotice(in *hookInput) string {
	if in.ToolName != "Bash" {
		return ""
	}
	var input struct {
		Command string `json:"command"`
	}
	if json.Unmarshal(in.ToolInput, &input) != nil {
		return ""
	}
	files, relative := printedFiles(cut(input.Command, toolLessonCommandMax))
	for _, name := range files {
		file := name
		if !filepath.IsAbs(file) {
			if !relative || in.CWD == "" {
				continue
			}
			file = filepath.Join(in.CWD, file)
		}
		shown := cut(name, 200)
		switch fileTrouble(file) {
		case "binary":
			return "shikii: this command prints " + shown + " to standard output, and the file is binary (a NUL byte in its first bytes), not text: the output would be unreadable bytes, not its content. To look at it, use `file`, `xxd <file> | head` or `strings`, or open an image or a PDF with the tool that reads files. To pass it on, redirect it to a file or pipe it to the program that reads it."
		case "utf16":
			return "shikii: this command prints " + shown + " to standard output, and the file is UTF-16 text (its byte order mark), not UTF-8: it would be read as garbled characters. Read it through `iconv -f UTF-16 -t UTF-8 <file>`."
		case "encoding":
			return "shikii: this command prints " + shown + " to standard output, and the file is not UTF-8 text (its first bytes are in another encoding, such as Shift_JIS, EUC-JP or Latin-1): it would be read as garbled characters. Find the encoding with `file -I <file>` (`file -i` on Linux) and read it through `iconv -f <encoding> -t UTF-8 <file>`."
		}
	}
	return ""
}
