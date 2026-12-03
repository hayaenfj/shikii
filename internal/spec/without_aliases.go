package spec

import "gopkg.in/yaml.v3"

// WithoutAliases copies n with every alias replaced by a copy of the node it points to (and no anchor left on any copy: nothing points at
// it any more, and a second definition of the same anchor would be written). Only the nodes that an alias brings in count against the
// budget (aliases of aliases grow exponentially, and an anchor can hold an alias to itself); it returns nil when they pass it. inAlias is
// true below an alias, and a caller that copies what an alias points to passes true.
func WithoutAliases(n *yaml.Node, budget *int, inAlias bool) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.AliasNode {
		return WithoutAliases(n.Alias, budget, true)
	}
	if inAlias {
		if *budget--; *budget < 0 {
			return nil
		}
	}
	c := *n
	c.Anchor = ""
	c.Content = nil
	for _, child := range n.Content {
		cc := WithoutAliases(child, budget, inAlias)
		if cc == nil {
			return nil
		}
		c.Content = append(c.Content, cc)
	}
	return &c
}
