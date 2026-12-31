// extjson_test — the battle matrix: the frozen golden corpus of the
// ext-json surface (fabric-spec golden/ext-json/vectors.json, 45 vectors)
// ported as the library's own verification. The central harness measures
// the SAME vectors through the conformance testee — these tables are the
// fast in-repo net, never a replacement for the measured matrix cell.
package core

import (
	"math"
	"math/big"
	"strings"
	"testing"

	decimal "github.com/michaelsogos/primebrick-decimal-go/v3"
)

// describe renders a parsed value in a canonical inspection form — kinds
// explicit, object keys in order, floats through the ECMA printer. The
// test comparisons ride on this projection, never on Go map iteration.
func describe(v Value) string {
	switch v.Kind() {
	case KindNull:
		return "null"
	case KindBool:
		if b, _ := v.AsBool(); b {
			return "true"
		}
		return "false"
	case KindString:
		s, _ := v.AsString()
		return "str(" + s + ")"
	case KindNumber:
		n, _ := v.AsNumber()
		return "num(" + SerializeExtJSON(Number(n)) + ")"
	case KindBigInt:
		bi, _ := v.AsBigInt()
		return "bigint(" + bi.String() + ")"
	case KindArray:
		arr, _ := v.AsArray()
		parts := make([]string, len(arr))
		for i, item := range arr {
			parts[i] = describe(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case KindObject:
		obj, _ := v.AsObject()
		var sb strings.Builder
		sb.WriteString("{")
		for i := 0; i < obj.Len(); i++ {
			if i > 0 {
				sb.WriteString(",")
			}
			k, val := obj.At(i)
			sb.WriteString(k)
			sb.WriteString(":")
			sb.WriteString(describe(val))
		}
		sb.WriteString("}")
		return sb.String()
	case KindDecimal:
		d, _ := v.AsDecimal()
		return "decimal(" + d.String() + ")"
	}
	return "<?>"
}

// testObj is the test-local object literal convenience — alternating
// key string / Value pairs, in insertion order.
func testObj(pairs ...any) *OrderedObject {
	if len(pairs)%2 != 0 {
		panic("testObj requires an even number of arguments")
	}
	o := NewOrderedObject()
	for i := 0; i+1 < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			panic("testObj keys must be strings")
		}
		val, ok := pairs[i+1].(Value)
		if !ok {
			panic("testObj values must be core.Value")
		}
		o.Set(key, val)
	}
	return o
}

// nestedDeepFixture builds the deep nesting case with intermediate steps —
// depth spelled out beats a parenthesis ladder.
func nestedDeepFixture() Value {
	e := testObj("e", Number(2.5))
	d := Array(BigInt(big.NewInt(1)), Object(e))
	c := testObj("d", d)
	b := testObj("c", Object(c))
	a := testObj("b", Object(b))
	return Object(testObj("a", Object(a)))
}

// ── SER — serialize: input construction must produce the exact wire ───────

func TestSerMatrix(t *testing.T) {
	cases := []struct {
		id    string
		input Value
		wire  string
	}{
		{"ser/int-small", Object(testObj("v", Number(42))), `{"v":42}`},
		{"ser/int-negative", Object(testObj("v", Number(-7))), `{"v":-7}`},
		{"ser/int-zero", Object(testObj("v", Number(0))), `{"v":0}`},
		{"ser/bigint-safe-max", Object(testObj("v", BigInt(big.NewInt(9007199254740991)))), `{"v":9007199254740991}`},
		{"ser/bigint-over-safe", Object(testObj("v", BigInt(mustBig("9007199254740993")))), `{"v":9007199254740993}`},
		{"ser/bigint-huge", Object(testObj("v", BigInt(mustBig("123456789012345678901234567890")))), `{"v":123456789012345678901234567890}`},
		{"ser/bigint-negative-huge", Object(testObj("v", BigInt(mustBig("-123456789012345678901234567890")))), `{"v":-123456789012345678901234567890}`},
		{"ser/float-simple", Object(testObj("v", Number(1.5))), `{"v":1.5}`},
		{"ser/float-negative", Object(testObj("v", Number(-0.25))), `{"v":-0.25}`},
		{"ser/string-unicode", Object(testObj("v", Str("città € ✓ "))), `{"v":"città € ✓ "}`},
		{"ser/string-escapes", Object(testObj("v", Str("a\"b\\c\nd\te"))), `{"v":"a\"b\\c\nd\te"}`},
		{"ser/null", Object(testObj("v", Null())), `{"v":null}`},
		{"ser/bool-true", Object(testObj("v", Bool(true))), `{"v":true}`},
		{"ser/bool-false", Object(testObj("v", Bool(false))), `{"v":false}`},
		{"ser/array-mixed", Object(testObj("v", Array(Number(1), BigInt(big.NewInt(2)), Number(1.5), Str("x"), Null(), Bool(true)))), `{"v":[1,2,1.5,"x",null,true]}`},
		{"ser/nested-deep", nestedDeepFixture(), `{"a":{"b":{"c":{"d":[1,{"e":2.5}]}}}}`},
		{"ser/key-order-preserved", Object(testObj("z", Number(1), "a", Number(2), "m", Number(3))), `{"z":1,"a":2,"m":3}`},
		{"ser/bigint-in-nested-array", Object(testObj("items", Array(Object(testObj("id", BigInt(mustBig("9007199254740993")), "n", Str("x")))))), `{"items":[{"id":9007199254740993,"n":"x"}]}`},
		{"ser/empty-object", Object(NewOrderedObject()), `{}`},
		{"ser/empty-array", Object(testObj("v", Array())), `{"v":[]}`},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			got := SerializeExtJSON(c.input)
			if got != c.wire {
				t.Fatalf("wire mismatch — expected %s got %s", c.wire, got)
			}
		})
	}
}

func mustBig(digits string) *big.Int {
	bi, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		panic("bad test digits: " + digits)
	}
	return bi
}

func mustDecimal(input string) decimal.Decimal {
	return decimal.Parse(input)
}

// ── DES — parse: the wire must materialize the exact value shape ──────────

func TestDesMatrix(t *testing.T) {
	cases := []struct {
		id     string
		wire   string
		expect string
	}{
		{"des/int-small", `{"v":42}`, `{v:bigint(42)}`},
		{"des/int-becomes-bigint", `{"v":42}`, `{v:bigint(42)}`},
		{"des/float-stays-number", `{"v":1.5}`, `{v:num(1.5)}`},
		{"des/e-notation-int-becomes-bigint", `{"v":1e3}`, `{v:bigint(1000)}`},
		{"des/decimal-point-int-becomes-bigint", `{"v":1.0}`, `{v:bigint(1)}`},
		{"des/huge-int-exact", `{"v":123456789012345678901234567890}`, `{v:bigint(123456789012345678901234567890)}`},
		{"des/over-safe-exact", `{"v":9007199254740993}`, `{v:bigint(9007199254740993)}`},
		{"des/negative-int", `{"v":-42}`, `{v:bigint(-42)}`},
		{"des/rfc7807-status-stays-number", `{"type":"about:blank","title":"T","detail":"D","status":400}`, `{type:str(about:blank),title:str(T),detail:str(D),status:num(400)}`},
		{"des/status-elsewhere-stays-bigint", `{"status":400}`, `{status:bigint(400)}`},
		{"des/nested-bigint", `{"a":{"b":[{"c":9007199254740993}]}}`, `{a:{b:[{c:bigint(9007199254740993)}]}}`},
		{"des/unicode-string", `{"v":"città € "}`, `{v:str(città € )}`},
		{"des/escaped-chars", `{"v":"a\"b\\c\nd"}`, `{v:str(a"b\c` + "\n" + `d)}`},
		{"des/null-and-bools", `{"a":null,"b":true,"c":false}`, `{a:null,b:true,c:false}`},
		{"des/array-order", `{"v":[1,2,3]}`, `{v:[bigint(1),bigint(2),bigint(3)]}`},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			v, err := ParseExtJSON(c.wire)
			if err != nil {
				t.Fatalf("parse errored: %v", err)
			}
			got := describe(v)
			if got != c.expect {
				t.Fatalf("shape mismatch — expected %s got %s", c.expect, got)
			}
		})
	}
}

// ── NEG — strict rejections: error text and positions are contract ────────

func TestNegMatrix(t *testing.T) {
	cases := []struct {
		id          string
		wire        string
		errorPrefix string
	}{
		{"neg/duplicate-key", `{"a":1,"a":2}`, `ext-json: duplicate key "a" @11`},
		{"neg/duplicate-key-nested", `{"x":{"a":1,"a":2}}`, `ext-json: duplicate key "a" @16`},
		{"neg/trailing-comma-object", `{"a":1,}`, `ext-json: mismatched closing bracket or trailin`},
		{"neg/trailing-comma-array", `[1,2,]`, `ext-json: mismatched closing bracket or trailin`},
		{"neg/unterminated-string", `{"a":"abc}`, `ext-json: unterminated string @5`},
		{"neg/unexpected-end", `{"a":`, `ext-json: unclosed or truncated input @5`},
		{"neg/single-quotes", `{'a':1}`, `ext-json: expected key string @1`},
		{"neg/leading-zero", `{"v":01}`, `ext-json: invalid literal 01 @7`},
		{"neg/bare-identifier", `{"v":undefined}`, `ext-json: invalid literal undefined @14`},
		{"neg/empty-input", ``, `ext-json: unclosed or truncated input @0`},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			v, err := ParseExtJSON(c.wire)
			if err == nil {
				t.Fatalf("expected rejection but parse SUCCEEDED — strict validation absent (got %v)", v)
			}
			if !strings.Contains(err.Error(), c.errorPrefix) {
				t.Fatalf("error text mismatch — expected %q in %q", c.errorPrefix, err.Error())
			}
		})
	}
}

// ── beyond-corpus contract anchors — semantics the corpus implies but does
// not enumerate; pinned here so drift is loud, never silent ───────────────

func TestRoundTripKeyOrder(t *testing.T) {
	// parse must preserve wire key order byte-exact through re-serialization
	wire := `{"z":1,"a":[true,null],"m":{"q":"x"}}`
	v := ParseExtJSONMust(wire)
	if got := SerializeExtJSON(v); got != wire {
		t.Fatalf("round-trip drift — expected %s got %s", wire, got)
	}
}

func TestDupKeyEscapedSpellingIsNotDuplicate(t *testing.T) {
	// reference semantics: dup detection rides on the RAW key bytes as
	// written — "a" and "a" written identically collide, but an escaped
	// spelling of the same decoded key does not (ported, never editorialized)
	if _, err := ParseExtJSON(`{"a":1,"a":2}`); err == nil {
		t.Fatal("raw-identical duplicate must fail")
	}
	// the escaped form: the raw bytes differ — no duplicate by contract
	if _, err := ParseExtJSON("{\"a\":1,\"\\u0061\":2}"); err != nil {
		t.Fatalf("escaped spelling must NOT duplicate-fail, got: %v", err)
	}
}

func TestProblemDetailsShapePerObject(t *testing.T) {
	// the exemption belongs to the SHAPE of each object independently:
	// the outer object has the shape (status reverts to number), the nested
	// one does not (its status stays bigint)
	v := ParseExtJSONMust(`{"type":"t","title":"t","detail":"d","status":400,"inner":{"status":500}}`)
	obj, _ := v.AsObject()
	if obj.MustGet("status").Kind() != KindNumber {
		t.Fatal("shaped status must be Number")
	}
	inner, _ := obj.MustGet("inner").AsObject()
	if inner.MustGet("status").Kind() != KindBigInt {
		t.Fatal("unshaped nested status must stay bigint")
	}
}

func TestDecimalDegradesThroughToWire(t *testing.T) {
	// the semantic kind never survives serialization: the emitted bytes
	// are the degraded tree — decimal self-describes, recursion included
	d := mustDecimal("12.34")
	arr := Array(Object(testObj("price", Decimal(d))))
	if got := SerializeExtJSON(arr); got != `[{"price":"12.34d"}]` {
		t.Fatalf("decimal degradation drift — got %s", got)
	}
}

func TestIndentSerializerMirrorJS(t *testing.T) {
	// SerializeExtJSONIndent mirrors JSON.stringify(value, null, space):
	// items on their own lines, space*depth indent, space after the key
	// colon, empty containers compact
	v := Object(testObj("a", Array(Number(1), Number(2)), "e", Array(), "o", Object(NewOrderedObject())))
	expect := "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"e\": [],\n  \"o\": {}\n}"
	if got := SerializeExtJSONIndent(v, 2); got != expect {
		t.Fatalf("indent mismatch — expected %q got %q", expect, got)
	}
	// non-positive space degrades to compact — ECMA semantics
	compact := Object(testObj("a", Number(1)))
	if got := SerializeExtJSONIndent(compact, 0); got != `{"a":1}` {
		t.Fatalf("zero-space must be compact — got %q", got)
	}
}

// runtime-evaluated operands — Go evaluates floating-point CONSTANT
// expressions exactly at compile time (unlike the runtime float64 semantics
// of JavaScript); variables force the IEEE754 double arithmetic the wire
// contract actually rides on (same physics lesson as the decimal lane).
var pointOne = 0.1
var pointTwo = 0.2

func TestFloatPrintingContractAnchors(t *testing.T) {
	cases := []struct {
		v      float64
		expect string
	}{
		{1e21, "1e+21"},
		{1e20, "100000000000000000000"},
		{0.000001, "0.000001"},
		{1e-7, "1e-7"},
		{pointOne + pointTwo, "0.30000000000000004"},
		{123456789.123, "123456789.123"},
		{math.Copysign(0, -1), "0"},
	}
	// printFloat is internal to the generated package — the contract is
	// measured through the public serialization path, which prints the
	// float bare (SerializeExtJSON(Number(x)) IS printFloat(x) on the wire).
	for _, c := range cases {
		if got := SerializeExtJSON(Number(c.v)); got != c.expect {
			t.Fatalf("printFloat(%v) — expected %s got %s", c.v, c.expect, got)
		}
	}
}
