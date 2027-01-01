// fieldvalidation_entity.go — check_field_value + check_entity_fields, the
// completion of the field_validation.py port: per-column type coherence and
// the entity-level composition (required/managed/immutable/write_once and
// the iana pair atomicity). Same byte-parity doctrine.

package core

import (
	"math"
	"math/big"
	"regexp"
	"time"

	decimal "github.com/michaelsogos/primebrick-decimal-go/v3"
)

func isNumericColumn(col map[string]any) bool {
	return NumericKindOf(col) != ""
}

func isJSONColumn(col map[string]any) bool {
	pg := strValOf(col, "pg_type")
	return strValOf(col, "format") == "json" || pg == "jsonb" || pg == "json"
}

// numCompare — magnitude comparison across bigint/float (exactness fringe:
// bigints beyond float64 precision never appear against float bounds in any
// measured path — ledgered in the wave plan).
func numCompare(a, b any) int {
	return compareFloat(numFloat(a), numFloat(b))
}

func compareFloat(x, y float64) int {
	if x < y {
		return -1
	}
	if x > y {
		return 1
	}
	return 0
}

// CheckFieldValue — the per-column machine: type coherence, format vocabulary,
// numeric exactness, json_schema embedding, sequence directives. `required`
// is handled by the caller (CheckEntityFields).
func CheckFieldValue(col map[string]any, value any, path string) []FieldIssue {
	p := path
	if p == "" {
		p = strValOf(col, "key")
	}
	out := []FieldIssue{}
	at := func(code, message, sub string) {
		pp := sub
		if pp == "" {
			pp = p
		}
		out = append(out, fieldIssue(pp, code, message))
	}
	if strValOf(col, "format") == "sequence" {
		dir := ParseSequenceDirective(value)
		if dir == nil {
			at("schema_mismatch", "app.common.validation.sequence_directive", "")
			return out
		}
		seq := asMap(dir["seq"])
		if seq != nil {
			if pattern, ok := seq["pattern"].(string); ok {
				if maxl, ok2 := col["max_length"]; ok2 && isNumericLiteral(maxl) {
					if parsed, err := ParseSequencePattern(pattern); err == nil {
						start := 0
						if sv, ok3 := seq["start"].(*big.Int); ok3 && sv.IsInt64() {
							start = int(sv.Int64())
						}
						tz := ""
						if tzs, ok3 := seq["tz"].(string); ok3 {
							tz = tzs
						}
						rendered, rerr := RenderSequenceValue(parsed, start, time.Now().UTC(), tz, nil)
						if rerr == nil {
							// {sez} partitions are supplied at write — the resolver enforces;
							// a render failure here never fails the value.
							if float64(jsStrlen(rendered)) > numFloat(maxl) {
								at("too_big", kmsg("app.common.validation.max_chars", map[string]any{"count": maxl}), "")
							}
						}
					}
				}
			}
		}
		return out
	}
	if strValOf(col, "type") == "boolean" || strValOf(col, "pg_type") == "boolean" {
		if _, ok := value.(bool); !ok {
			at("invalid_type", expectedTypeMsg([]any{"boolean"}), "")
		}
		return out
	}
	if isNumericColumn(col) {
		if NumericKindOf(col) == "decimal" {
			d, ok := decimalOf(value)
			if !ok {
				at("invalid_type", expectedTypeMsg([]any{"number"}), "")
				return out
			}
			if bv, ok2 := col["unsigned"]; ok2 && bv == true {
				if decimal.Signum(d) < 0 {
					at("too_small", kmsg("app.common.validation.minimum", map[string]any{"min": 0.0}), "")
				}
			}
			if minv, ok2 := col["min"]; ok2 && isNumericLiteral(minv) {
				if decimal.Cmp(d, decimal.Dec(minv)) < 0 {
					at("too_small", kmsg("app.common.validation.minimum", map[string]any{"min": minv}), "")
				}
			}
			if maxv, ok2 := col["max"]; ok2 && isNumericLiteral(maxv) {
				if decimal.Cmp(d, decimal.Dec(maxv)) > 0 {
					at("too_big", kmsg("app.common.validation.maximum", map[string]any{"max": maxv}), "")
				}
			}
			return out
		}
		if !isNumericLiteral(value) {
			at("invalid_type", expectedTypeMsg([]any{"number"}), "")
			return out
		}
		if fv, ok := value.(float64); ok && math.IsNaN(fv) {
			at("invalid_type", expectedTypeMsg([]any{"number"}), "")
			return out
		}
		num := value
		if bv, ok2 := col["unsigned"]; ok2 && bv == true {
			if numFloat(num) < 0 {
				at("too_small", kmsg("app.common.validation.minimum", map[string]any{"min": 0.0}), "")
			}
		}
		if minv, ok2 := col["min"]; ok2 && isNumericLiteral(minv) {
			if numCompare(num, minv) < 0 {
				at("too_small", kmsg("app.common.validation.minimum", map[string]any{"min": minv}), "")
			}
		}
		if maxv, ok2 := col["max"]; ok2 && isNumericLiteral(maxv) {
			if numCompare(num, maxv) > 0 {
				at("too_big", kmsg("app.common.validation.maximum", map[string]any{"max": maxv}), "")
			}
		}
		return out
	}
	if isJSONColumn(col) {
		if schema := asMap(col["json_schema"]); schema != nil {
			for _, i := range JSONSchemaCheck(value, schema, "") {
				code := i.Code
				if code == "invalid_type" {
					code = "schema_mismatch"
				}
				sub := p
				if i.Path != "" {
					sub = jsonJoinPath(p, i.Path)
				}
				at(code, i.Message, sub)
			}
		}
		return out
	}
	sv, ok := value.(string)
	if !ok {
		at("invalid_type", expectedTypeMsg([]any{"string"}), "")
		return out
	}
	vlen := jsStrlen(sv)
	if maxl, ok2 := col["max_length"]; ok2 && isNumericLiteral(maxl) && float64(vlen) > numFloat(maxl) {
		at("too_big", kmsg("app.common.validation.max_chars", map[string]any{"count": maxl}), "")
	}
	if minl, ok2 := col["min_length"]; ok2 && isNumericLiteral(minl) && float64(vlen) < numFloat(minl) {
		at("too_small", kmsg("app.common.validation.min_chars", map[string]any{"count": minl}), "")
	}
	issuesBeforeFormat := len(out)
	fmtName := strValOf(col, "format")
	fmtFail := func() {
		if fmtName != "" {
			at("invalid_string", "app.common.validation."+fmtName, "")
		}
	}
	switch fmtName {
	case "email":
		if !isEmail(sv) {
			fmtFail()
		}
	case "url":
		if !isValidURL(sv) {
			fmtFail()
		}
	case "nats_subject":
		if !isValidNatsSubject(sv) {
			fmtFail()
		}
	case "schedule_spec":
		specErr := ScheduleSpecError(sv)
		if specErr == "below_min_interval" {
			at("schema_mismatch", "app.common.validation.schedule_spec_min_interval", "")
		} else if specErr != "" {
			fmtFail()
		}
	case "color_hex":
		if !isColorHex(sv) {
			fmtFail()
		}
	case "phone":
		if !isPhone(sv) {
			fmtFail()
		}
	case "date":
		if !isIsoDate(sv) {
			fmtFail()
		}
	case "datetime":
		if !isDatetime(sv) {
			fmtFail()
		}
	case "time":
		if !isClockTime(sv) {
			fmtFail()
		}
	case "identifier":
		if !isIdentifier(sv) {
			fmtFail()
		}
	case "snake_key":
		if !isSnakeKey(sv) {
			fmtFail()
		}
	case "dotted_key":
		if !isDottedKey(sv) {
			fmtFail()
		}
	case "dotted_glob":
		if !isDottedGlob(sv) {
			fmtFail()
		}
	case "slug":
		if !isSlug(sv) {
			fmtFail()
		}
	case "no_space":
		if !isNoSpace(sv) {
			fmtFail()
		}
	case "lang":
		if !isLang(sv) {
			fmtFail()
		}
	case "sequence_pattern":
		if _, err := ParseSequencePattern(sv); err != nil {
			fmtFail()
		}
	case "revive_interval":
		if ParseReviveSpec(sv) == nil {
			fmtFail()
		}
	case "revive_offset":
		if ParseGraceSpec(sv) == nil {
			fmtFail()
		}
	}
	if len(out) == issuesBeforeFormat {
		if pattern, ok2 := col["pattern"].(string); ok2 && pattern != "" {
			if rx, err := regexp.Compile(pattern); err == nil {
				// python re.search — unanchored scan
				if !rx.MatchString(sv) {
					at("invalid_string", "app.common.validation.regex_mismatch", "")
				}
			}
		}
	}
	if strValOf(col, "type") == "badge" {
		if badge := asMap(col["badge"]); badge != nil {
			if vocab := asMap(badge["values"]); vocab != nil {
				if entries := asSlice(value); entries != nil {
					bad := false
					for _, entry := range entries {
						es, ok2 := entry.(string)
						if !ok2 {
							bad = true
							break
						}
						if _, present := vocab[es]; !present {
							bad = true
							break
						}
					}
					if bad {
						at("not_in_vocab", "app.common.validation.not_in_vocab", "")
					}
				} else if keystr, ok2 := value.(string); ok2 {
					if _, present := vocab[keystr]; !present {
						at("not_in_vocab", "app.common.validation.not_in_vocab", "")
					}
				} else {
					// non-string scalar against the vocab — python `value not in vocab`
					// on a non-string key: never present
					at("not_in_vocab", "app.common.validation.not_in_vocab", "")
				}
			}
		}
	}
	return out
}

// CheckEntityFields — the entity-level composition. Required = `nullable is
// False` AND client-writable: audited columns, meta uid, managed columns,
// calculated/virtual kinds, seq-bound and db_default columns are system-
// managed — an absent one is NOT a violation. Presence semantics are the
// reference contract verbatim: KEY presence, never value-nullness. Unknown
// entity keys are ignored.
func CheckEntityFields(meta map[string]any, entity map[string]any, partial bool, existing map[string]any) []FieldIssue {
	out := []FieldIssue{}
	columns := asSlice(meta["columns"])
	uid := strValOf(meta, "uid")
	for _, colRaw := range columns {
		col := asMap(colRaw)
		if col == nil {
			continue
		}
		key := strValOf(col, "key")
		value, present := entity[key]
		if !present {
			managed := col["audited"] == true ||
				(uid != "" && key == uid) ||
				col["managed"] == true ||
				strValOf(col, "kind") == "calculated" ||
				strValOf(col, "kind") == "virtual" ||
				col["seq"] != nil ||
				col["db_default"] == true
			if !partial && col["nullable"] == false {
				if _, hasNullable := col["nullable"]; hasNullable && !managed {
					out = append(out, fieldIssue(key, "required", "app.common.validation.required"))
				}
			}
			continue
		}
		if partial && col["immutable"] == true {
			out = append(out, fieldIssue(key, "immutable", "app.common.validation.immutable"))
			continue
		}
		if partial && col["write_once"] == true && existing != nil {
			cur, curPresent := existing[key]
			if curPresent && cur != nil {
				if curs, ok := cur.(string); !ok || curs != "" {
					out = append(out, fieldIssue(key, "write_once", "app.common.validation.write_once"))
					continue
				}
			}
		}
		if value == nil {
			if col["nullable"] == false {
				out = append(out, fieldIssue(key, "required", "app.common.validation.required"))
			}
			continue
		}
		if vs, ok := value.(string); ok && vs == "" {
			if col["nullable"] == false {
				out = append(out, fieldIssue(key, "required", "app.common.validation.required"))
			}
			continue
		}
		out = append(out, CheckFieldValue(col, value, key)...)
	}
	// iana pair atomicity — the instant column carries datetime_iana_toggle
	// with record_iana_field naming its zone companion; the pair must be
	// both-present or both-absent (KEY presence). The issue lands on the
	// missing member.
	for _, colRaw := range columns {
		col := asMap(colRaw)
		if col == nil {
			continue
		}
		toggle := asMap(col["datetime_iana_toggle"])
		if toggle == nil {
			continue
		}
		zoneKey := strValOf(toggle, "record_iana_field")
		if zoneKey == "" {
			continue
		}
		instantKey := strValOf(col, "key")
		_, hasInstant := entity[instantKey]
		_, hasZone := entity[zoneKey]
		if hasInstant != hasZone {
			missing := zoneKey
			if !hasInstant {
				missing = instantKey
			}
			out = append(out, fieldIssue(missing, "incomplete_pair", "app.common.validation.incomplete_pair"))
		}
	}
	return out
}
