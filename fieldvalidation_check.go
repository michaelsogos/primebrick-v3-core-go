// fieldvalidation_check.go — the entity/field validation machines, second
// half of the field_validation.py port: parse_sequence_directive,
// json_schema_check, decimal exactness, check_field_value,
// check_entity_fields. Same byte-parity doctrine as fieldvalidation.go.

package core

import (
	"math"
	"math/big"
	"regexp"
	"strconv"

	decimal "github.com/michaelsogos/primebrick-decimal-go/v3"
)

var seqCtxKeys = []string{"sez", "sez2", "sez3", "at"}

// ParseSequenceDirective — the `format:"sequence"` value shape: bare uuid,
// {"uuid", ...ctx}, or the inline declaration {"pattern","step","start","tz",
// ...ctx}. Nil on anything outside the closed grammar — validators turn nil
// into the construction error.
func ParseSequenceDirective(raw any) map[string]any {
	m := asMap(raw)
	if m == nil || len(m) != 1 {
		return nil
	}
	seqRaw, ok := m["seq"]
	if !ok {
		return nil
	}
	if s, ok := seqRaw.(string); ok {
		if isUUID(s) {
			return map[string]any{"seq": s}
		}
		return nil
	}
	seq := asMap(seqRaw)
	if seq == nil {
		return nil
	}
	inCtx := func(k string) bool {
		for _, c := range seqCtxKeys {
			if c == k {
				return true
			}
		}
		return false
	}
	ctx := map[string]string{}
	for _, k := range seqCtxKeys {
		v, present := seq[k]
		if !present {
			continue
		}
		sv, ok := v.(string)
		if !ok || len(sv) == 0 {
			return nil
		}
		ctx[k] = sv
	}
	if atv, ok := ctx["at"]; ok && !isDatetime(atv) {
		return nil
	}
	base := []string{}
	for k := range seq {
		if !inCtx(k) {
			base = append(base, k)
		}
	}
	if len(base) == 1 && base[0] == "uuid" {
		if uv, ok := seq["uuid"].(string); ok && isUUID(uv) {
			out := map[string]any{"uuid": uv}
			for k, v := range ctx {
				out[k] = v
			}
			return map[string]any{"seq": out}
		}
	}
	for _, k := range base {
		if k != "pattern" && k != "step" && k != "start" && k != "tz" {
			return nil
		}
	}
	pattern, ok := seq["pattern"].(string)
	if !ok || len(pattern) == 0 {
		return nil
	}
	parsed, err := ParseSequencePattern(pattern)
	if err != nil {
		return nil
	}
	stepV, present := seq["step"]
	if !present || !isBigInt(stepV) {
		return nil
	}
	if stepV.(*big.Int).Sign() == 0 {
		return nil
	}
	startV, present := seq["start"]
	if !present || !isBigInt(startV) {
		return nil
	}
	var tz any
	if tzRaw, present := seq["tz"]; present {
		tzs, ok := tzRaw.(string)
		if !ok {
			return nil
		}
		if !ValidIanaTz(tzs) {
			return nil
		}
		tz = tzs
	}
	slots := map[string]string{}
	for _, k := range []string{"sez", "sez2", "sez3"} {
		if v, ok := ctx[k]; ok {
			slots[k] = v
		}
	}
	if err := ValidateSequencePartitions(parsed, slots); err != nil {
		return nil
	}
	decl := map[string]any{"pattern": pattern, "step": stepV, "start": startV, "tz": tz}
	for k, v := range ctx {
		decl[k] = v
	}
	return map[string]any{"seq": decl}
}

// --- json schema subset ---

var expectedTypeNames = map[string]bool{
	"string": true, "number": true, "integer": true,
	"boolean": true, "array": true, "object": true,
}

func expectedTypeMsg(types []any) string {
	named := []string{}
	for _, t := range types {
		if s, ok := t.(string); ok && s != "null" {
			named = append(named, s)
		}
	}
	if len(named) == 1 && expectedTypeNames[named[0]] {
		return "app.common.validation.expected_type." + named[0]
	}
	joined := ""
	for i, n := range named {
		if i > 0 {
			joined += ", "
		}
		joined += n
	}
	return kmsg("app.common.validation.expected_type", map[string]any{"types": joined})
}

func jsonTypeMatches(value any, typeName string) bool {
	switch typeName {
	case "string":
		_, ok := value.(string)
		return ok
	case "number":
		return isNumericLiteral(value)
	case "integer":
		if isBigInt(value) {
			return true
		}
		if f, ok := value.(float64); ok {
			return f == math.Trunc(f) && !math.IsNaN(f) && !math.IsInf(f, 0)
		}
		return false
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "array":
		return asSlice(value) != nil
	case "object":
		return asMap(value) != nil
	case "null":
		return value == nil
	}
	return true // unknown type keyword — do not fail on it
}

// jsonValueEquals — same type strict equality, or cross-numeric equality
// (bigint/float); bool never numeric-equals.
func jsonValueEquals(schemaLiteral, value any) bool {
	if sb, ok := schemaLiteral.(bool); ok {
		vb, ok2 := value.(bool)
		return ok2 && sb == vb
	}
	if _, ok := value.(bool); ok {
		return false
	}
	if isNumericLiteral(schemaLiteral) && isNumericLiteral(value) {
		if sb, ok := schemaLiteral.(*big.Int); ok {
			if vb, ok2 := value.(*big.Int); ok2 {
				return sb.Cmp(vb) == 0
			}
		}
		return numFloat(schemaLiteral) == numFloat(value)
	}
	switch sl := schemaLiteral.(type) {
	case nil:
		return value == nil
	case string:
		vs, ok := value.(string)
		return ok && sl == vs
	}
	return false
}

// JSONSchemaCheck — the portable schema subset; type mismatch returns early
// (deeper checks are meaningless). Invalid regex patterns never fail-closed.
func JSONSchemaCheck(value any, schema map[string]any, path string) []FieldIssue {
	out := []FieldIssue{}
	at := func(code, message, sub string) {
		p := sub
		if p == "" {
			p = path
		}
		out = append(out, fieldIssue(p, code, message))
	}
	if rawType, present := schema["type"]; present {
		var types []any
		if tl := asSlice(rawType); tl != nil {
			types = tl
		} else {
			types = []any{rawType}
		}
		matched := false
		for _, t := range types {
			if ts, ok := t.(string); ok && jsonTypeMatches(value, ts) {
				matched = true
				break
			}
		}
		if !matched {
			at("invalid_type", expectedTypeMsg(types), "")
			return out
		}
	}
	if enum := asSlice(schema["enum"]); enum != nil {
		found := false
		for _, e := range enum {
			if jsonValueEquals(e, value) {
				found = true
				break
			}
		}
		if !found {
			at("not_in_vocab", "app.common.validation.not_in_vocab", "")
		}
	}
	if constV, present := schema["const"]; present {
		if !jsonValueEquals(constV, value) {
			at("schema_mismatch", kmsg("app.common.validation.must_equal", map[string]any{"value": SerializeExtJSON(nativeToValue(constV))}), "")
		}
	}
	if sv, ok := value.(string); ok {
		vlen := jsStrlen(sv)
		if minl, ok2 := schema["minLength"]; ok2 && isNumericLiteral(minl) && float64(vlen) < numFloat(minl) {
			at("too_small", kmsg("app.common.validation.min_chars", map[string]any{"count": minl}), "")
		}
		if maxl, ok2 := schema["maxLength"]; ok2 && isNumericLiteral(maxl) && float64(vlen) > numFloat(maxl) {
			at("too_big", kmsg("app.common.validation.max_chars", map[string]any{"count": maxl}), "")
		}
		formatFailed := false
		if fmtName, ok2 := schema["format"].(string); ok2 {
			if check, ok3 := formatChecks[fmtName]; ok3 {
				if !check(sv) {
					formatFailed = true
					at("invalid_string", "app.common.validation."+fmtName, "")
				}
			}
		}
		if !formatFailed {
			if pattern, ok2 := schema["pattern"].(string); ok2 {
				if rx, err := regexp.Compile(pattern); err == nil {
					if !rx.MatchString(sv) {
						at("invalid_string", "app.common.validation.regex_mismatch", "")
					}
				}
			}
		}
	}
	if isNumericLiteral(value) {
		num := numFloat(value)
		if minv, ok2 := schema["minimum"]; ok2 && isNumericLiteral(minv) && num < numFloat(minv) {
			at("too_small", kmsg("app.common.validation.minimum", map[string]any{"min": minv}), "")
		}
		if maxv, ok2 := schema["maximum"]; ok2 && isNumericLiteral(maxv) && num > numFloat(maxv) {
			at("too_big", kmsg("app.common.validation.maximum", map[string]any{"max": maxv}), "")
		}
		if emin, ok2 := schema["exclusiveMinimum"]; ok2 && isNumericLiteral(emin) && num <= numFloat(emin) {
			at("too_small", kmsg("app.common.validation.exclusive_minimum", map[string]any{"min": emin}), "")
		}
		if emax, ok2 := schema["exclusiveMaximum"]; ok2 && isNumericLiteral(emax) && num >= numFloat(emax) {
			at("too_big", kmsg("app.common.validation.exclusive_maximum", map[string]any{"max": emax}), "")
		}
		if mof, ok2 := schema["multipleOf"]; ok2 && isNumericLiteral(mof) && numFloat(mof) != 0 {
			if math.Mod(num, numFloat(mof)) != 0 {
				at("schema_mismatch", kmsg("app.common.validation.multiple_of", map[string]any{"of": mof}), "")
			}
		}
	}
	if arr := asSlice(value); arr != nil {
		if mini, ok2 := schema["minItems"]; ok2 && isNumericLiteral(mini) && float64(len(arr)) < numFloat(mini) {
			at("too_small", kmsg("app.common.validation.min_items", map[string]any{"count": mini}), "")
		}
		if maxi, ok2 := schema["maxItems"]; ok2 && isNumericLiteral(maxi) && float64(len(arr)) > numFloat(maxi) {
			at("too_big", kmsg("app.common.validation.max_items", map[string]any{"count": maxi}), "")
		}
		if items := asMap(schema["items"]); items != nil {
			for i, item := range arr {
				out = append(out, JSONSchemaCheck(item, items, path+"["+strconv.Itoa(i)+"]")...)
			}
		}
	}
	if obj := asMap(value); obj != nil {
		if req := asSlice(schema["required"]); req != nil {
			for _, k := range req {
				if ks, ok2 := k.(string); ok2 {
					if _, present := obj[ks]; !present {
						at("required", "app.common.validation.required", jsonJoinPath(path, ks))
					}
				}
			}
		}
		properties := asMap(schema["properties"])
		additional := asMap(schema["additionalProperties"])
		for key, v := range obj {
			var prop map[string]any
			if properties != nil {
				prop = asMap(properties[key])
			}
			if prop != nil {
				out = append(out, JSONSchemaCheck(v, prop, jsonJoinPath(path, key))...)
			} else if additional != nil {
				out = append(out, JSONSchemaCheck(v, additional, jsonJoinPath(path, key))...)
			}
		}
	}
	return out
}


var formatChecks = map[string]func(string) bool{
	"email":       isEmail,
	"uuid":        isUUID,
	"uri":         isValidURL,
	"url":         isValidURL,
	"date-time":   isDatetime,
	"date":        isIsoDate,
	"time":        isClockTime,
	"identifier":  isIdentifier,
	"snake_key":   isSnakeKey,
	"dotted_key":  isDottedKey,
	"dotted_glob": isDottedGlob,
	"slug":        isSlug,
	"no_space":    isNoSpace,
	"lang":        isLang,
}

// --- decimal exactness ---

// decimalOf — accepts Decimal instances, canonical/wire strings, bigints
// (the wire integer form) and floats. A float converts through its
// shortest-roundtrip decimal text — never through the binary expansion.
func decimalOf(value any) (decimal.Decimal, bool) {
	switch v := value.(type) {
	case decimal.Decimal:
		return v, true
	case *big.Int:
		return decimal.FromBigInt(new(big.Int).Set(v), 0), true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return decimal.Decimal{}, false
		}
		d, err := decimal.TryFromNumber(v)
		if err != nil {
			return decimal.Decimal{}, false
		}
		return d, true
	case string:
		trimmed := v
		if len(trimmed) > 0 && (trimmed[0] == ' ' || trimmed[0] == '\t' || trimmed[0] == '\n' || trimmed[len(trimmed)-1] == ' ' || trimmed[len(trimmed)-1] == '\t' || trimmed[len(trimmed)-1] == '\n') {
			trimmed = stringsTrimSpace(v)
			if trimmed == "" {
				trimmed = v // empty-after-strip stays as-is → parse error path
			}
		}
		d, err := decimal.TryParse(trimmed)
		if err != nil {
			return decimal.Decimal{}, false
		}
		return d, true
	}
	return decimal.Decimal{}, false
}

func stringsTrimSpace(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}
