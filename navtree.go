// navtree.go — the nav-tree upsert algebra, go port of the python mirror
// `primebrick-v3-core-py/src/primebrick_core/nav_tree.py` (itself the port
// of `@primebrick/core` nav-tree.ts). Port scope: exactly what the sdk nav
// derivation consumes — the kind guards and upsertNavLeaf.
//
// Fidelity rules that are contract, not style:
//   - inputs are never mutated — new objects are returned along changed paths
//   - object key insertion order mirrors the TS object-literal order
//     byte-for-byte (the conformance comparison is key-order sensitive)
//   - error messages are byte-exact the reference text — they are measured
//     golden output, em-dashes included
package core

import "strings"

// NavTreeError — the reference plain Error vocabulary; the wire projection
// renders "Error: <msg>".
type NavTreeError struct{ msg string }

func (e *NavTreeError) Error() string { return e.msg }

// NewNavTreeError constructs the violation with its byte-exact text.
func NewNavTreeError(msg string) *NavTreeError { return &NavTreeError{msg: msg} }

func isNavGroup(node *OrderedObject) bool {
	v, ok := node.Get("kind")
	if !ok {
		return false
	}
	s, isStr := v.AsString()
	return isStr && s == "group"
}

func cloneOrdered(o *OrderedObject) *OrderedObject {
	out := NewOrderedObject()
	for _, k := range o.Keys() {
		v, _ := o.Get(k)
		out.Set(k, v)
	}
	return out
}

func objChildren(node *OrderedObject) []Value {
	v, ok := node.Get("children")
	if !ok {
		return nil
	}
	arr, isArr := v.AsArray()
	if !isArr {
		return nil
	}
	return arr
}

func objHref(node *OrderedObject) (string, bool) {
	v, ok := node.Get("href")
	if !ok {
		return "", false
	}
	s, isStr := v.AsString()
	return s, isStr
}

// NavMergePolicy is the caller-injected leaf merge (cosmetic override).
type NavMergePolicy func(existing, incoming *OrderedObject) *OrderedObject

// NavGroupFactory materializes a missing group — core never invents label
// conventions, the caller owns them.
type NavGroupFactory func(groupID string, pathSlice []string) *OrderedObject

// UpsertNavLeaf — two steps:
//  1. in-place merge anywhere in the tree (depth-first, first href match,
//     caller-injected merge policy);
//  2. insert at the fallback groupPath, materializing missing groups through
//     the caller-owned factory;
//
// throws loud when a group path segment collides with a leaf, and when a
// group is missing with no factory provided.
func UpsertNavLeaf(nodes []Value, leaf *OrderedObject, groupPath []string, merge NavMergePolicy, makeGroup NavGroupFactory) ([]Value, error) {
	leafHref, _ := objHref(leaf)
	found := false

	var replaceIn func(scope []Value) ([]Value, bool)
	replaceIn = func(scope []Value) ([]Value, bool) {
		out := make([]Value, 0, len(scope))
		changed := false
		for _, nodeV := range scope {
			if found {
				out = append(out, nodeV)
				continue
			}
			node, isObj := nodeV.AsObject()
			if !isObj {
				out = append(out, nodeV)
				continue
			}
			if isNavGroup(node) {
				children := objChildren(node)
				newChildren, childChanged := replaceIn(children)
				if !childChanged {
					out = append(out, nodeV)
				} else {
					merged := cloneOrdered(node)
					merged.Set("children", Array(newChildren...))
					out = append(out, Object(merged))
					changed = true
				}
				continue
			}
			if href, ok := objHref(node); ok && href == leafHref {
				found = true
				if merge != nil {
					out = append(out, Object(merge(node, leaf)))
				} else {
					out = append(out, Object(leaf))
				}
				changed = true
				continue
			}
			out = append(out, nodeV)
		}
		return out, changed
	}

	replaced, changed := replaceIn(nodes)
	if found {
		if changed {
			return replaced, nil
		}
		return nodes, nil
	}

	var insertAt func(scope []Value, depth int) ([]Value, error)
	insertAt = func(scope []Value, depth int) ([]Value, error) {
		if depth >= len(groupPath) {
			out := make([]Value, len(scope)+1)
			copy(out, scope)
			out[len(scope)] = Object(leaf)
			return out, nil
		}
		gid := groupPath[depth]
		idx := -1
		for i, n := range scope {
			if no, isObj := n.AsObject(); isObj {
				if idV, ok := no.Get("id"); ok {
					if idS, isStr := idV.AsString(); isStr && idS == gid {
						idx = i
						break
					}
				}
			}
		}
		if idx >= 0 {
			nodeV := scope[idx]
			node, _ := nodeV.AsObject()
			if !isNavGroup(node) {
				return nil, NewNavTreeError("upsertNavLeaf: group path segment \"" + gid + "\" collides with a LEAF — " +
					"a leaf can never become a container")
			}
			nextScope := make([]Value, len(scope))
			copy(nextScope, scope)
			merged := cloneOrdered(node)
			children, err := insertAt(objChildren(node), depth+1)
			if err != nil {
				return nil, err
			}
			merged.Set("children", Array(children...))
			nextScope[idx] = Object(merged)
			return nextScope, nil
		}
		if makeGroup == nil {
			return nil, NewNavTreeError("upsertNavLeaf: group \"" + gid + "\" missing at path \"" + strings.Join(groupPath, "/") + "\" and no make_group " +
				"factory provided — core never invents label conventions, the caller owns them")
		}
		pathSlice := make([]string, depth+1)
		copy(pathSlice, groupPath[:depth+1])
		materialized := makeGroup(gid, pathSlice)
		withChildren := cloneOrdered(materialized)
		children, err := insertAt(objChildren(materialized), depth+1)
		if err != nil {
			return nil, err
		}
		withChildren.Set("children", Array(children...))
		out := make([]Value, len(scope)+1)
		copy(out, scope)
		out[len(scope)] = Object(withChildren)
		return out, nil
	}

	scopeCopy := make([]Value, len(nodes))
	copy(scopeCopy, nodes)
	return insertAt(scopeCopy, 0)
}
