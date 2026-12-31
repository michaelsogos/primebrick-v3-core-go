// Package core — the Primebrick contractual value model.
//
// Mirror of the TypeScript reference value semantics (primebrick-v3-core):
// the wire and every contractual computation carry a closed set of kinds —
// null, bool, string, number (IEEE754 double), bigint (arbitrary precision),
// decimal (exact scaled decimal, the primebrick-decimal-go type), arrays
// and insertion-ordered objects. In Go the value model rides on `any` with
// this canonical type correspondence:
//
//	null    → nil
//	bool    → bool
//	string  → string
//	number  → float64
//	bigint  → *big.Int
//	decimal → decimal.Decimal
//	array   → []any
//	object  → *OrderedObject
//
// Object key order is CONTRACT: the wire preserves insertion order byte
// exactly, and Go maps do not — the ordered object is therefore a
// first-class type of the model, never a convenience.
package core

import (
	"math/big"

	decimal "github.com/michaelsogos/primebrick-decimal-go/v3"
)

// OrderedObject is the insertion-ordered string-keyed object of the value
// model. Insertion order is the wire order: a key keeps the position of its
// FIRST insertion; re-setting an existing key replaces the value in place,
// never reorders — the exact semantics of JavaScript object key ordering
// for string keys, which the reference contract rides on.
type OrderedObject struct {
	keys []string
	vals map[string]any
}

// NewOrderedObject returns an empty ordered object ready for insertion.
func NewOrderedObject() *OrderedObject {
	return &OrderedObject{vals: map[string]any{}}
}

// ObjectOf builds an ordered object from key/value pairs in the given
// order — the literal construction convenience for consumers.
func ObjectOf(pairs ...any) *OrderedObject {
	o := NewOrderedObject()
	for i := 0; i+1 < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			panic(&TypeError{Message: "ObjectOf keys must be strings"})
		}
		o.Set(key, pairs[i+1])
	}
	if len(pairs)%2 != 0 {
		panic(&TypeError{Message: "ObjectOf requires an even number of arguments"})
	}
	return o
}

// Set inserts or replaces the value at key. A first-time key appends at the
// end of the order; an existing key replaces in place.
func (o *OrderedObject) Set(key string, v any) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

// Get returns the value at key and whether it is present.
func (o *OrderedObject) Get(key string) (any, bool) {
	v, ok := o.vals[key]
	return v, ok
}

// Has reports whether key is present.
func (o *OrderedObject) Has(key string) bool {
	_, ok := o.vals[key]
	return ok
}

// Len returns the number of entries.
func (o *OrderedObject) Len() int { return len(o.keys) }

// Keys returns the ordered key slice. The returned slice is shared
// read-only state — consumers never mutate it.
func (o *OrderedObject) Keys() []string { return o.keys }

// At returns the key and value at positional index — the iteration primitive
// for order-significant consumers (the serializer above all).
func (o *OrderedObject) At(i int) (string, any) {
	k := o.keys[i]
	return k, o.vals[k]
}

// TypeError is raised on value-model programmer errors — an unsupported Go
// type offered to the serializer, a malformed ObjectOf literal. Data errors
// never come through this type: wire input is data and fails with
// *SyntaxError instead.
type TypeError struct {
	Message string
}

func (e *TypeError) Error() string { return "ext-json: " + e.Message }

// IsValueKind reports whether v is one of the canonical value-model kinds —
// the exact set the serializer accepts structurally (convenience integer
// types excluded: they serialize but are never produced by the parser).
func IsValueKind(v any) bool {
	switch v.(type) {
	case nil, bool, string, float64, *big.Int, decimal.Decimal, []any, *OrderedObject:
		return true
	}
	return false
}
