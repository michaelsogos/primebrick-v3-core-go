// Package core — the Primebrick contractual value model: closed, typed,
// immutable.
//
// Mirror of the rs lane shape (primebrick-v3-core-rs ext_json.rs — the
// user-ratified design: tagged struct chiuso, never a type-switch over an
// open interface). Go has no sum types: the closed mirror is a struct with
// the kind discriminator plus one field per payload, ALL unexported, zero
// mutation methods — a Value is immutable by construction and the kind
// decides exactly one live field. Consumers construct through the typed
// constructors and read through the comma-ok accessors; unsupported types
// are impossible AT COMPILE TIME, which is the entire point of the model.
//
// The wire and every contractual computation carry the seven base kinds —
// null, bool, number (IEEE754 double), bigint (arbitrary precision), string,
// array, insertion-ordered object — plus the semantic kind decimal (the
// primebrick-decimal-go type), which never emerges from parsing: it enters
// by explicit construction or PG hydration and degrades to its
// self-describing wire string in serialization (the single mechanism,
// Value.ToWire — mirror of the rs D-RS8 design). Further semantic kinds
// (instant/bytes/vector) are additive in their own waves.
//
// Object key order is CONTRACT: the wire preserves insertion order byte
// exactly, and Go maps do not — the ordered object is therefore a
// first-class type of the model, never a convenience.
package core

import (
	"math/big"

	decimal "github.com/michaelsogos/primebrick-decimal-go/v3"
)

// Kind is the closed discriminator of the value model — the seven base
// wire kinds plus the decimal semantic kind. The numeric ordering is
// contract-pinned (the conformance descriptor vocabulary mirrors it).
type Kind int

const (
	KindNull    Kind = iota // 0
	KindBool                // 1
	KindNumber              // 2
	KindBigInt              // 3
	KindString              // 4
	KindArray               // 5
	KindObject              // 6
	KindDecimal             // 7
)

// Value is one contractual wire value — closed over the kinds above.
// Immutable by construction: all fields are unexported, no mutation method
// exists, and the bigint payload is copied on construction and on access
// (big.Int is mutable in Go; the value semantics of the model are not).
type Value struct {
	kind Kind
	b    bool
	n    float64
	bi   *big.Int
	s    string
	arr  []Value
	obj  *OrderedObject
	dec  decimal.Decimal
}

// ── constructors ────────────────────────────────────────────────────────────

// Null returns the null value.
func Null() Value { return Value{kind: KindNull} }

// Bool returns a bool value.
func Bool(b bool) Value { return Value{kind: KindBool, b: b} }

// Number returns an IEEE754 double value — the non-integer numerics of the
// wire. Integer-valued numerics are bigint by contract; constructing them
// as Number is a programmer error the codec never produces.
func Number(f float64) Value { return Value{kind: KindNumber, n: f} }

// BigInt returns an arbitrary-precision integer value. The integer is
// copied — the value model never shares mutable state with its consumer.
func BigInt(v *big.Int) Value {
	return Value{kind: KindBigInt, bi: new(big.Int).Set(v)}
}

// Str returns a string value.
func Str(s string) Value { return Value{kind: KindString, s: s} }

// Array returns an array value from items in order. The slice is copied —
// later mutation of the caller's slice never reaches the value.
func Array(items ...Value) Value {
	arr := make([]Value, len(items))
	copy(arr, items)
	return Value{kind: KindArray, arr: arr}
}

// Object returns the object value wrapping an ordered object. The object
// is shared, not copied — reference semantics, exactly as objects behave
// on the wire tree in the reference implementation.
func Object(o *OrderedObject) Value { return Value{kind: KindObject, obj: o} }

// Decimal returns the decimal semantic-kind value. Never produced by
// parsing: serialization degrades it to the self-describing wire string.
func Decimal(d decimal.Decimal) Value { return Value{kind: KindDecimal, dec: d} }

// ── accessors — the comma-ok mirror of the rs Option shape ─────────────────

// Kind returns the discriminant.
func (v Value) Kind() Kind { return v.kind }

// IsNull reports whether the value is null.
func (v Value) IsNull() bool { return v.kind == KindNull }

// AsBool reads the bool payload — ok is false for every other kind.
func (v Value) AsBool() (b bool, ok bool) {
	if v.kind != KindBool {
		return false, false
	}
	return v.b, true
}

// AsNumber reads the float64 payload — ok is false for every other kind,
// bigint included: the number|bigint discrimination is never ambiguous.
func (v Value) AsNumber() (f float64, ok bool) {
	if v.kind != KindNumber {
		return 0, false
	}
	return v.n, true
}

// AsBigInt reads the bigint payload — a COPY, never shared mutable state.
func (v Value) AsBigInt() (bi *big.Int, ok bool) {
	if v.kind != KindBigInt {
		return nil, false
	}
	return new(big.Int).Set(v.bi), true
}

// AsString reads the string payload.
func (v Value) AsString() (s string, ok bool) {
	if v.kind != KindString {
		return "", false
	}
	return v.s, true
}

// AsArray reads the array payload — a copy of the item slice, so consumer
// append/reorder never aliases the value's backing array.
func (v Value) AsArray() (items []Value, ok bool) {
	if v.kind != KindArray {
		return nil, false
	}
	out := make([]Value, len(v.arr))
	copy(out, v.arr)
	return out, true
}

// AsObject reads the object payload — shared by design (reference
// semantics, as on the wire tree of the reference implementation).
func (v Value) AsObject() (o *OrderedObject, ok bool) {
	if v.kind != KindObject {
		return nil, false
	}
	return v.obj, true
}

// AsDecimal reads the decimal payload — decimal.Decimal is itself an
// immutable value type, so the copy is free.
func (v Value) AsDecimal() (d decimal.Decimal, ok bool) {
	if v.kind != KindDecimal {
		return decimal.Decimal{}, false
	}
	return v.dec, true
}

// ToWire degrades the semantic kinds into base kinds replicating the
// contract-pinned wire shapes — decimal self-describes with the d-suffixed
// string. Base kinds pass through unchanged; the transform recurses into
// arrays and objects. Mirror of the rs D-RS8 mechanism: one degradation,
// defined once on the value model, so serialized bytes are the degraded
// tree by construction.
func (v Value) ToWire() Value {
	switch v.kind {
	case KindDecimal:
		return Str(v.dec.ToWireString())
	case KindArray:
		out := make([]Value, len(v.arr))
		for i, item := range v.arr {
			out[i] = item.ToWire()
		}
		return Value{kind: KindArray, arr: out}
	case KindObject:
		degraded := NewOrderedObject()
		for i := 0; i < v.obj.Len(); i++ {
			k, val := v.obj.At(i)
			degraded.Set(k, val.ToWire())
		}
		return Object(degraded)
	default:
		return v
	}
}

// OrderedObject is the insertion-ordered string-keyed object of the value
// model. Insertion order is the wire order: a key keeps the position of its
// FIRST insertion; re-setting an existing key replaces the value in place,
// never reorders — the exact upsert-in-place semantics of the rs mirror
// and of JavaScript object key ordering for string keys.
type OrderedObject struct {
	keys []string
	vals map[string]Value
}

// NewOrderedObject returns an empty ordered object ready for insertion.
func NewOrderedObject() *OrderedObject {
	return &OrderedObject{vals: map[string]Value{}}
}

// Set inserts or replaces the value at key. A first-time key appends at the
// end of the order; an existing key replaces in place.
func (o *OrderedObject) Set(key string, v Value) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

// Get returns the value at key and whether it is present.
func (o *OrderedObject) Get(key string) (Value, bool) {
	v, ok := o.vals[key]
	return v, ok
}

// MustGet returns the value at key, panicking when absent — the access
// form for keys contractual by construction, where absence is a programmer
// error never data.
func (o *OrderedObject) MustGet(key string) Value {
	v, ok := o.vals[key]
	if !ok {
		panic("core: MustGet of absent key " + key)
	}
	return v
}

// Has reports whether key is present.
func (o *OrderedObject) Has(key string) bool {
	_, ok := o.vals[key]
	return ok
}

// Len returns the number of entries.
func (o *OrderedObject) Len() int { return len(o.keys) }

// Keys returns the ordered key slice — a copy, so consumer mutation never
// corrupts the object order.
func (o *OrderedObject) Keys() []string {
	out := make([]string, len(o.keys))
	copy(out, o.keys)
	return out
}

// At returns the key and value at positional index — the iteration primitive
// for order-significant consumers (the serializer above all).
func (o *OrderedObject) At(i int) (string, Value) {
	k := o.keys[i]
	return k, o.vals[k]
}
