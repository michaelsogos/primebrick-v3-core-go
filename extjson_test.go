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
)

// describe renders a parsed value in a canonical inspection form — kinds
// explicit, object keys in order, floats through the ECMA printer. The
// test comparisons ride on this projection, never on Go map iteration.
func describe(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case string:
		return "str(" + x + ")"
	case float64:
		return "num(" + printFloat(x) + ")"
	case *big.Int:
		return "bigint(" + x.String() + ")"
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			parts[i] = describe(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case *OrderedObject:
		var sb strings.Builder
		sb.WriteString("{")
		for i := 0; i < x.Len(); i++ {
			if i > 0 {
				sb.WriteString(",")
			}
			k, val := x.At(i)
			sb.WriteString(k)
			sb.WriteString(":")
			sb.WriteString(describe(val))
		}
		sb.WriteString("}")
		return sb.String()
	default:
		return "<?>"
	}
}

// ── SER — serialize: input construction must produce the exact wire ───────

func TestSerMatrix(t *testing.T) {
	obj := func(pairs ...any) *OrderedObject { return ObjectOf(pairs...) }
	cases := []struct {
		id    string
		input any
		wire  string
	}{
		{"ser/int-small", obj("v", 42.0), `{"v":42}`},
		{"ser/int-negative", obj("v", -7.0), `{"v":-7}`},
		{"ser/int-zero", obj("v", 0.0), `{"v":0}`},
		{"ser/bigint-safe-max", obj("v", big.NewInt(9007199254740991)), `{"v":9007199254740991}`},
		{"ser/bigint-over-safe", obj("v", mustBig("9007199254740993")), `{"v":9007199254740993}`},
		{"ser/bigint-huge", obj("v", mustBig("123456789012345678901234567890")), `{"v":123456789012345678901234567890}`},
		{"ser/bigint-negative-huge", obj("v", mustBig("-123456789012345678901234567890")), `{"v":-123456789012345678901234567890}`},
		{"ser/float-simple", obj("v", 1.5), `{"v":1.5}`},
		{"ser/float-negative", obj("v", -0.25), `{"v":-0.25}`},
		{"ser/string-unicode", obj("v", "città € ✓ "), `{"v":"città € ✓ "}`},
		{"ser/string-escapes", obj("v", "a\"b\\c\nd\te"), `{"v":"a\"b\\c\nd\te"}`},
		{"ser/null", obj("v", nil), `{"v":null}`},
		{"ser/bool-true", obj("v", true), `{"v":true}`},
		{"ser/bool-false", obj("v", false), `{"v":false}`},
		{"ser/array-mixed", obj("v", []any{1.0, big.NewInt(2), 1.5, "x", nil, true}), `{"v":[1,2,1.5,"x",null,true]}`},
		{"ser/nested-deep", obj("a", obj("b", obj("c", obj("d", []any{big.NewInt(1), obj("e", 2.5)})))), `{"a":{"b":{"c":{"d":[1,{"e":2.5}]}}}}`},
		{"ser/key-order-preserved", obj("z", 1.0, "a", 2.0, "m", 3.0), `{"z":1,"a":2,"m":3}`},
		{"ser/bigint-in-nested-array", obj("items", []any{obj("id", mustBig("9007199254740993"), "n", "x")}), `{"items":[{"id":9007199254740993,"n":"x"}]}`},
		{"ser/empty-object", NewOrderedObject(), `{}`},
		{"ser/empty-array", obj("v", []any{}), `{"v":[]}`},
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
	obj := v.(*OrderedObject)
	if _, ok := obj.vals["status"].(float64); !ok {
		t.Fatal("shaped status must be float64")
	}
	inner := obj.vals["inner"].(*OrderedObject)
	if _, ok := inner.vals["status"].(*big.Int); !ok {
		t.Fatal("unshaped nested status must stay bigint")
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
	for _, c := range cases {
		if got := printFloat(c.v); got != c.expect {
			t.Fatalf("printFloat(%v) — expected %s got %s", c.v, c.expect, got)
		}
	}
}
