package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The command a notice names is the running binary's own path, quoted for a shell, taken from executablePath (the fidelity tests swap
// it for a fixed path: a notice that read os.Executable itself carried the length of the test binary's build folder into the bound).
func TestNoticeCommandNamesTheBinaryExecutablePathGivesQuotedForAShell(t *testing.T) {
	old := executablePath
	t.Cleanup(func() { executablePath = old })
	for _, c := range []struct{ path, want string }{
		{"/opt/shikii/bin/shikii", `'/opt/shikii/bin/shikii'`},
		{"/opt/it's here/shikii", `'/opt/it'\''s here/shikii'`},
	} {
		executablePath = func() (string, error) { return c.path, nil }
		if got := noticeCommand(); got != c.want {
			t.Errorf("the notice names %q for the binary %q, want %q", got, c.path, c.want)
		}
	}
	executablePath = func() (string, error) { return "", errors.New("no path") }
	if got := noticeCommand(); got != "shikii" {
		t.Errorf("a binary whose path is unknown is named plainly: got %q, want shikii", got)
	}
}

// Whatever the path of the test binary, a fidelity fixture names fidelityBinary in the notice its hook writes: without the swap the
// fidelity tests pass on a machine whose build folder is short and fail on one where it is long (84 characters of path and more), so
// nothing but this test fails on the machine where they pass.
func TestFidelityFixtureNamesAFixedBinaryWhateverThePathOfTheTestBinary(t *testing.T) {
	fidelityFixture(t)
	if got, want := noticeCommand(), "'"+fidelityBinary+"'"; got != want {
		t.Errorf("a fidelity fixture's notice names %s, want %s", got, want)
	}
}

// Every notice that names the binary takes its path from executablePath, quoted in one way (singleQuote), and names plain "shikii" when
// the path is unknown. A notice that read os.Executable itself carried the build folder of the test binary into the bound of a reply
// (the reason the fidelity tests swap executablePath), and a test could not name another binary for it.
func TestEveryNoticeThatNamesTheBinaryTakesItsPathFromExecutablePath(t *testing.T) {
	old := executablePath
	t.Cleanup(func() { executablePath = old })
	executablePath = func() (string, error) { return "/opt/it's here/shikii", nil }
	quoted := `'/opt/it'\''s here/shikii'`
	for name, c := range map[string]struct{ got, want string }{
		"noticeCommand":      {noticeCommand(), quoted},
		"reflectCLI":         {reflectCLI(), quoted + " reflect"},
		"variantsNotice":     {variantsNotice("spec", 3, "/p"), " " + quoted + " hook variants submit"},
		"wordingCheckNotice": {wordingCheckNotice(&tuneResult{SpecID: "spec"}, ""), " " + quoted + " "},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s does not name the binary executablePath gives: want %q in %q", name, c.want, c.got)
		}
	}
	executablePath = func() (string, error) { return "", errors.New("no path") }
	if got := reflectCLI(); got != "shikii reflect" {
		t.Errorf("reflectCLI with no path: got %q, want shikii reflect", got)
	}
	for name, got := range map[string]string{"variantsNotice": variantsNotice("spec", 3, "/p"), "wordingCheckNotice": wordingCheckNotice(&tuneResult{SpecID: "spec"}, "")} {
		if !strings.Contains(got, " shikii ") {
			t.Errorf("%s with no path does not name plain shikii: %q", name, got)
		}
	}
}

// The guard that keeps a test binary from starting real background processes asks the process itself (processExecutable), so a test
// that swaps executablePath for a fixed binary does not switch it off (the audit of the commits after 0.46.7 found that it did).
func TestTestBinaryGuardHoldsWhileExecutablePathIsSwapped(t *testing.T) {
	old := executablePath
	t.Cleanup(func() { executablePath = old })
	executablePath = func() (string, error) { return "/home/shikii/.local/bin/shikii", nil }
	if !runningAsTestBinary() {
		t.Error("a test binary must still be found to be one while executablePath names another binary")
	}
}

// processExecutable (uninstall.go) is the one place that asks the running binary's path from the system: it is the only file that may
// read os.Executable, once. Every other question about the binary goes through it (executablePath for a name shikii writes,
// processExecutable for the process itself). This is an allow list of one file, and the check reads the syntax, so an import under
// another name, a function value, a dot import, and the other ways to ask the same thing that this code base does not use today
// (os.Args[0], "/proc/self/exe", a go:linkname to os.Executable) are found too. It covers every non-test source file of the module's
// cmd and internal folders and the files at its top; a source in another module or in a generated file is out of its reach.

// filesAskingTheBinaryPath lists the files (name to source) outside the allowed one that ask for the path of the running binary, and
// the allowed one too when it asks more than once.
func filesAskingTheBinaryPath(t *testing.T, sources map[string]string, allowed string) []string {
	t.Helper()
	var found []string
	for name, src := range sources {
		file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ParseComments)
		if err != nil {
			t.Fatalf("%s does not parse: %v", name, err)
		}
		osName, dotImport := "", false
		for _, imp := range file.Imports {
			if imp.Path.Value != `"os"` {
				continue
			}
			switch {
			case imp.Name == nil:
				osName = "os"
			case imp.Name.Name == ".":
				dotImport = true
			case imp.Name.Name != "_":
				osName = imp.Name.Name
			}
		}
		isOS := func(e ast.Expr) bool { x, ok := e.(*ast.Ident); return ok && osName != "" && x.Name == osName }
		asks := 0
		if dotImport {
			asks++
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if x.Sel.Name == "Executable" && isOS(x.X) {
					asks++
				}
			case *ast.IndexExpr: // os.Args[0]
				if sel, ok := x.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Args" && isOS(sel.X) {
					if lit, ok := x.Index.(*ast.BasicLit); ok && lit.Value == "0" {
						asks++
					}
				}
			case *ast.BasicLit:
				if x.Kind == token.STRING && strings.Contains(x.Value, "/proc/self/exe") {
					asks++
				}
			}
			return true
		})
		for _, group := range file.Comments {
			for _, c := range group.List {
				if strings.HasPrefix(c.Text, "//go:linkname") && strings.Contains(c.Text, "os.Executable") {
					asks++
				}
			}
		}
		if (name == allowed && asks > 1) || (name != allowed && asks > 0) {
			found = append(found, name)
		}
	}
	sort.Strings(found)
	return found
}

func TestOnlyTheSeamReadsOSExecutable(t *testing.T) {
	// the negative examples: a reader in a file that is not the seam is found however it is written; a comment, another package's
	// Executable, and os.Args[1:] are not; the seam itself may ask once and not twice
	sample := map[string]string{
		"seam.go":     "package main\nimport \"os\"\nvar processExecutable = os.Executable\n",
		"seam2.go":    "package main\nimport \"os\"\nvar a = os.Executable\nfunc g() { _, _ = os.Executable() }\n",
		"call.go":     "package main\nimport \"os\"\nfunc f() { exe, _ := os.Executable(); _ = exe }\n",
		"value.go":    "package main\nimport \"os\"\nvar v = os.Executable\n",
		"alias.go":    "package main\nimport stdos \"os\"\nvar v = stdos.Executable\n",
		"dot.go":      "package main\nimport . \"os\"\nfunc g() { _, _ = Executable() }\n",
		"args.go":     "package main\nimport \"os\"\nvar a = os.Args[0]\n",
		"proc.go":     "package main\nimport \"os\"\nvar a, _ = os.Readlink(\"/proc/self/exe\")\n",
		"linkname.go": "package main\nimport _ \"unsafe\"\n//go:linkname exe os.Executable\nfunc exe() (string, error)\n",
		"comment.go":  "package main\n// it used to call os.Executable here\nfunc h() {}\n",
		"other.go":    "package main\nimport \"os\"\nvar a = os.Args[1:]\ntype x struct{ Executable int }\nfunc k(o x) int { return o.Executable }\n",
	}
	want := []string{"alias.go", "args.go", "call.go", "dot.go", "linkname.go", "proc.go", "seam2.go", "value.go"}
	if got := filesAskingTheBinaryPath(t, sample, "seam.go"); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("the check must find exactly %v in the sample, got %v", want, got)
	}
	twice := map[string]string{"seam.go": "package main\nimport \"os\"\nvar a = os.Executable\nvar b = os.Executable\n"}
	if got := filesAskingTheBinaryPath(t, twice, "seam.go"); len(got) != 1 {
		t.Fatalf("the allowed file may ask once, not twice: got %v", got)
	}
	sources := map[string]string{}
	for _, pattern := range []string{"*.go", "../../*.go", "../../cmd/*/*.go", "../../internal/*/*.go", "../../internal/*/*/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			abs, err := filepath.Abs(f) // the patterns overlap: one file, one key
			if err != nil {
				t.Fatal(err)
			}
			sources[abs] = string(b)
		}
	}
	if len(sources) < 50 {
		t.Fatalf("the check read only %d source files: its patterns no longer reach the code", len(sources))
	}
	seam, err := filepath.Abs("uninstall.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := filesAskingTheBinaryPath(t, sources, seam); len(got) > 0 {
		t.Errorf("only uninstall.go (processExecutable) may ask the system for the binary's path, once; these files ask it themselves: %v", got)
	}
}
