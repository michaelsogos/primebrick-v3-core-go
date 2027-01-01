// sequence_render.go — the rendering/validation companions of the sequence
// grammar, port of the reference primebrick-v3-core/src/sequence.ts
// (validateSequencePartitions / renderSequenceValue / derivePeriodKey /
// parseReviveSpec / parseGraceSpec / validIanaTz) through the python mirror
// core-py sequence.py. Byte-exact error texts are contract — the validators
// refuse malformed declarations with these exact strings.
//
// Timezone resolution uses the stdlib-embedded tzdata (zero-dep verdict —
// the binary carries the IANA database, never the host filesystem).

package core

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // embedded IANA database — zero-dep verdict (GO-W06)
)

var sezValueRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.\-/]*$`)

// SezSlotOrder — the positional sezionale slots.
var SezSlotOrder = []string{"sez", "sez2", "sez3"}

// ValidateSequencePartitions — every {sezN} slot in the pattern must carry a
// non-empty charset-clean value; unused slots must NOT be supplied (a sez the
// pattern ignores would silently mis-key the counter).
func ValidateSequencePartitions(pattern *SequencePattern, partitions map[string]string) error {
	for _, slot := range pattern.SezSlots {
		v, ok := partitions[slot]
		if !ok || !sezValueRe.MatchString(v) {
			return fmt.Errorf("sequence partitions: {%s} requires field '%s' — non-empty, charset [A-Za-z0-9_./-]", slot, slot)
		}
	}
	for k := range partitions {
		if !seqSezTokens[k] {
			return fmt.Errorf("sequence partitions: unknown slot '%s'", k)
		}
		found := false
		for _, s := range pattern.SezSlots {
			if s == k {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("sequence partitions: '%s' supplied but the pattern has no {%s} token", k, k)
		}
	}
	return nil
}

// SequencePartitionKey — the counter-identity key: slots joined by  (unit
// separator); unused slots empty, so a {sez3}-only pattern can never collide
// with a {sez}-only one — the slot position IS the identity.
func SequencePartitionKey(partitions map[string]string) string {
	parts := make([]string, len(SezSlotOrder))
	for i, s := range SezSlotOrder {
		parts[i] = partitions[s]
	}
	return strings.Join(parts, "\x1f")
}

type seqDateParts struct {
	yyyy, yy, mm, dd, q, hh24, hh12, mi, ss int
}

func datePartsAt(at time.Time, tz string) seqDateParts {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			at = at.In(loc)
		}
	} else {
		at = at.UTC()
	}
	h24 := at.Hour()
	h12 := h24 % 12
	if h12 == 0 {
		h12 = 12
	}
	return seqDateParts{
		yyyy: at.Year(),
		yy:   at.Year() % 100,
		mm:   int(at.Month()),
		dd:   at.Day(),
		q:    (int(at.Month()) + 2) / 3,
		hh24: h24,
		hh12: h12,
		mi:   at.Minute(),
		ss:   at.Second(),
	}
}

func pad2(n int) string {
	s := strconv.Itoa(n)
	if len(s) < 2 {
		return "0" + s
	}
	return s
}

func renderDateToken(token string, p seqDateParts) string {
	switch token {
	case "yyyy":
		return strconv.Itoa(p.yyyy)
	case "yy":
		return pad2(p.yy)
	case "MM":
		return pad2(p.mm)
	case "dd":
		return pad2(p.dd)
	}
	return "Q" + strconv.Itoa(p.q)
}

func renderTimeToken(token string, p seqDateParts) string {
	switch token {
	case "HH":
		return pad2(p.hh24)
	case "hh":
		return pad2(p.hh12)
	case "mm":
		return pad2(p.mi)
	}
	return pad2(p.ss)
}

// renderCounter — digits wider than width overflow honestly: uniqueness beats
// aesthetics, always. The negative sign sits outside the padding.
func renderCounter(width, counter int) string {
	neg := counter < 0
	abs := counter
	if neg {
		abs = -counter
	}
	digits := strconv.Itoa(abs)
	if width > 0 {
		for len(digits) < width {
			digits = "0" + digits
		}
	}
	if neg {
		return "-" + digits
	}
	return digits
}

// DerivePeriodKey — the counter-identity period at the business date `at`;
// "" for period-free patterns.
func DerivePeriodKey(kind SequencePeriodKind, at time.Time, tz string) (string, error) {
	if kind == SeqPeriodNone {
		return "", nil
	}
	p := datePartsAt(at, tz)
	switch kind {
	case SeqPeriodYear:
		return strconv.Itoa(p.yyyy), nil
	case SeqPeriodQuarter:
		return strconv.Itoa(p.yyyy) + "-Q" + strconv.Itoa(p.q), nil
	case SeqPeriodMonth:
		return strconv.Itoa(p.yyyy) + "-" + pad2(p.mm), nil
	case SeqPeriodDay:
		return strconv.Itoa(p.yyyy) + "-" + pad2(p.mm) + "-" + pad2(p.dd), nil
	}
	return "", fmt.Errorf("derive_period_key: unknown period kind %q", string(kind))
}

// RenderSequenceValue — the frozen text of one counter value at the business
// date (never ambient); partitions carry the sezionale slots.
func RenderSequenceValue(pattern *SequencePattern, counter int, at time.Time, tz string, partitions map[string]string) (string, error) {
	needParts := false
	for _, seg := range pattern.Segments {
		if seg.Kind == "date" || seg.Kind == "time" {
			needParts = true
		}
	}
	var parts seqDateParts
	if needParts {
		parts = datePartsAt(at, tz)
	}
	var out strings.Builder
	for _, seg := range pattern.Segments {
		switch seg.Kind {
		case "literal":
			out.WriteString(seg.Text)
		case "counter":
			out.WriteString(renderCounter(seg.Width, counter))
		case "time":
			out.WriteString(renderTimeToken(seg.Token, parts))
		case "sez":
			v, ok := partitions[seg.Token]
			if !ok {
				return "", fmt.Errorf("sequence render: {%s} used but no '%s' partition supplied", seg.Token, seg.Token)
			}
			out.WriteString(v)
		default: // date
			out.WriteString(renderDateToken(seg.Token, parts))
		}
	}
	return out.String(), nil
}

var reviveIntervalRe = regexp.MustCompile(`^(\d+) (day|week|month|quarter|year)s?$`)
var reviveAtRe = regexp.MustCompile(`^@?at (.+)$`)
var reviveUntilRe = regexp.MustCompile(`^@?until (.+)$`)
var rfc3339Re = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}:?\d{2})?$`)

// ReviveSpec — the parsed revive cadence/pin.
type ReviveSpec struct {
	Kind  string // "interval" | "at"
	Count int
	Unit  string
	At    time.Time
}

func parseReviveInterval(text string) *ReviveSpec {
	m := reviveIntervalRe.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return nil
	}
	return &ReviveSpec{Kind: "interval", Count: n, Unit: m[2]}
}

func parseInstantLiteral(text string, keywordRe *regexp.Regexp) (time.Time, bool) {
	m := keywordRe.FindStringSubmatch(text)
	if m == nil || !rfc3339Re.MatchString(m[1]) {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, strings.Replace(m[1], "Z", "+00:00", 1))
	if err != nil {
		// RFC3339 with space separator variant — python fromisoformat accepts it
		t2, err2 := time.Parse("2006-01-02 15:04:05Z07:00", strings.Replace(m[1], "Z", "+00:00", 1))
		if err2 != nil {
			return time.Time{}, false
		}
		return t2, true
	}
	return t, true
}

// ParseReviveSpec — `revive_every` spec: 'N unit' cadence or 'at <RFC3339>' pin.
func ParseReviveSpec(text string) *ReviveSpec {
	if iv := parseReviveInterval(text); iv != nil {
		return iv
	}
	if at, ok := parseInstantLiteral(text, reviveAtRe); ok {
		return &ReviveSpec{Kind: "at", At: at}
	}
	return nil
}

// ParseGraceSpec — `revive_grace` spec: 'N unit' offset or 'until <RFC3339>' pin.
func ParseGraceSpec(text string) *ReviveSpec {
	if iv := parseReviveInterval(text); iv != nil {
		return iv
	}
	if at, ok := parseInstantLiteral(text, reviveUntilRe); ok {
		return &ReviveSpec{Kind: "at", At: at}
	}
	return nil
}

// ValidIanaTz — the IANA zone validity probe against the embedded database:
// invalid zones fail at declaration/parse time, never at render.
func ValidIanaTz(tz string) bool {
	if tz == "" {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}

// errSequenceParse — typed wrapper so validators can detect parse failures
// without string matching (errors.As discipline).
var errSequenceParse = errors.New("sequence parse failure")
