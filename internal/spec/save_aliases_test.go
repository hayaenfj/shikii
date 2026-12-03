package spec

import (
	"encoding/base64"
	"os"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func readText(t *testing.T, path string) string {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// An alias outside the candidates that points to an anchor inside them: the candidates are written again from their values and the anchor goes
// with the old block, so the alias is written as the value it pointed to. Otherwise the saved spec cannot be read ("unknown anchor").
func TestSaveWritesAnAliasThatPointsIntoTheReplacedCandidatesAsWhatItPointsTo(t *testing.T) {
	path := writeSpecFile(t, staleCopySpec+"variants:\n  - name: v1\n    question: &vq Does it ask?\nx-note: *vq\n")
	s := mustLoadSpec(t, path)
	s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got := readText(t, path)
	if _, err := Load(path); err != nil {
		t.Fatalf("the saved spec must be readable: %v\n%s", err, got)
	}
	if !strings.Contains(got, "x-note: Does it ask?") || !strings.Contains(got, "v2") {
		t.Fatalf("the alias is written as what it pointed to, and the candidate is added:\n%s", got)
	}
}

// The same for the calibration block, which is replaced on every save.
func TestSaveWritesAnAliasThatPointsIntoTheReplacedCalibrationAsWhatItPointsTo(t *testing.T) {
	path := writeSpecFile(t, staleCopySpec+"calibration:\n  - model: &cm first\n    spec_hash: h\n    method: platt\n    temperature: 1\n    n: 2\n    fitted_at: \"2026-11-09\"\nx-note: *cm\n")
	s := mustLoadSpec(t, path)
	s.PutCalibration(Calibration{Model: "second", SpecHash: s.Hash(), Method: "platt", Temperature: 1, N: 2, FittedAt: "2026-11-10"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got := readText(t, path)
	again, err := Load(path)
	if err != nil {
		t.Fatalf("the saved spec must be readable: %v\n%s", err, got)
	}
	if !strings.Contains(got, "x-note: first") || len(again.Calibration) != 2 {
		t.Fatalf("the alias is written as what it pointed to, and both lines stay: %d lines\n%s", len(again.Calibration), got)
	}
}

// When the candidates are cleared the key and its value both go, so an alias that points to an anchor on the key or inside the value must be
// written as what it pointed to as well.
func TestSaveWritesAnAliasThatPointsIntoClearedCandidatesAsWhatItPointsTo(t *testing.T) {
	path := writeSpecFile(t, staleCopySpec+"&vk variants:\n  - name: v1\n    question: &vq Does it ask?\nx-key: *vk\nx-note: *vq\n")
	s := mustLoadSpec(t, path)
	s.Variants = nil
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got := readText(t, path)
	if _, err := Load(path); err != nil {
		t.Fatalf("the saved spec must be readable: %v\n%s", err, got)
	}
	if strings.Contains(got, "v1") || !strings.Contains(got, "x-key: variants") || !strings.Contains(got, "x-note: Does it ask?") {
		t.Fatalf("the candidates are gone and the aliases keep their values:\n%s", got)
	}
}

// A key that is an alias, or has a tag, is the key it stands for: `*calibration : keep` (the key "note") is not the calibration block, and
// `!!binary <calibration>` is.
func TestSaveJudgesAKeyByWhatItStandsFor(t *testing.T) {
	t.Run("an alias key is the key its anchor sits on", func(t *testing.T) {
		path := writeSpecFile(t, staleCopySpec+"x-key: &calibration note\n*calibration : keep\n")
		s := mustLoadSpec(t, path)
		s.PutCalibration(Calibration{Model: "m", SpecHash: s.Hash(), Method: "platt", Temperature: 1, N: 2, FittedAt: "2026-11-10"})
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		got := readText(t, path)
		again, err := Load(path)
		if err != nil {
			t.Fatalf("the saved spec must be readable: %v\n%s", err, got)
		}
		if len(again.Calibration) != 1 || !strings.Contains(got, "keep") {
			t.Fatalf("the calibration is its own key and the person's key keeps its value: %d lines\n%s", len(again.Calibration), got)
		}
	})
	t.Run("a tagged key is the key it decodes to", func(t *testing.T) {
		tagged := "!!binary " + base64.StdEncoding.EncodeToString([]byte("calibration")) + " :\n  - model: first\n    spec_hash: h\n    method: platt\n    temperature: 1\n    n: 2\n    fitted_at: \"2026-11-09\"\n"
		path := writeSpecFile(t, staleCopySpec+tagged)
		s := mustLoadSpec(t, path)
		s.PutCalibration(Calibration{Model: "m", SpecHash: s.Hash(), Method: "platt", Temperature: 1, N: 2, FittedAt: "2026-11-10"})
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		got := readText(t, path)
		again, err := Load(path)
		if err != nil {
			t.Fatalf("the saved spec must be readable: %v\n%s", err, got)
		}
		if len(again.Calibration) != 2 || strings.Contains(got, "\ncalibration:") {
			t.Fatalf("one calibration block that keeps the line it had and holds the new one: %d lines\n%s", len(again.Calibration), got)
		}
	})
}

// The candidates another process added after this copy was loaded stay when the candidates key is written with a tag.
func TestSaveKeepsCandidatesAnotherProcessAddedUnderATaggedKey(t *testing.T) {
	key := "!!binary " + base64.StdEncoding.EncodeToString([]byte("variants")) + " :\n"
	path := writeSpecFile(t, staleCopySpec+key+"  - name: v1\n    question: Does it ask?\n")
	s := mustLoadSpec(t, path)
	if err := os.WriteFile(path, []byte(staleCopySpec+key+"  - name: v1\n    question: Does it ask?\n  - name: v3\n    question: Is it asked for?\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatalf("the saved spec must be readable: %v\n%s", err, readText(t, path))
	}
	var names []string
	for _, v := range again.Variants {
		names = append(names, v.Name)
	}
	if strings.Join(names, ",") != "v1,v3,v2" {
		t.Fatalf("the candidate the other process added stays, ours is added: %v\n%s", names, readText(t, path))
	}
}

// An alias inside what an alias points to is written out too, when it points into the replaced candidates as well.
func TestSaveWritesOutAnAliasThatLiesInsideWhatAnAliasPointsTo(t *testing.T) {
	path := writeSpecFile(t, staleCopySpec+"variants:\n  - name: v1\n    question: Does it ask?\n    a: &a [x]\n    b: &b [*a, y]\nx-note: *b\n")
	s := mustLoadSpec(t, path)
	s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	got := readText(t, path)
	if _, err := Load(path); err != nil {
		t.Fatalf("the saved spec must be readable: %v\n%s", err, got)
	}
	if !strings.Contains(got, "x-note: [[x], y]") {
		t.Fatalf("the inner alias is written as what it pointed to:\n%s", got)
	}
}

// anchorOfScalars is a spec whose candidates hold an anchor on a sequence of n scalars that a key outside them points to.
func anchorOfScalars(n int) string {
	items := strings.TrimSuffix(strings.Repeat("a, ", n), ", ")
	return staleCopySpec + "variants:\n  - name: v1\n    question: Does it ask?\n    list: &l [" + items + "]\nx-note: *l\n"
}

// The aliases that are written out as what they point to are bounded, so a spec cannot make a save write millions of nodes. The spec is
// left as it was and the save says why.
func TestSaveRefusesToWriteOutMoreThanTenThousandNodesOfAliases(t *testing.T) {
	for _, c := range []struct {
		name    string
		src     string
		refused bool
	}{
		{"10000 nodes are written out", anchorOfScalars(9999), false}, // the sequence itself and 9999 scalars
		{"10001 nodes are refused", anchorOfScalars(10000), true},
		{"a block that doubles at every level is refused", staleCopySpec + "variants:\n  - name: v1\n    question: Does it ask?\n" + doublingAnchors(16) + "x-note: *d16\n", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := writeSpecFile(t, c.src)
			before := readText(t, path)
			s := mustLoadSpec(t, path)
			s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
			err := s.Save()
			if c.refused {
				if err == nil || !strings.Contains(err.Error(), "alias") {
					t.Fatalf("the save must say that the aliases are too large, got %v", err)
				}
				if readText(t, path) != before {
					t.Fatal("a refused save leaves the spec as it was")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err != nil {
				t.Fatalf("readable after the save: %v", err)
			}
		})
	}
}

// doublingAnchors writes d0 = [a, a] and d(i) = [*d(i-1), *d(i-1)]: written out, d(n) holds 2^(n+1) scalars.
func doublingAnchors(n int) string {
	var b strings.Builder
	b.WriteString("    d0: &d0 [a, a]\n")
	for i := 1; i <= n; i++ {
		prev := "*d" + strconv.Itoa(i-1)
		b.WriteString("    d" + strconv.Itoa(i) + ": &d" + strconv.Itoa(i) + " [" + prev + ", " + prev + "]\n")
	}
	return b.String()
}

// An anchor that holds an alias to itself is not written out forever.
func TestSaveDoesNotWriteOutAnAnchorThatContainsItselfForever(t *testing.T) {
	path := writeSpecFile(t, staleCopySpec+"variants:\n  - name: v1\n    question: Does it ask?\n    loop: &l [*l]\nx-note: *l\n")
	s := mustLoadSpec(t, path)
	s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
	if err := s.Save(); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Fatalf("the save must refuse, got %v", err)
	}
}

// The limit is for the whole block, not for each alias: two aliases of 6000 nodes each bring in 12000.
func TestSaveLimitsTheWholeBlockAndNotEachAlias(t *testing.T) {
	src := staleCopySpec + "variants:\n  - name: v1\n    question: Does it ask?\n    list: &l [" + strings.TrimSuffix(strings.Repeat("a, ", 5999), ", ") + "]\nx-1: *l\nx-2: *l\n"
	path := writeSpecFile(t, src)
	s := mustLoadSpec(t, path)
	s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
	if err := s.Save(); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Fatalf("12000 nodes in one block must be refused, got %v", err)
	}
	if readText(t, path) != src {
		t.Fatal("a refused save leaves the spec as it was")
	}
}

// A refusal while the calibration block is replaced stops the save as well (the candidates are not the only block that is replaced).
func TestSaveStopsWhenTheAliasesOfTheCalibrationBlockAreTooLarge(t *testing.T) {
	items := strings.TrimSuffix(strings.Repeat("a, ", 10000), ", ")
	src := staleCopySpec + "calibration:\n  - model: first\n    spec_hash: h\n    method: platt\n    temperature: 1\n    n: 2\n    fitted_at: \"2026-11-09\"\n    list: &l [" + items + "]\nx-note: *l\n"
	path := writeSpecFile(t, src)
	s := mustLoadSpec(t, path)
	s.PutCalibration(Calibration{Model: "second", SpecHash: s.Hash(), Method: "platt", Temperature: 1, N: 2, FittedAt: "2026-11-10"})
	if err := s.Save(); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Fatalf("the save must say that the aliases are too large, got %v", err)
	}
	if readText(t, path) != src {
		t.Fatal("a refused save leaves the spec as it was")
	}
}

// Aliases that stay inside the replaced block go with it and are not counted: a block that doubles inside itself, with nothing outside
// pointing into it, is saved.
func TestSaveDoesNotWriteOutAliasesThatStayInsideTheReplacedBlock(t *testing.T) {
	path := writeSpecFile(t, staleCopySpec+"variants:\n  - name: v1\n    question: Does it ask?\n"+doublingAnchors(16))
	s := mustLoadSpec(t, path)
	s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
	if err := s.Save(); err != nil {
		t.Fatalf("nothing outside points into the block: %v", err)
	}
}

// An alias inside a copy that points outside the replaced block is written as what it pointed to as well: an anchor name that is defined
// again after the block must not change the value the copy had.
func TestSaveKeepsTheValueOfAnAliasInsideACopyWhenTheAnchorNameIsDefinedAgainLater(t *testing.T) {
	path := writeSpecFile(t, staleCopySpec+"x-a: &x one\nvariants:\n  - &v\n    name: v1\n    question: Q\n    extra: *x\nx-b: &x two\nx-c: *v\n")
	s := mustLoadSpec(t, path)
	s.Variants = append(s.Variants, Variant{Name: "v2", Question: "Is it a request at all?"})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := yaml.Unmarshal([]byte(readText(t, path)), &saved); err != nil {
		t.Fatal(err)
	}
	if c, _ := saved["x-c"].(map[string]any); c["extra"] != "one" {
		t.Fatalf("x-c.extra was one before the save, now %v\n%s", c["extra"], readText(t, path))
	}
}
