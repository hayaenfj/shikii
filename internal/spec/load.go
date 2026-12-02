package spec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"
)

// oneDocument refuses a file that holds a second YAML document after a "---" line. yaml.Unmarshal reads only the first, so Load accepted
// the file and Save rewrote it without the rest. An empty document (a trailing "---", or one with only comments) is nothing.
func oneDocument(src []byte) error {
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var first yaml.Node
	if err := dec.Decode(&first); err != nil {
		return nil // an empty file or a YAML error: the caller's own reading says it
	}
	for {
		var next yaml.Node
		err := dec.Decode(&next)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return nil // what follows is not YAML at all: the first reading and its validation say what is wrong
		}
		if next.Kind == yaml.DocumentNode && len(next.Content) == 1 && next.Content[0].Kind == yaml.ScalarNode && next.Content[0].Tag == "!!null" {
			continue
		}
		return errors.New("the file has more than one YAML document (a second one after a --- line): a spec is one document, and the second would be lost when shikii writes the file back")
	}
}

// Load reads the YAML and validates it.
func Load(path string) (*Spec, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := oneDocument(b); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var s Spec
	if err := yaml.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s.path = path
	s.hadVariants = len(s.Variants) > 0
	s.loadedCalibration = copyCalibration(s.Calibration)
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &s, nil
}
