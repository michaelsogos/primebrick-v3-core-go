// floatprint — the ECMAScript-exact float formatting layer.
//
// The wire contract prints IEEE754 doubles exactly as JavaScript does
// (ECMA-262 Number::toString): shortest roundtrip digits, ECMA notation
// policy. Measured arbitration (go-lane TIC GO-W02, 250,215 doubles
// compared — boundary cases plus 200k random bit patterns): Go strconv
// produces the SAME shortest digits as JavaScript in 100% of cases — the
// divergences are notation policy alone (Go chooses exponent form far
// earlier) plus negative zero. This file is the policy layer over the
// stdlib digit generation — internal implementation, zero dependencies,
// exactly as the arbitration ratified.
package core

import (
	"math"
	"strconv"
	"strings"
)

// printFloat renders v exactly as ECMAScript's number-to-string, with the
// JSON.stringify non-finite concession: NaN and ±Infinity serialize as the
// `null` token (the JSON.stringify behavior the reference wire rides on —
// JSON has no non-finite literal).
func printFloat(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "null"
	}
	if v == 0 {
		// covers -0: JavaScript prints negative zero as "0" unconditionally
		return "0"
	}
	neg := math.Signbit(v)
	a := math.Abs(v)

	// strconv 'e' format with precision -1: shortest-roundtrip digits in
	// normalized scientific form d[.ddd]e±XX — one digit before the point,
	// so the exponent is the decimal point position minus one in ECMA terms.
	s := strconv.FormatFloat(a, 'e', -1, 64)
	ePos := strings.IndexByte(s, 'e')
	mantissa := s[:ePos]
	exp, _ := strconv.Atoi(s[ePos+1:])

	digits := mantissa[:1]
	if dot := strings.IndexByte(mantissa, '.'); dot >= 0 {
		digits += mantissa[dot+1:]
	}
	k := len(digits)
	n := exp + 1 // value = digits × 10^(n-k), ECMA's canonical decomposition

	var out string
	switch {
	case k <= n && n <= 21:
		// integer form: digits followed by zeros — 42, 1e20
		out = digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		// point inside the digits — 1.5, 123.456
		out = digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		// small fractional: 0.000001 — leading zeros then digits
		out = "0." + strings.Repeat("0", -n) + digits
	default:
		// scientific: 1e+21, 1.5e-7 — ECMA writes the exponent of the FIRST
		// digit position (n-1) with an explicit sign always
		var sb strings.Builder
		sb.WriteByte(digits[0])
		if k > 1 {
			sb.WriteByte('.')
			sb.WriteString(digits[1:])
		}
		sb.WriteByte('e')
		e := n - 1
		if e >= 0 {
			sb.WriteByte('+')
		} else {
			sb.WriteByte('-')
			e = -e
		}
		sb.WriteString(strconv.Itoa(e))
		out = sb.String()
	}
	if neg {
		return "-" + out
	}
	return out
}
