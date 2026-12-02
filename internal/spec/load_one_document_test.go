package spec

import (
	"os"
	"strings"
	"testing"
)

// A spec file is one YAML document. Load read the first one and accepted the file; Save rewrote the file from that first document and wrote
// nothing of a second one, so calibrate --write (or tune) silently deleted what followed a "---" line.
func TestLoadAndSaveRefuseAFileWithASecondYAMLDocument(t *testing.T) {
	two := twoRungSpec + "---\nid: second\ntype: noul\n"
	path := writeSpecFile(t, two)
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "more than one YAML document") {
		t.Fatalf("a file with two documents must be refused by Load, got %v", err)
	}

	// a file that gets its second document after it was loaded is refused by Save, and is left as it is
	path = writeSpecFile(t, twoRungSpec)
	s := mustLoadSpec(t, path)
	if err := os.WriteFile(path, []byte(two), 0o644); err != nil {
		t.Fatal(err)
	}
	s.PutCalibration(line("model-a", s.Hash(), 1))
	if err := s.Save(); err == nil || !strings.Contains(err.Error(), "more than one YAML document") {
		t.Fatalf("Save must refuse to rewrite a file whose second document it would drop, got %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != two {
		t.Fatalf("a refused Save leaves the file as it was:\n%s", got)
	}

	// the ordinary forms stay (a negative control): a leading "---", a trailing "---" with nothing after it, and a comment after it
	for name, src := range map[string]string{
		"a leading marker":   "---\n" + twoRungSpec,
		"a trailing marker":  twoRungSpec + "---\n",
		"a trailing comment": twoRungSpec + "---\n# nothing more\n",
		"the end marker":     twoRungSpec + "...\n",
	} {
		if _, err := Load(writeSpecFile(t, src)); err != nil {
			t.Errorf("%s: a single document must load: %v", name, err)
		}
	}
}
