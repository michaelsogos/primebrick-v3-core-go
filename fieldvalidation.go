// fieldvalidation.go — port of primebrick-v3-core/src/field-validation.ts
// through the python mirror core-py field_validation.py, verbatim semantics.
//
// The byte notes ledgered in the python header are binding here:
//   - string length counts UTF-16 code units (JavaScript semantics), never
//     bytes and never runes — astral characters count 2.
//   - bool is NEVER numeric — the exclusion runs before every numeric gate
//     (in Go the types are distinct, so the exclusion holds by construction).
//   - wire integers materialize as *big.Int (the ext-json truth); float64
//     values are IEEE doubles; decimal exactness flows through decimal-go.
//   - datetime parsing implements the ISO/RFC3339-ish subset deliberately —
//     the lenient month-name forms are NOT contract in any vector.
//   - URL acceptance is the structural scheme/authority emulation, never
//     WHATWG exotica.
//
// Input representation: go-native trees (map[string]any / []any / string /
// bool / float64 / *big.Int / nil) — the adapters convert the wire form at
// the boundary; this machine never sees core.Value wrappers.

package core

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

)

// FieldIssue — one validation failure: path/code/message, the wire shape.
type FieldIssue struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func fieldIssue(path, code, message string) FieldIssue {
	return FieldIssue{Path: path, Code: code, Message: message}
}

// jsStrlen — string length in UTF-16 code units, the JavaScript semantics.
func jsStrlen(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// --- heterogeneous-tree helpers ---

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func isBigInt(v any) bool {
	_, ok := v.(*big.Int)
	return ok
}

// isNumericLiteral — python isinstance(v,(int,float)) not bool: bigint or float.
func isNumericLiteral(v any) bool {
	if _, ok := v.(*big.Int); ok {
		return true
	}
	_, ok := v.(float64)
	return ok
}

func numFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case *big.Int:
		f, _ := new(big.Float).SetInt(n).Float64()
		return f
	}
	return math.NaN()
}

func isIntValued(v any) bool {
	if b, ok := v.(*big.Int); ok {
		return b != nil
	}
	if f, ok := v.(float64); ok {
		return f == math.Trunc(f) && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return false
}

// kmsg — the parameterized message key: `key|{json-params}` — the params are
// serialized through the canonical ext-json dumps, byte-exact. No params →
// the bare key.
func kmsg(key string, params map[string]any) string {
	if params == nil {
		return key
	}
	return key + "|" + SerializeExtJSON(nativeToValue(params))
}

// nativeToValue — go-native tree → core.Value (the canonical constructor path).
func nativeToValue(v any) Value {
	switch t := v.(type) {
	case nil:
		return Null()
	case bool:
		return Bool(t)
	case string:
		return Str(t)
	case float64:
		return Number(t)
	case int:
		return BigInt(big.NewInt(int64(t)))
	case *big.Int:
		return BigInt(new(big.Int).Set(t))
	case []any:
		items := make([]Value, len(t))
		for i, it := range t {
			items[i] = nativeToValue(it)
		}
		return Array(items...)
	case map[string]any:
		obj := NewOrderedObject()
		for _, k := range sortedKeys(t) {
			obj.Set(k, nativeToValue(t[k]))
		}
		return Object(obj)
	}
	return Null()
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

func jsonJoinPath(base, key string) string {
	if base == "" {
		return key
	}
	return base + "." + key
}

// --- scalar format vocabulary (exact reference regexes) ---

var emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func isEmail(v string) bool { return emailRe.MatchString(v) }

var urlShapeRe = regexp.MustCompile(`(?s)^([A-Za-z][A-Za-z0-9+.-]*):(//)?(.*)$`)

// isValidURL — scheme+authority structural check; the WHATWG exotica are
// ledgered fringe. Length cap 2083, no whitespace/control characters.
func isValidURL(v string) bool {
	if len(v) == 0 || len(v) > 2083 {
		return false
	}
	for _, ch := range v {
		if unicode.IsSpace(ch) || ch < 0x20 {
			return false
		}
	}
	m := urlShapeRe.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	scheme := strings.ToLower(m[1])
	rest := m[3]
	switch scheme {
	case "http", "https", "ws", "wss", "ftp":
		if !strings.HasPrefix(strings.ToLower(v), scheme+"://") {
			return false
		}
		authority := rest
		if i := strings.IndexAny(authority, "/?#"); i >= 0 {
			authority = authority[:i]
		}
		if authority == "" {
			return false
		}
	}
	return true
}

var subjectSegmentRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func isValidNatsSubject(subject string) bool {
	if len(subject) == 0 {
		return false
	}
	for _, ch := range subject {
		if unicode.IsSpace(ch) {
			return false
		}
	}
	segs := strings.Split(subject, ".")
	for i, s := range segs {
		if s == "*" {
			continue
		}
		if s == ">" {
			return i == len(segs)-1
		}
		if !subjectSegmentRe.MatchString(s) {
			return false
		}
	}
	return true
}

var colorHexRe = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)

func isColorHex(v string) bool { return colorHexRe.MatchString(v) }

var isoDateShapeRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func isIsoDate(v string) bool {
	if !isoDateShapeRe.MatchString(v) {
		return false
	}
	y, _ := strconv.Atoi(v[0:4])
	mo, _ := strconv.Atoi(v[5:7])
	d, _ := strconv.Atoi(v[8:10])
	if y < 1 || mo < 1 || mo > 12 || d < 1 || d > daysInMonth(y, mo) {
		return false
	}
	return true
}

func daysInMonth(year, month int) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	}
	return 0
}

var clockTimeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d(:[0-5]\d)?$`)

func isClockTime(v string) bool { return clockTimeRe.MatchString(v) }

var digitEndZRe = regexp.MustCompile(`\dZ$`)

// parseInstant — deterministic ISO subset: date-only pins midnight, a space
// separator folds to 'T' (first occurrence, only when no T present), trailing
// Z folds to +00:00, naive values read as UTC — never ambient wall-clock.
func parseInstant(text string) (time.Time, error) {
	t := strings.TrimSpace(text)
	if isoDateShapeRe.MatchString(t) {
		t = t + "T00:00:00"
	}
	if strings.Contains(t, " ") && !strings.Contains(t, "T") {
		t = strings.Replace(t, " ", "T", 1)
	}
	if digitEndZRe.MatchString(t) {
		t = t[:len(t)-1] + "+00:00"
	}
	layouts := []string{
		"2006-01-02T15:04:05.999999999-07:00",
		"2006-01-02T15:04:05-07:00",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04-07:00",
		"2006-01-02T15:04",
		"2006-01-02T15-07:00",
		"2006-01-02T15",
	}
	for _, layout := range layouts {
		if dt, err := time.Parse(layout, t); err == nil {
			return dt, nil
		}
	}
	return time.Time{}, errInstantParse
}

var errInstantParse = errInstant()

type instantParseError struct{}

func (instantParseError) Error() string { return "unparseable instant" }
func errInstant() error                 { return instantParseError{} }

func isDatetime(v string) bool {
	if strings.TrimSpace(v) == "" {
		return false
	}
	_, err := parseInstant(strings.TrimSpace(v))
	return err == nil
}

var phoneRe = regexp.MustCompile(`^\+?[0-9][0-9 ()-]{4,}$`)

func isPhone(v string) bool { return phoneRe.MatchString(v) }

// --- schedule machinery ---

var everyRe = regexp.MustCompile(`^@every\s+(\d+)([smhd])$`)
var everyUnitMs = map[string]int64{"s": 1000, "m": 60000, "h": 3600000, "d": 86400000}

// MinScheduleIntervalMs — the floor: tighter cadences are refused.
const MinScheduleIntervalMs int64 = 60000

func scheduleEveryMs(spec string) (int64, bool) {
	m := everyRe.FindStringSubmatch(strings.TrimSpace(spec))
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, false
	}
	return n * everyUnitMs[m[2]], true
}

var cronMonthNames = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}
var cronDowNames = map[string]int{
	"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
}

var cronRanges = [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}

var digitsRe = regexp.MustCompile(`^\d+$`)

func cronAtomValue(tok string, fieldIdx int) (int, bool) {
	if fieldIdx == 3 {
		if v, ok := cronMonthNames[strings.ToLower(tok)]; ok {
			return v, true
		}
	}
	if fieldIdx == 4 {
		if v, ok := cronDowNames[strings.ToLower(tok)]; ok {
			return v, true
		}
	}
	if !digitsRe.MatchString(tok) {
		return 0, false
	}
	v, err := strconv.Atoi(tok)
	if err != nil {
		return 0, false
	}
	return v, true
}

func cronFieldValid(field string, fieldIdx int) bool {
	lo, hi := cronRanges[fieldIdx][0], cronRanges[fieldIdx][1]
	bound := func(v int, ok bool) bool {
		return ok && v >= lo && v <= hi
	}
	for _, part := range strings.Split(field, ",") {
		if part == "" || part == "?" {
			return part == "?" && (fieldIdx == 2 || fieldIdx == 4)
		}
		slash := strings.Split(part, "/")
		if len(slash) > 2 {
			return false
		}
		base := slash[0]
		if len(slash) == 2 {
			step := slash[1]
			if !digitsRe.MatchString(step) {
				return false
			}
			sv, err := strconv.Atoi(step)
			if err != nil || sv == 0 {
				return false
			}
		}
		if base == "*" {
			continue
		}
		rng := strings.Split(base, "-")
		if len(rng) > 2 {
			return false
		}
		if v, ok := cronAtomValue(rng[0], fieldIdx); !bound(v, ok) {
			return false
		}
		if len(rng) == 2 {
			if v, ok := cronAtomValue(rng[1], fieldIdx); !bound(v, ok) {
				return false
			}
		}
	}
	return true
}

// ScheduleSpecError — "invalid" | "below_min_interval" | "" for valid: the
// floor gets its own key so the form can say WHY, not just THAT.
func ScheduleSpecError(raw any) string {
	s, ok := raw.(string)
	if !ok {
		return "invalid"
	}
	spec := strings.TrimSpace(s)
	if spec == "" {
		return "invalid"
	}
	if strings.HasPrefix(spec, "@every") {
		ms, ok2 := scheduleEveryMs(spec)
		if !ok2 {
			return "invalid"
		}
		if ms < MinScheduleIntervalMs {
			return "below_min_interval"
		}
		return ""
	}
	if strings.HasPrefix(spec, "@at") {
		rest := strings.TrimSpace(spec[3:])
		if rest != "" && isDatetime(rest) {
			return ""
		}
		return "invalid"
	}
	if strings.HasPrefix(spec, "@") {
		return "invalid"
	}
	parts := strings.Fields(spec)
	if len(parts) != 5 {
		return "invalid"
	}
	for i, f := range parts {
		if !cronFieldValid(f, i) {
			return "invalid"
		}
	}
	return ""
}

// IsValidScheduleSpec — the boolean gate over ScheduleSpecError.
func IsValidScheduleSpec(raw any) bool { return ScheduleSpecError(raw) == "" }

// --- identifier family ---

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var identifierRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$`)
var snakeKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
var dottedKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
var dottedGlobRe = regexp.MustCompile(`^([a-z][a-z0-9_]*|\*)(\.([a-z][a-z0-9_]*|\*))*$`)
var slugRe = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
var noSpaceRe = regexp.MustCompile(`^\S+$`)
var langRe = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-zA-Z0-9]{2,8})*$`)

func isIdentifier(v string) bool  { return identifierRe.MatchString(v) }
func isSnakeKey(v string) bool    { return snakeKeyRe.MatchString(v) }
func isDottedKey(v string) bool   { return dottedKeyRe.MatchString(v) }
func isDottedGlob(v string) bool  { return dottedGlobRe.MatchString(v) }
func isSlug(v string) bool        { return slugRe.MatchString(v) }
func isNoSpace(v string) bool     { return noSpaceRe.MatchString(v) }
func isLang(v string) bool        { return langRe.MatchString(v) }
func isUUID(v string) bool        { return uuidRe.MatchString(v) }
