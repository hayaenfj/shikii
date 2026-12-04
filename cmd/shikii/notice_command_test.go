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
		{"/opt/it's here/shikii", `'/opt/it'"'"'s here/shikii'`},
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

// Every notice that names the binary takes its path from executablePath, quoted the way that notice has always quoted it, and names
// plain "shikii" when the path is unknown. A notice that read os.Executable itself carried the build folder of the test binary into
// the bound of a reply (the reason the fidelity tests swap executablePath), and a test could not name another binary for it.
func TestEveryNoticeThatNamesTheBinaryTakesItsPathFromExecutablePath(t *testing.T) {
	old := executablePath
	t.Cleanup(func() { executablePath = old })
	executablePath = func() (string, error) { return "/opt/it's here/shikii", nil }
	shellQuoted, plainQuoted := `'/opt/it'"'"'s here/shikii'`, `'/opt/it'\''s here/shikii'`
	for name, c := range map[string]struct{ got, want string }{
		"hookExe":            {hookExe(), plainQuoted},
		"reflectCLI":         {reflectCLI(), plainQuoted + " reflect"},
		"variantsNotice":     {variantsNotice("spec", 3, "/p"), " " + shellQuoted + " hook variants submit"},
		"wordingCheckNotice": {wordingCheckNotice(&tuneResult{SpecID: "spec"}, ""), " " + shellQuoted + " "},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s does not name the binary executablePath gives: want %q in %q", name, c.want, c.got)
		}
	}
	executablePath = func() (string, error) { return "", errors.New("no path") }
	if got := hookExe(); got != "shikii" {
		t.Errorf("hookExe with no path: got %q, want shikii", got)
	}
	if got := reflectCLI(); got != "'shikii' reflect" {
		t.Errorf("reflectCLI with no path: got %q, want 'shikii' reflect", got)
	}
	for name, got := range map[string]string{"variantsNotice": variantsNotice("spec", 3, "/p"), "wordingCheckNotice": wordingCheckNotice(&tuneResult{SpecID: "spec"}, "")} {
		if !strings.Contains(got, " shikii ") {
			t.Errorf("%s with no path does not name plain shikii: %q", name, got)
		}
	}
}

// executablePath is the one place that asks the running binary's path (os.Executable): every other file asks executablePath. This is an
// allow list (the file that holds the seam), so a new reader of os.Executable anywhere else fails here, however it is written: the
// check reads the syntax, so an import under another name, a function value, or a call in a comment-free one-liner is found too.

// filesReadingOSExecutable lists the files (name to source) outside the allowed one that use Executable of the os package, or import
// os so that its names are not written with a prefix (a dot import).
func filesReadingOSExecutable(t *testing.T, sources map[string]string, allowed string) []string {
	t.Helper()
	var found []string
	for name, src := range sources {
		if name == allowed {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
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
		reads := dotImport
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Executable" {
				if x, ok := sel.X.(*ast.Ident); ok && osName != "" && x.Name == osName {
					reads = true
				}
			}
			return !reads
		})
		if reads {
			found = append(found, name)
		}
	}
	sort.Strings(found)
	return found
}

func TestOnlyTheSeamReadsOSExecutable(t *testing.T) {
	// the negative examples: a reader in a file that is not the seam is found however it is written; a comment or another package's
	// Executable is not
	sample := map[string]string{
		"seam.go":    "package main\nimport \"os\"\nvar executablePath = os.Executable\n",
		"call.go":    "package main\nimport \"os\"\nfunc f() { exe, _ := os.Executable(); _ = exe }\n",
		"value.go":   "package main\nimport \"os\"\nvar v = os.Executable\n",
		"alias.go":   "package main\nimport stdos \"os\"\nvar v = stdos.Executable\n",
		"dot.go":     "package main\nimport . \"os\"\nfunc g() { _, _ = Executable() }\n",
		"comment.go": "package main\n// it used to call os.Executable here\nfunc h() {}\n",
		"other.go":   "package main\nimport \"os\"\nvar a = os.Args\ntype x struct{ Executable int }\nfunc k(o x) int { return o.Executable }\n",
	}
	want := []string{"alias.go", "call.go", "dot.go", "value.go"}
	if got := filesReadingOSExecutable(t, sample, "seam.go"); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("the check must find exactly %v in the sample, got %v", want, got)
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sources[f] = string(b)
	}
	if got := filesReadingOSExecutable(t, sources, "uninstall.go"); len(got) > 0 {
		t.Errorf("only uninstall.go (the seam executablePath) may read os.Executable; these files ask it themselves: %v", got)
	}
}
