// sequence.go — the closed-grammar sequence pattern parser, port of the
// reference `primebrick-v3-core/src/sequence.ts` parseSequencePattern.
//
// Hand-written ex-novo (GO-W05-D1, ledgered): the canonical mirror home is
// core — the same placement as core-py/core-rs, pre-building the piece the
// future sequence-runtime wave consumes. Byte-exact error texts: the parse
// failures are contract — the derivation machine refuses malformed sequence
// declarations with these exact strings.
//
// Fidelity note: the width suffix parses with JavaScript Number() semantics
// (whitespace-tolerant, hex/binary/octal prefixes, e-notation) — never
// strconv: `{seq:0x10}` is width 16 in the reference and here alike.

package core

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// SequenceDateToken — the date tokens participating in period_key.
type SequenceDateToken string

// SequenceTimeToken — cosmetic claim-time stamps, never in period_key.
type SequenceTimeToken string

// SequenceSezToken — the sezionale slots, positional per token.
type SequenceSezToken string

// SequencePeriodKind — counter-identity granularity implied by date tokens.
type SequencePeriodKind string

const (
	SeqPeriodNone    SequencePeriodKind = "none"
	SeqPeriodYear    SequencePeriodKind = "year"
	SeqPeriodQuarter SequencePeriodKind = "quarter"
	SeqPeriodMonth   SequencePeriodKind = "month"
	SeqPeriodDay     SequencePeriodKind = "day"
)

// SequenceSegment — one segment of the parsed pattern, tagged union.
type SequenceSegment struct {
	Kind  string // "literal" | "counter" | "date" | "time" | "sez"
	Text  string // literal text (kind == literal)
	Width int    // pad width (kind == counter)
	Token string // the date/time token or sez slot name
}

// SequencePattern — the parsed pattern, mirror of the reference interface.
type SequencePattern struct {
	Source       string
	Segments     []SequenceSegment
	CounterWidth int
	PeriodKind   SequencePeriodKind
	SezSlots     []string
}

const maxCounterWidth = 19 // bigint capacity — PG signed 64-bit, 19 digits

var seqDateTokens = map[string]bool{"yyyy": true, "yy": true, "MM": true, "dd": true, "q": true}
var seqTimeTokens = map[string]bool{"HH": true, "hh": true, "mm": true, "ss": true}
var seqSezTokens = map[string]bool{"sez": true, "sez2": true, "sez3": true}

var seqTokenPeriod = map[string]SequencePeriodKind{
	"yyyy": SeqPeriodYear,
	"yy":   SeqPeriodYear,
	"q":    SeqPeriodQuarter,
	"MM":   SeqPeriodMonth,
	"dd":   SeqPeriodDay,
}

var seqPeriodOrder = []SequencePeriodKind{SeqPeriodNone, SeqPeriodYear, SeqPeriodQuarter, SeqPeriodMonth, SeqPeriodDay}

func seqPeriodIndex(p SequencePeriodKind) int {
	for i, v := range seqPeriodOrder {
		if v == p {
			return i
		}
	}
	return -1
}

// jsNumber — JavaScript Number() acceptance semantics: trims whitespace,
// empty → 0, decimal with optional exponent, hex/binary/octal 0x/0b/0o
// prefixes, Infinity. Returns (value, ok) — ok=false mirrors NaN.
func jsNumber(text string) (float64, bool) {
	s := strings.TrimSpace(text)
	if s == "" {
		return 0, true
	}
	// Infinity — JS accepts both signs, never finite arithmetic here.
	if s == "Infinity" || s == "+Infinity" {
		return math.Inf(1), true
	}
	if s == "-Infinity" {
		return math.Inf(-1), true
	}
	b := []byte(s)
	i := 0
	neg := false
	if i < len(b) && (b[i] == '+' || b[i] == '-') {
		neg = b[i] == '-'
		i++
	}
	// hex/binary/octal prefixes — integer digits only, JS semantics.
	if i+1 < len(b) && b[i] == '0' && (b[i+1] == 'x' || b[i+1] == 'X' || b[i+1] == 'b' || b[i+1] == 'B' || b[i+1] == 'o' || b[i+1] == 'O') {
		base := 16
		if b[i+1] == 'b' || b[i+1] == 'B' {
			base = 2
		}
		if b[i+1] == 'o' || b[i+1] == 'O' {
			base = 8
		}
		i += 2
		if i >= len(b) {
			return 0, false
		}
		val := 0.0
		digits := 0
		for ; i < len(b); i++ {
			var d int
			switch {
			case b[i] >= '0' && b[i] <= '9':
				d = int(b[i] - '0')
			case b[i] >= 'a' && b[i] <= 'f':
				d = int(b[i]-'a') + 10
			case b[i] >= 'A' && b[i] <= 'F':
				d = int(b[i]-'A') + 10
			default:
				return 0, false
			}
			if d >= base {
				return 0, false
			}
			val = val*float64(base) + float64(d)
			digits++
		}
		if digits == 0 {
			return 0, false
		}
		if neg {
			val = -val
		}
		return val, true
	}
	// decimal: [digits][.digits][eE[+-]digits] — fullmatch.
	digitsBefore := 0
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		i++
		digitsBefore++
	}
	digitsAfter := 0
	if i < len(b) && b[i] == '.' {
		i++
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
			digitsAfter++
		}
	}
	if digitsBefore == 0 && digitsAfter == 0 {
		return 0, false
	}
	if i < len(b) && (b[i] == 'e' || b[i] == 'E') {
		i++
		if i < len(b) && (b[i] == '+' || b[i] == '-') {
			i++
		}
		expDigits := 0
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
			expDigits++
		}
		if expDigits == 0 {
			return 0, false
		}
	}
	if i != len(b) {
		return 0, false
	}
	// the acceptance set matched decimal syntax — strconv is exact here.
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// ParseSequencePattern — the construction gate: anything outside the closed
// grammar errors, so an invalid pattern can never be persisted nor accepted
// on the wire. Error texts are byte-exact contract.
func ParseSequencePattern(source string) (*SequencePattern, error) {
	if source == "" {
		return nil, errors.New("sequence pattern must be a non-empty string")
	}
	var segments []SequenceSegment
	seenDates := map[string]bool{}
	seenTimes := map[string]bool{}
	seenSez := map[string]bool{}
	counterWidth := 0
	counters := 0
	literal := strings.Builder{}

	flush := func() {
		if literal.Len() > 0 {
			segments = append(segments, SequenceSegment{Kind: "literal", Text: literal.String()})
			literal.Reset()
		}
	}

	for i := 0; i < len(source); i++ {
		ch := source[i]
		if ch == '{' {
			if i+1 < len(source) && source[i+1] == '{' {
				literal.WriteByte('{')
				i++
				continue
			}
			end := strings.IndexByte(source[i+1:], '}')
			if end == -1 {
				return nil, fmt.Errorf("sequence pattern: unclosed '{' at index %d", i)
			}
			end += i + 1
			flush()
			token := source[i+1 : end]
			if token == "seq" || strings.HasPrefix(token, "seq:") {
				counters++
				if token != "seq" {
					wText := token[4:]
					w, ok := jsNumber(wText)
					if !ok || math.IsInf(w, 0) || w != math.Trunc(w) || w < 1 || w > maxCounterWidth {
						return nil, fmt.Errorf("sequence pattern: {seq:%s} — width must be an integer 1..%d", wText, maxCounterWidth)
					}
					counterWidth = int(w)
				}
				segments = append(segments, SequenceSegment{Kind: "counter", Width: counterWidth})
			} else if seqSezTokens[token] {
				if seenSez[token] {
					return nil, fmt.Errorf("sequence pattern: {%s} appears twice", token)
				}
				seenSez[token] = true
				segments = append(segments, SequenceSegment{Kind: "sez", Token: token})
			} else if seqDateTokens[token] {
				if seenDates[token] {
					return nil, fmt.Errorf("sequence pattern: {%s} appears twice", token)
				}
				seenDates[token] = true
				segments = append(segments, SequenceSegment{Kind: "date", Token: token})
			} else if seqTimeTokens[token] {
				if seenTimes[token] {
					return nil, fmt.Errorf("sequence pattern: {%s} appears twice", token)
				}
				seenTimes[token] = true
				segments = append(segments, SequenceSegment{Kind: "time", Token: token})
			} else {
				return nil, fmt.Errorf("sequence pattern: unknown token {%s} — allowed: {seq[:W]}, {yyyy}, {yy}, {MM}, {dd}, {q}, {HH}, {hh}, {mm}, {ss}, {sez}, {sez2}, {sez3}", token)
			}
			i = end
		} else if ch == '}' {
			if i+1 < len(source) && source[i+1] == '}' {
				literal.WriteByte('}')
				i++
				continue
			}
			return nil, fmt.Errorf("sequence pattern: unmatched '}' at index %d", i)
		} else {
			literal.WriteByte(ch)
		}
	}
	flush()

	if counters == 0 {
		return nil, errors.New("sequence pattern: missing the {seq} counter slot")
	}
	if counters > 1 {
		return nil, errors.New("sequence pattern: exactly one {seq} counter slot is allowed")
	}

	periodKind := SeqPeriodNone
	for t := range seenDates {
		p := seqTokenPeriod[t]
		if seqPeriodIndex(p) > seqPeriodIndex(periodKind) {
			periodKind = p
		}
	}
	var sezSlots []string
	for _, s := range []string{"sez", "sez2", "sez3"} {
		if seenSez[s] {
			sezSlots = append(sezSlots, s)
		}
	}
	return &SequencePattern{
		Source:       source,
		Segments:     segments,
		CounterWidth: counterWidth,
		PeriodKind:   periodKind,
		SezSlots:     sezSlots,
	}, nil
}
