package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// filepath.Glob reads the whole path it is given as a pattern. A project kept in a folder with [ or \ in its name (proj[1]/.shikii)
// matched nothing (status said "no records", gc removed nothing, "proj[x" was a syntax error; a name with only * or ? matched itself), and
// 22 places listed their files that way.
// store.GlobIn lists one folder as a plain path and takes a pattern for the names only. No shipped code may refer to filepath.Glob;
// this test reads the syntax of every shipped Go file, so a different local name for the package, a dot import or a function value is
// found too (a test of the call's spelling would miss them).
func TestNoCodeCallsFilepathGlob(t *testing.T) {
	root := filepath.Join("..", "..")
	var hits []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".shikii", ".claude", "node_modules", "web":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hits = append(hits, globReferences(t, path, string(src))...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 0 {
		t.Fatalf("filepath.Glob reads the folder's own name as a pattern; use store.GlobIn(dir, pattern):\n%s", strings.Join(hits, "\n"))
	}
}

// globReferences lists where src refers to Glob of the package path/filepath, under whatever local name it was imported.
func globReferences(t *testing.T, name, src string) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	local := map[string]bool{}
	dot := false
	for _, imp := range file.Imports {
		if strings.Trim(imp.Path.Value, `"`) != "path/filepath" {
			continue
		}
		switch {
		case imp.Name == nil:
			local["filepath"] = true
		case imp.Name.Name == ".":
			dot = true
		case imp.Name.Name != "_":
			local[imp.Name.Name] = true
		}
	}
	var hits []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && local[id.Name] && x.Sel.Name == "Glob" {
				hits = append(hits, fset.Position(x.Pos()).String())
			}
		case *ast.Ident:
			if dot && x.Name == "Glob" && x.Obj == nil {
				hits = append(hits, fset.Position(x.Pos()).String())
			}
		}
		return true
	})
	return hits
}

// The negative examples: the reference is found however it is written, and the replacement is not taken for it.
func TestTheFilepathGlobCheckFindsEveryWayToReachIt(t *testing.T) {
	for name, src := range map[string]string{
		"plain call":     "package p\nimport \"path/filepath\"\nfunc f() { filepath.Glob(\"x\") }\n",
		"another name":   "package p\nimport fp \"path/filepath\"\nfunc f() { _ = fp.Glob }\n",
		"function value": "package p\nimport \"path/filepath\"\nvar g = filepath.Glob\n",
		"dot import":     "package p\nimport . \"path/filepath\"\nfunc f() { Glob(\"x\") }\n",
	} {
		if hits := globReferences(t, "x.go", src); len(hits) != 1 {
			t.Errorf("%s: want 1 hit, got %v", name, hits)
		}
	}
	for name, src := range map[string]string{
		"the replacement":      "package p\nimport \"github.com/hayaenfj/shikii/internal/store\"\nfunc f() { store.GlobIn(\"d\", \"*.md\") }\n",
		"another package":      "package p\nimport \"io/fs\"\nfunc f() { fs.Glob(nil, \"x\") }\n",
		"a local named Glob":   "package p\nimport \"path/filepath\"\nfunc Glob() {}\nfunc f() { Glob(); filepath.Join() }\n",
		"a method called Glob": "package p\nimport \"path/filepath\"\nfunc f(x interface{ Glob() }) { x.Glob(); filepath.Join() }\n",
	} {
		if hits := globReferences(t, "x.go", src); len(hits) != 0 {
			t.Errorf("%s: must not be found, got %v", name, hits)
		}
	}
}
