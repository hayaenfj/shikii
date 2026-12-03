package spec

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// maxInlinedAliasNodes bounds the nodes a save writes out as what aliases point to, for one block. An alias can stand for a block that holds
// aliases to a block that holds aliases (each level twice the one before), and an anchor can hold an alias to itself.
const maxInlinedAliasNodes = 10000

// inlineAliasesInto writes each alias outside the replaced nodes that points into them as a copy of what it points to, with the aliases
// inside that copy written out as well (a name that is defined again after the block must not change what the copy holds). The replaced
// nodes are about to be taken out of the document and their anchors go with them: an alias left behind makes the saved spec unreadable
// ("unknown anchor"). Aliases inside the replaced nodes go with them. It refuses when the copies would pass maxInlinedAliasNodes;
// the document is then half changed, and Save, which asked, writes nothing.
func inlineAliasesInto(root *yaml.Node, replaced ...*yaml.Node) error {
	inside := map[*yaml.Node]bool{}
	var mark func(n *yaml.Node)
	mark = func(n *yaml.Node) {
		inside[n] = true
		for _, c := range n.Content {
			mark(c)
		}
	}
	for _, n := range replaced {
		mark(n)
	}
	left := maxInlinedAliasNodes
	var walk func(n *yaml.Node) error
	walk = func(n *yaml.Node) error {
		if inside[n] {
			return nil
		}
		for i, child := range n.Content {
			if child.Kind == yaml.AliasNode && inside[child.Alias] {
				copied := WithoutAliases(child.Alias, &left, true)
				if copied == nil {
					return fmt.Errorf("the aliases that point into the block being replaced stand for more than %d nodes; shikii does not write them out, so fix the aliases in the spec", maxInlinedAliasNodes)
				}
				n.Content[i] = copied
				continue
			}
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(root)
}
