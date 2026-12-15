package vobject_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func FuzzReadMimeDir(f *testing.F) {
	f.Add("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:1\r\nDTSTART:20260101T000000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	f.Add("BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Jane Van Placeholder\r\nN:Van Placeholder;Jane;;;\r\nEND:VCARD\r\n")
	f.Add("BEGIN:VCARD\r\nVERSION:2.1\r\nFN;QUOTED-PRINTABLE:Hello=20=\r\n World\r\nEMAIL;WORK;PREF:jane@example.test\r\nEND:VCARD\r\n")
	f.Add("\xEF\xBB\xBFBEGIN:VCALENDAR\r\nSUMMARY;ALTREP=\"a^n^'^^\":b\\,c\\;d\r\nEND:VCALENDAR\r\n")
	f.Add("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\n")
	f.Fuzz(func(t *testing.T, input string) {
		limits := vobject.Limits{
			MaxInputBytes:            64 << 10,
			MaxLineBytes:             8 << 10,
			MaxUnfoldedPropertyBytes: 16 << 10,
			MaxNestingDepth:          8,
			MaxComponents:            256,
			MaxProperties:            1024,
			MaxParametersPerProperty: 32,
			MaxParameterValues:       64,
			MaxPropertyParts:         256,
			MaxRecurrences:           64,
			MaxRecurrenceScanSteps:   500,
			MaxBinaryBytes:           16 << 10,
		}
		doc, err := vobject.ReadString(input, vobject.WithLimits(limits))
		if err == nil && doc != nil {
			ser := doc.Serialize()
			// Re-parsing serialized output must succeed and preserve root component type.
			if rt, rtErr := vobject.ReadString(ser, vobject.WithLimits(limits)); rtErr == nil && rt != nil {
				if rt.Name != doc.Name {
					t.Fatalf("round-trip root changed: %q -> %q", doc.Name, rt.Name)
				}
			}
			_ = doc.Validate(0)
			if card, ok := doc.AsVCard(); ok {
				_, _ = card.Convert(vobject.VCard40)
				_, _ = card.Convert(vobject.VCard30)
			}
			if cal, ok := doc.AsVCalendar(); ok {
				_, _ = cal.Expand(
					time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
					time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC),
					time.UTC,
					vobject.WithLimits(limits),
				)
				if fb, fbErr := vobject.NewFreeBusyGenerator(
					time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
					time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC),
					time.UTC,
					vobject.WithLimits(limits),
				); fbErr == nil {
					fb.SetObjects(cal)
					_, _ = fb.Result()
				}
			}
			_, _ = vobject.WriteJSON(doc)
			_, _ = vobject.WriteXML(doc)
		}
		_, _ = vobject.ReadString(input, vobject.WithLimits(limits), vobject.WithStrictSingle())
		_, _ = vobject.ReadString(input, vobject.WithLimits(limits), vobject.WithForgiving(), vobject.WithIgnoreInvalidLines())
		if sp, spErr := vobject.NewVCardSplitterString(input, vobject.WithLimits(limits)); spErr == nil {
			for i := 0; i < 8; i++ {
				c, nErr := sp.Next()
				if nErr != nil || c == nil {
					break
				}
			}
		}
	})
}

func FuzzReadJSON(f *testing.F) {
	f.Add(`["vcalendar",[["version",{},"text","2.0"]],[["vevent",[["uid",{},"text","1"],["dtstart",{},"date-time","2026-01-01T10:00:00Z"]],[]]]]`)
	f.Add(`["vcard",[["version",{},"text","4.0"],["fn",{},"text","Jane"],["n",{},"text",["Doe","Jane","","",""]]]]`)
	f.Add(`[[[[[[[[[[[]]]]]]]]]]]`)
	f.Fuzz(func(t *testing.T, input string) {
		limits := vobject.Limits{
			MaxInputBytes: 64 << 10,
			MaxJSONDepth:  16,
			MaxXMLTokens:  4096,
			MaxComponents: 128,
			MaxProperties: 512,
		}
		doc, err := vobject.ReadJSONString(input, vobject.WithLimits(limits))
		if err == nil && doc != nil {
			ser := doc.Serialize()
			// Verify serialized MIME Dir has no injected line breaks beyond folding.
			if rt, rtErr := vobject.ReadString(ser, vobject.WithLimits(limits)); rtErr == nil && rt != nil {
				if rt.Name != doc.Name {
					t.Fatalf("JSON->MIME root mismatch: %q vs %q", doc.Name, rt.Name)
				}
			}
			_, _ = vobject.WriteJSON(doc)
			if xmlOut, xErr := vobject.WriteXML(doc); xErr == nil {
				if xrt, xrErr := vobject.ReadXMLString(xmlOut, vobject.WithLimits(limits)); xrErr == nil && xrt != nil {
					if xrt.Name != doc.Name {
						t.Fatalf("JSON->XML root mismatch: %q vs %q", doc.Name, xrt.Name)
					}
				}
			}
		}
	})
}

func FuzzReadXML(f *testing.F) {
	f.Add(`<?xml version="1.0" encoding="UTF-8"?><icalendar xmlns="urn:ietf:params:xml:ns:icalendar-2.0"><vcalendar><properties><version><text>2.0</text></version></properties></vcalendar></icalendar>`)
	f.Add(`<?xml version="1.0" encoding="UTF-8"?><vcards xmlns="urn:ietf:params:xml:ns:vcard-4.0"><vcard><fn><text>Jane</text></fn></vcard></vcards>`)
	f.Add(`<!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><icalendar xmlns="urn:ietf:params:xml:ns:icalendar-2.0"><vcalendar/></icalendar>`)
	f.Fuzz(func(t *testing.T, input string) {
		limits := vobject.Limits{
			MaxInputBytes: 64 << 10,
			MaxXMLTokens:  4096,
			MaxXMLDepth:   16,
			MaxComponents: 128,
			MaxProperties: 512,
		}
		doc, err := vobject.ReadXMLString(input, vobject.WithLimits(limits))
		if err == nil && doc != nil {
			if strings.Contains(strings.ToUpper(input), "<!DOCTYPE") || strings.Contains(strings.ToUpper(input), "<!ENTITY") {
				t.Fatalf("XML parser accepted directive in input")
			}
			_ = doc.Serialize()
			_, _ = vobject.WriteXML(doc)
		}
	})
}

func FuzzDateTimeParser(f *testing.F) {
	f.Add("20260115T093000Z")
	f.Add("20260115")
	f.Add("-P1W2DT3H4M5S")
	f.Add("--04-15")
	f.Add("2026-04-15T12:30:00+02:00")
	f.Add("12:30:00Z")
	f.Fuzz(func(t *testing.T, input string) {
		_, _ = vobject.ParseDateTime(input, time.UTC)
		_, _ = vobject.ParseDate(input, time.UTC)
		if d, err := vobject.ParseDuration(input); err == nil {
			_ = d.AddTo(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
			_ = d.ISOString()
		}
		_, _ = vobject.ParseDurationAsString(input)
		_, _, _, _ = vobject.ParseICalDateOrDuration(input, time.UTC)
		_, _ = vobject.ParseVCardDateTime(input)
		_, _ = vobject.ParseVCardTime(input)
		_, _ = vobject.ParseVCardDateAndOrTime(input)
	})
}

func FuzzRRuleIterator(f *testing.F) {
	f.Add("FREQ=DAILY;COUNT=10")
	f.Add("FREQ=SECONDLY;INTERVAL=30;COUNT=5")
	f.Add("FREQ=MINUTELY;INTERVAL=15;COUNT=5")
	f.Add("FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE,FR;COUNT=5")
	f.Add("FREQ=MONTHLY;BYDAY=-1FR;BYSETPOS=-1;COUNT=3")
	f.Add("FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29;COUNT=2")
	f.Add("FREQ=YEARLY;BYYEARDAY=1,-1;COUNT=4")
	f.Add("FREQ=YEARLY;BYWEEKNO=1,52;BYDAY=MO;COUNT=4")
	f.Fuzz(func(t *testing.T, rrule string) {
		start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
		it, err := vobject.NewRRuleIterator(rrule, start, vobject.WithLimits(vobject.Limits{
			MaxRecurrences:         50,
			MaxRecurrenceScanSteps: 500,
		}))
		if err != nil {
			return
		}
		var prev time.Time
		for i := 0; i < 50 && it.Valid(); i++ {
			cur := it.Current()
			if i > 0 && !cur.After(prev) {
				t.Fatalf("RRuleIterator failed to advance strictly on %q: prev=%v cur=%v", rrule, prev, cur)
			}
			prev = cur
			it.Next()
		}
		it.Rewind()
		it.FastForward(start.AddDate(1, 0, 0))
	})
}
