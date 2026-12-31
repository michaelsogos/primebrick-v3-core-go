package core

import "testing"

// the closed grammar — valid patterns parse, every deviation refuses with
// the byte-exact contract text (the derivation machine speaks these strings).
func TestParseSequencePatternMatrix(t *testing.T) {
	type row struct {
		source string
		err    string // empty = positive
		// positive assertions
		period   SequencePeriodKind
		width    int
		sezSlots []string
		segKinds []string
	}
	rows := []row{
		{"{seq}", "", SeqPeriodNone, 0, nil, []string{"counter"}},
		{"{seq:5}", "", SeqPeriodNone, 5, nil, []string{"counter"}},
		{"INV-{yyyy}-{seq:4}", "", SeqPeriodYear, 4, nil, []string{"literal", "date", "literal", "counter"}},
		{"{dd}/{MM}/{yy}-{seq}", "", SeqPeriodDay, 0, nil, []string{"date", "literal", "date", "literal", "date", "literal", "counter"}},
		{"{q}{seq}", "", SeqPeriodQuarter, 0, nil, []string{"date", "counter"}},
		{"{sez}-{seq}", "", SeqPeriodNone, 0, []string{"sez"}, []string{"sez", "literal", "counter"}},
		{"{sez2}{sez3}{seq}", "", SeqPeriodNone, 0, []string{"sez2", "sez3"}, []string{"sez", "sez", "counter"}},
		{"{HH}:{mm}:{ss}-{seq}", "", SeqPeriodNone, 0, nil, []string{"time", "literal", "time", "literal", "time", "literal", "counter"}},
		{"{{{seq}}}", "", SeqPeriodNone, 0, nil, []string{"literal", "counter", "literal"}},
		{"{seq:0x10}", "", SeqPeriodNone, 16, nil, []string{"counter"}}, // js Number hex semantics
		{"{seq: 3}", "", SeqPeriodNone, 3, nil, []string{"counter"}},    // js Number whitespace semantics
		{"{seq:3.0}", "", SeqPeriodNone, 3, nil, []string{"counter"}},   // 3.0 is integer-valued
		{"", "sequence pattern must be a non-empty string", "", 0, nil, nil},
		{"{seq", "sequence pattern: unclosed '{' at index 0", "", 0, nil, nil},
		{"seq}", "sequence pattern: unmatched '}' at index 3", "", 0, nil, nil},
		{"{foo}{seq}", "sequence pattern: unknown token {foo} — allowed: {seq[:W]}, {yyyy}, {yy}, {MM}, {dd}, {q}, {HH}, {hh}, {mm}, {ss}, {sez}, {sez2}, {sez3}", "", 0, nil, nil},
		{"{seq}{seq}", "sequence pattern: exactly one {seq} counter slot is allowed", "", 0, nil, nil},
		{"no-counter", "sequence pattern: missing the {seq} counter slot", "", 0, nil, nil},
		{"{seq:0}", "sequence pattern: {seq:0} — width must be an integer 1..19", "", 0, nil, nil},
		{"{seq:20}", "sequence pattern: {seq:20} — width must be an integer 1..19", "", 0, nil, nil},
		{"{seq:abc}", "sequence pattern: {seq:abc} — width must be an integer 1..19", "", 0, nil, nil},
		{"{seq:3.5}", "sequence pattern: {seq:3.5} — width must be an integer 1..19", "", 0, nil, nil},
		{"{yyyy}{yyyy}{seq}", "sequence pattern: {yyyy} appears twice", "", 0, nil, nil},
		{"{sez}{sez}{seq}", "sequence pattern: {sez} appears twice", "", 0, nil, nil},
		{"{mm}{mm}{seq}", "sequence pattern: {mm} appears twice", "", 0, nil, nil},
	}
	for _, r := range rows {
		p, err := ParseSequencePattern(r.source)
		if r.err != "" {
			if err == nil {
				t.Errorf("%q: expected error %q, got success", r.source, r.err)
			} else if err.Error() != r.err {
				t.Errorf("%q: error mismatch\n got: %q\nwant: %q", r.source, err.Error(), r.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: unexpected error %v", r.source, err)
			continue
		}
		if p.PeriodKind != r.period {
			t.Errorf("%q: period %q want %q", r.source, p.PeriodKind, r.period)
		}
		if p.CounterWidth != r.width {
			t.Errorf("%q: width %d want %d", r.source, p.CounterWidth, r.width)
		}
		if len(p.SezSlots) != len(r.sezSlots) {
			t.Errorf("%q: sez slots %v want %v", r.source, p.SezSlots, r.sezSlots)
		}
		if len(p.Segments) != len(r.segKinds) {
			t.Errorf("%q: %d segments want %d", r.source, len(p.Segments), len(r.segKinds))
		} else {
			for i, k := range r.segKinds {
				if p.Segments[i].Kind != k {
					t.Errorf("%q: segment %d kind %q want %q", r.source, i, p.Segments[i].Kind, k)
				}
			}
		}
	}
}
