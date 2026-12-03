package spec

import "gopkg.in/yaml.v3"

// KeyName is the text a reader takes a mapping key to be. An alias key is the key its anchor sits on, not the anchor's name
// (`*calibration : keep` is the key "note" when the anchor is on `note`), and a key with a tag (!!binary Y2xhaW0= is claim) is what it
// decodes to. Judging a key by its Value alone takes the wrong pair for another or writes one pair twice.
func KeyName(key *yaml.Node) string {
	var name string
	switch key.Kind {
	case yaml.ScalarNode:
		if key.Decode(&name) == nil {
			return name
		}
		return key.Value
	case yaml.AliasNode:
		if key.Decode(&name) == nil {
			return name
		}
		return ""
	}
	return key.Value
}
