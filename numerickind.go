// numerickind.go — port of primebrick-v3-core/src/numeric-kind.ts through the
// python mirror numeric_kind.py, verbatim semantics. ONE mapping for every
// surface so a column can never validate as `number` on the form and
// `decimal` on the wire.

package core

import "strings"

func pgBase(pg string) string {
	base := strings.ToLower(strings.TrimSpace(pg))
	if i := strings.Index(base, "("); i >= 0 {
		base = base[:i]
	}
	return base
}

var decimalPg = map[string]bool{"numeric": true, "decimal": true}
var bigintPg = map[string]bool{"int8": true, "bigint": true}
var numberPg = map[string]bool{
	"int2": true, "int4": true, "float4": true, "float8": true,
	"smallint": true, "integer": true, "int": true, "real": true, "double precision": true,
}

// NumericKindOf — "bigint" (int8 semantics, integer digits only) | "number"
// (IEEE-double) | "decimal" (exact base-10; pg numeric and format money) |
// "" for non-numeric columns.
func NumericKindOf(col map[string]any) string {
	pg := pgBase(strValOf(col, "pg_type"))
	if strValOf(col, "format") == "money" || decimalPg[pg] {
		return "decimal"
	}
	if bigintPg[pg] || strValOf(col, "type") == "ref_count" {
		return "bigint"
	}
	if strValOf(col, "format") == "number" || strValOf(col, "type") == "number" || numberPg[pg] {
		return "number"
	}
	return ""
}

// strValOf — nil-safe string extraction from a heterogeneous column dict.
func strValOf(m map[string]any, k string) string {
	if s, ok := m[k].(string); ok {
		return s
	}
	return ""
}
