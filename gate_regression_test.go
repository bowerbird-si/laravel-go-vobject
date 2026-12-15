package vobject_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func TestDocumentCreateAPI(t *testing.T) {
	fixedClock := func() time.Time { return time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC) }
	fixedUUID := func() string { return "00000000-0000-4000-8000-000000000042" }

	cal := vobject.NewVCalendar(vobject.WithClock(fixedClock), vobject.WithUUIDGenerator(fixedUUID))
	if cal.DocumentType() != vobject.ICalendar20 {
		t.Fatalf("DocumentType = %v, want ICalendar20", cal.DocumentType())
	}
	ev := cal.AddComponent("VEVENT")
	if ev.GetString("UID") != "sabre-vobject-00000000-0000-4000-8000-000000000042" {
		t.Errorf("default UID = %q", ev.GetString("UID"))
	}
	if ev.GetString("DTSTAMP") != "20260401T120000Z" {
		t.Errorf("default DTSTAMP = %q", ev.GetString("DTSTAMP"))
	}
	bare := cal.CreateComponent("VTODO", false)
	if bare.Has("UID") || bare.Has("DTSTAMP") {
		t.Errorf("CreateComponent(..., false) should not populate defaults")
	}

	card := vobject.NewVCard(vobject.WithUUIDGenerator(fixedUUID))
	if card.DocumentType() != vobject.VCard40 {
		t.Fatalf("card DocumentType = %v, want VCard40", card.DocumentType())
	}
	p := card.CreateProperty("item1.EMAIL", "jane@example.test", map[string][]string{"TYPE": {"work"}}, "")
	if p.Group != "item1" || p.Name != "EMAIL" || p.Value() != "jane@example.test" {
		t.Fatalf("CreateProperty mismatch: group=%q name=%q val=%q", p.Group, p.Name, p.Value())
	}
	card.Add(p)
	if got := card.GetProperty("ITEM1.EMAIL"); got == nil || got.Value() != "jane@example.test" {
		t.Fatalf("GetProperty(ITEM1.EMAIL) = %v", got)
	}
}

func TestRecurrenceSecondlyMinutelyAndOverflowGuards(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)

	t.Run("SECONDLY advances monotonically and honors COUNT", func(t *testing.T) {
		it, err := vobject.NewRRuleIterator("FREQ=SECONDLY;INTERVAL=15;COUNT=4", start)
		if err != nil {
			t.Fatalf("NewRRuleIterator: %v", err)
		}
		var got []time.Time
		for it.Valid() {
			got = append(got, it.Current())
			it.Next()
		}
		if err := it.Err(); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(got) != 4 {
			t.Fatalf("got %d instances, want 4", len(got))
		}
		for i := 1; i < len(got); i++ {
			if got[i].Sub(got[i-1]) != 15*time.Second {
				t.Fatalf("step %d delta = %v, want 15s", i, got[i].Sub(got[i-1]))
			}
		}
	})

	t.Run("MINUTELY FastForward respects MaxRecurrenceScanSteps", func(t *testing.T) {
		it, err := vobject.NewRRuleIterator(
			"FREQ=MINUTELY;INTERVAL=1",
			start,
			vobject.WithLimits(vobject.Limits{MaxRecurrenceScanSteps: 50}),
		)
		if err != nil {
			t.Fatalf("NewRRuleIterator: %v", err)
		}
		it.FastForward(start.Add(24 * time.Hour))
		if !errors.Is(it.Err(), vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded on FastForward, got %v", it.Err())
		}
	})

	t.Run("BYWEEKNO and BYDAY duplicates deduplicated and bounded", func(t *testing.T) {
		// Repeated valid entries must not blow up candidate allocations.
		weeks := strings.TrimSuffix(strings.Repeat("1,2,3,", 50), ",")
		days := strings.TrimSuffix(strings.Repeat("MO,WE,FR,", 50), ",")
		it, err := vobject.NewRRuleIterator("FREQ=YEARLY;BYWEEKNO="+weeks+";BYDAY="+days+";COUNT=3", start)
		if err != nil {
			t.Fatalf("NewRRuleIterator: %v", err)
		}
		count := 0
		for it.Valid() {
			count++
			it.Next()
		}
		if count != 3 || it.Err() != nil {
			t.Fatalf("count=%d err=%v, want 3, nil", count, it.Err())
		}
	})

	t.Run("ParseDuration rejects int64 overflow", func(t *testing.T) {
		if _, err := vobject.ParseDuration("P999999999W"); !errors.Is(err, vobject.ErrInvalidData) {
			t.Fatalf("expected ErrInvalidData for huge weeks duration, got %v", err)
		}
		if _, err := vobject.ParseDuration("PT999999999999H"); !errors.Is(err, vobject.ErrInvalidData) {
			t.Fatalf("expected ErrInvalidData for huge hours duration, got %v", err)
		}
	})

	t.Run("EventIterator exclusion loop respects MaxRecurrenceScanSteps", func(t *testing.T) {
		var exdates []string
		for i := 0; i < 60; i++ {
			exdates = append(exdates, start.AddDate(0, 0, i).Format("20060102T150405Z"))
		}
		ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:ex-loop\r\nDTSTART:20260101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=100\r\nEXDATE:" + strings.Join(exdates, ",") + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		_, err = vobject.NewEventIterator(cal, "ex-loop", time.UTC, vobject.WithLimits(vobject.Limits{MaxRecurrenceScanSteps: 10}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded in EventIterator exclusion scan, got %v", err)
		}
	})
}

func TestExpandCustomVTimeZoneAndFloatingDefaultLocation(t *testing.T) {
	// Custom TZID defined only in VTIMEZONE via X-LIC-LOCATION:Europe/Brussels (+01:00 in Jan).
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Example//Test//EN",
		"BEGIN:VTIMEZONE",
		"TZID:CustomBrusselsAlias",
		"X-LIC-LOCATION:Europe/Brussels",
		"BEGIN:STANDARD",
		"DTSTART:19701025T030000",
		"TZOFFSETFROM:+0200",
		"TZOFFSETTO:+0100",
		"END:STANDARD",
		"END:VTIMEZONE",
		"BEGIN:VEVENT",
		"UID:single-custom-tz",
		"DTSTART;TZID=CustomBrusselsAlias:20260110T090000",
		"DTEND;TZID=CustomBrusselsAlias:20260110T100000",
		"SUMMARY:Single Brussels",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:recur-custom-tz",
		"DTSTART;TZID=CustomBrusselsAlias:20260112T090000",
		"DTEND;TZID=CustomBrusselsAlias:20260112T100000",
		"RRULE:FREQ=DAILY;COUNT=2",
		"SUMMARY:Recurring Brussels",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	expanded, err := cal.Expand(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
		time.UTC,
	)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	evs := expanded.SelectComponents("VEVENT")
	if len(evs) != 3 {
		t.Fatalf("expanded %d events, want 3", len(evs))
	}
	wantStarts := []string{"20260110T080000Z", "20260112T080000Z", "20260113T080000Z"}
	for i, ev := range evs {
		if got := ev.GetString("DTSTART"); got != wantStarts[i] {
			t.Errorf("event[%d] DTSTART = %q, want %q (custom VTIMEZONE lost!)", i, got, wantStarts[i])
		}
	}

	// Floating event near UTC midnight boundary evaluated in America/New_York (-05:00):
	// 2026-01-10T22:00:00 floating in New York == 2026-01-11T03:00:00Z, which falls inside [Jan 11 00:00Z, Jan 12 00:00Z).
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("LoadLocation: %v", err)
	}
	floatICS := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:float-1\r\nDTSTART:20260110T220000\r\nDTEND:20260110T230000\r\nSUMMARY:Late NY\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	floatCal, err := vobject.ReadVCalendar(strings.NewReader(floatICS), vobject.WithDefaultLocation(ny))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	// Property.DateTimes(nil) must respect the calendar's configured default location.
	dts, err := floatCal.GetComponent("VEVENT").GetProperty("DTSTART").DateTimes(nil)
	if err != nil || len(dts) != 1 || dts[0].UTC().Format(time.RFC3339) != "2026-01-11T03:00:00Z" {
		t.Fatalf("DateTimes(nil) = %v, %v; want 2026-01-11T03:00:00Z", dts, err)
	}
	expFloat, err := floatCal.Expand(
		time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 12, 0, 0, 0, 0, time.UTC),
		nil,
	)
	if err != nil {
		t.Fatalf("Expand floating: %v", err)
	}
	if len(expFloat.SelectComponents("VEVENT")) != 1 {
		t.Fatalf("expected floating event inside UTC window using calendar defaultLoc NY, got %d", len(expFloat.SelectComponents("VEVENT")))
	}

	// Passing an unrelated option (WithClock) must preserve cal.limits (M4).
	tightLimits := vobject.DefaultLimits()
	tightLimits.MaxExpandRange = 24 * time.Hour
	tightCal, err := vobject.ReadVCalendar(strings.NewReader(floatICS), vobject.WithLimits(tightLimits))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	_, err = tightCal.Expand(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
		time.UTC,
		vobject.WithClock(func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }),
	)
	if !errors.Is(err, vobject.ErrLimitExceeded) {
		t.Fatalf("expected tight MaxExpandRange inherited despite WithClock, got %v", err)
	}
}

func TestFreeBusyRDateOverridesAndOperationBudgets(t *testing.T) {
	// RDATE-only event + recurring event with CANCELLED override and TRANSPARENT override.
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Example//Test//EN",
		"BEGIN:VEVENT",
		"UID:rdate-only",
		"DTSTART:20260201T100000Z",
		"DTEND:20260201T110000Z",
		"RDATE:20260203T100000Z",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:recur-ov",
		"DTSTART:20260201T140000Z",
		"DTEND:20260201T150000Z",
		"RRULE:FREQ=DAILY;COUNT=3",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:recur-ov",
		"RECURRENCE-ID:20260202T140000Z",
		"DTSTART:20260202T140000Z",
		"DTEND:20260202T150000Z",
		"STATUS:CANCELLED",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:recur-ov",
		"RECURRENCE-ID:20260203T140000Z",
		"DTSTART:20260203T140000Z",
		"DTEND:20260203T150000Z",
		"TRANSP:TRANSPARENT",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")

	cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	gen, err := vobject.NewFreeBusyGenerator(
		time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 2, 5, 0, 0, 0, 0, time.UTC),
		time.UTC,
	)
	if err != nil {
		t.Fatalf("NewFreeBusyGenerator: %v", err)
	}
	gen.SetObjects(cal)
	res, err := gen.Result()
	if err != nil {
		t.Fatalf("Result: %v", err)
	}
	vfb := res.GetComponent("VFREEBUSY")
	var slots []string
	for _, p := range vfb.SelectProperties("FREEBUSY") {
		slots = append(slots, p.Value())
	}
	want := []string{
		"20260201T100000Z/20260201T110000Z",
		"20260201T140000Z/20260201T150000Z",
		"20260203T100000Z/20260203T110000Z",
	}
	if strings.Join(slots, ",") != strings.Join(want, ",") {
		t.Fatalf("FREEBUSY slots = %v, want %v", slots, want)
	}

	// Immutable default dates.
	if vobject.DefaultMinDate().Year() != 1900 || vobject.DefaultMaxDate().Year() != 2100 {
		t.Fatalf("unexpected DefaultMinDate/MaxDate: %v .. %v", vobject.DefaultMinDate(), vobject.DefaultMaxDate())
	}
}

func TestCrossFormatInjectionAndXMLHardening(t *testing.T) {
	t.Run("JSON rejects invalid tokens and CRLF in non-text values", func(t *testing.T) {
		badCases := []string{
			`["vcalendar",[["sum\r\nmary",{},"text","hi"]],[]]`,
			`["vcalendar",[["summary",{"bad:param":"x"},"text","hi"]],[]]`,
			`["vcalendar",[["dtstart",{},"date-time","2026-01-01T10:00:00Z\r\nATTENDEE:mailto:evil@example.test"]],[]]`,
			`["vcalendar",[["rrule",{},"recur",{"bad>key":"DAILY"}]],[]]`,
			`["vcalendar",[["freebusy",{},"period",["2026-01-01T10:00:00Z"]]],[]]`,
		}
		for _, tc := range badCases {
			if _, err := vobject.ReadJSONString(tc); err == nil {
				t.Errorf("expected error for malicious JSON %q", tc)
			}
		}
	})

	t.Run("JSON token budget stops wide shallow arrays", func(t *testing.T) {
		wide := "[" + strings.Repeat("1,", 70000) + "1]"
		limits := vobject.DefaultLimits()
		limits.MaxProperties = 100
		limits.MaxXMLTokens = 500
		_, err := vobject.ReadJSONString(wide, vobject.WithLimits(limits))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded for wide JSON array, got %v", err)
		}
	})

	t.Run("XML rejects multiple roots and unvalidated raw XML property on WriteXML", func(t *testing.T) {
		multiRoot := `<icalendar xmlns="urn:ietf:params:xml:ns:icalendar-2.0"><vcalendar/></icalendar><icalendar xmlns="urn:ietf:params:xml:ns:icalendar-2.0"><vcalendar/></icalendar>`
		if _, err := vobject.ReadXMLString(multiRoot); !errors.Is(err, vobject.ErrParse) {
			t.Fatalf("expected ErrParse for multiple XML roots, got %v", err)
		}

		// Plain vCard containing an XML property with a DOCTYPE or non-XML markup must NOT be emitted raw by WriteXML.
		card := vobject.NewVCard()
		card.AddProperty("FN", "Jane")
		card.AddProperty("XML", `<!DOCTYPE x><evil/>`)
		if _, err := vobject.WriteXML(card); err == nil {
			t.Fatalf("expected WriteXML to reject DOCTYPE inside vCard XML property")
		}
	})

	t.Run("XML foreign namespace and xCard group expansion bounded", func(t *testing.T) {
		bigNS := "urn:example:" + strings.Repeat("a", 400)
		var b strings.Builder
		b.WriteString(`<vcards xmlns="urn:ietf:params:xml:ns:vcard-4.0"><vcard><ext xmlns="` + bigNS + `">`)
		for i := 0; i < 40; i++ {
			b.WriteString(`<c>x</c>`)
		}
		b.WriteString(`</ext></vcard></vcards>`)
		doc, err := vobject.ReadXMLString(b.String())
		if err != nil {
			t.Fatalf("ReadXMLString: %v", err)
		}
		// Namespace must only be declared once on <ext>, not repeated on all 40 <c> children!
		xmlVal := doc.GetString("XML")
		if strings.Count(xmlVal, bigNS) != 1 {
			t.Fatalf("expected namespace URI once in rendered foreign fragment, found %d times", strings.Count(xmlVal, bigNS))
		}
	})

	t.Run("Timezone rejects host-local aliases", func(t *testing.T) {
		for _, alias := range []string{"Local", "local", "localtime", "LOCALTIME", "posixrules"} {
			if _, err := vobject.GetTimeZone(alias, nil, true); !errors.Is(err, vobject.ErrInvalidArgument) {
				t.Errorf("GetTimeZone(%q) err = %v, want ErrInvalidArgument", alias, err)
			}
		}
	})
}

func TestVCardConverterAnniversarySubPartsAndLimits(t *testing.T) {
	t.Run("Repeated ANNIVERSARY converts linearly and preserves subParts", func(t *testing.T) {
		card := vobject.NewVCard()
		card.AddProperty("FN", "Jane Van Placeholder")
		for i := 0; i < 100; i++ {
			card.AddProperty("ANNIVERSARY", fmt.Sprintf("2020-01-%02d", (i%28)+1))
		}
		v3, err := card.Convert(vobject.VCard30)
		if err != nil {
			t.Fatalf("Convert(VCard30): %v", err)
		}
		if len(v3.SelectProperties("X-ABDATE")) != 100 {
			t.Fatalf("got %d X-ABDATE properties, want 100", len(v3.SelectProperties("X-ABDATE")))
		}
	})

	t.Run("Structured subParts preserved through jCard -> Convert -> jCard", func(t *testing.T) {
		jcard := `["vcard",[["version",{},"text","4.0"],["fn",{},"text","Jane"],["n",{},"text",["Van Placeholder","Jane",["Middle1","Middle2"],"",""]]]]`
		doc, err := vobject.ReadJSONString(jcard)
		if err != nil {
			t.Fatalf("ReadJSONString: %v", err)
		}
		card, _ := doc.AsVCard()
		v3, err := card.Convert(vobject.VCard30)
		if err != nil {
			t.Fatalf("Convert: %v", err)
		}
		outJSON, err := vobject.WriteJSON(v3)
		if err != nil {
			t.Fatalf("WriteJSON: %v", err)
		}
		if !strings.Contains(string(outJSON), `["Middle1","Middle2"]`) {
			t.Fatalf("structured subParts dropped in Convert: %s", string(outJSON))
		}
	})

	t.Run("Non-base64 data URI enforces MaxBinaryBytes and exact base64 boundary passes", func(t *testing.T) {
		limits := vobject.DefaultLimits()
		limits.MaxBinaryBytes = 5

		rawCard := vobject.NewVCard(vobject.WithLimits(limits))
		rawCard.AddProperty("FN", "Jane")
		rawCard.AddProperty("PHOTO", "data:image/png,0123456789")
		if _, err := rawCard.Convert(vobject.VCard30); !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded for non-base64 data URI, got %v", err)
		}

		// Exact 5-byte base64 payload ("Hello" -> "SGVsbG8=", padded to 8 chars whose raw DecodedLen is 6 > 5!).
		exactCard := vobject.NewVCard(vobject.WithLimits(limits))
		exactCard.AddProperty("FN", "Jane")
		exactCard.AddProperty("PHOTO", "data:image/png;base64,"+base64.StdEncoding.EncodeToString([]byte("Hello")))
		v3, err := exactCard.Convert(vobject.VCard30)
		if err != nil {
			t.Fatalf("exact MaxBinaryBytes base64 payload should succeed, got %v", err)
		}
		if string(v3.GetProperty("PHOTO").Binary()) != "Hello" {
			t.Fatalf("PHOTO binary = %q, want Hello", string(v3.GetProperty("PHOTO").Binary()))
		}
	})
}

func TestMimeDirStrictSingleQPAndDuplicateRequiredValidation(t *testing.T) {
	t.Run("OptionStrictSingle rejects truncated and concatenated calendars", func(t *testing.T) {
		truncated := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n"
		if _, err := vobject.ReadString(truncated, vobject.WithStrictSingle()); !errors.Is(err, vobject.ErrParse) {
			t.Fatalf("expected ErrParse for truncated document under OptionStrictSingle, got %v", err)
		}
		concat := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\nBEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"
		if _, err := vobject.ReadString(concat, vobject.WithStrictSingle()); !errors.Is(err, vobject.ErrParse) {
			t.Fatalf("expected ErrParse for concatenated document under OptionStrictSingle, got %v", err)
		}
		valid := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n\r\n"
		if _, err := vobject.ReadString(valid, vobject.WithStrictSingle()); err != nil {
			t.Fatalf("expected valid document with trailing blank lines to pass OptionStrictSingle, got %v", err)
		}
	})

	t.Run("Quoted-printable enforces MaxPropertyParts", func(t *testing.T) {
		limits := vobject.DefaultLimits()
		limits.MaxPropertyParts = 3
		vcf := "BEGIN:VCARD\r\nVERSION:2.1\r\nN;ENCODING=QUOTED-PRINTABLE:a;b;c;d;e\r\nEND:VCARD\r\n"
		if _, err := vobject.ReadString(vcf, vobject.WithLimits(limits)); !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded for QP parts, got %v", err)
		}
	})

	t.Run("VCardSplitter reports truncated nested component as error", func(t *testing.T) {
		sp, err := vobject.NewVCardSplitterString("BEGIN:VCARD\r\nVERSION:4.0\r\nBEGIN:SUB\r\nFN:Jane\r\n")
		if err != nil {
			t.Fatalf("NewVCardSplitterString: %v", err)
		}
		if _, err := sp.Next(); !errors.Is(err, vobject.ErrParse) {
			t.Fatalf("expected ErrParse for truncated nested component in VCardSplitter, got %v", err)
		}
	})

	t.Run("Repair does not add third copy for conflicting duplicate required property", func(t *testing.T) {
		ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//A//EN\r\nPRODID:-//B//EN\r\nEND:VCALENDAR\r\n"
		doc, err := vobject.ReadString(ics)
		if err != nil {
			t.Fatalf("ReadString: %v", err)
		}
		msgs := doc.Validate(vobject.ValidateRepair)
		if len(doc.SelectProperties("PRODID")) != 2 {
			t.Fatalf("expected conflicting duplicate PRODID count to stay 2, got %d", len(doc.SelectProperties("PRODID")))
		}
		hasErr := false
		for _, m := range msgs {
			if strings.Contains(m.Message, "PRODID") && m.Level == vobject.LevelError {
				hasErr = true
			}
		}
		if !hasErr {
			t.Fatalf("expected LevelError for conflicting duplicate PRODID, got %+v", msgs)
		}
	})
}

func TestITipReplyMaterializeOverrideAndHardening(t *testing.T) {
	masterICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Example//Test//EN",
		"BEGIN:VEVENT",
		"UID:recur-reply-1",
		"DTSTART:20260301T090000Z",
		"DTEND:20260301T100000Z",
		"RRULE:FREQ=DAILY;COUNT=4",
		"SUMMARY:Standup",
		"ORGANIZER:mailto:org@example.test",
		"ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:alex@example.test",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")
	existing, err := vobject.ReadVCalendar(strings.NewReader(masterICS))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}

	replyICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"METHOD:REPLY",
		"BEGIN:VEVENT",
		"UID:recur-reply-1",
		"RECURRENCE-ID:20260303T090000Z",
		"DTSTART:20260303T090000Z",
		"DTEND:20260303T100000Z",
		"ORGANIZER:mailto:org@example.test",
		"ATTENDEE;PARTSTAT=ACCEPTED:mailto:alex@example.test",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")
	replyCal, err := vobject.ReadVCalendar(strings.NewReader(replyICS))
	if err != nil {
		t.Fatalf("ReadVCalendar reply: %v", err)
	}

	broker := vobject.NewITipBroker()
	msg := &vobject.ITipMessage{
		UID:       "recur-reply-1",
		Component: "VEVENT",
		Method:    "REPLY",
		Sender:    "mailto:alex@example.test",
		Recipient: "mailto:org@example.test",
		Message:   replyCal,
	}
	updated, err := broker.ProcessMessage(msg, existing)
	if err != nil {
		t.Fatalf("ProcessMessage REPLY override: %v", err)
	}
	vevents := updated.SelectComponents("VEVENT")
	if len(vevents) != 2 {
		t.Fatalf("expected 2 VEVENTs (master + materialized override), got %d", len(vevents))
	}
	ov := vevents[1]
	if ov.GetString("RECURRENCE-ID") != "20260303T090000Z" {
		t.Fatalf("materialized RECURRENCE-ID = %q", ov.GetString("RECURRENCE-ID"))
	}
	if att := ov.GetProperty("ATTENDEE"); att == nil || att.Param("PARTSTAT").Value() != "ACCEPTED" {
		t.Fatalf("materialized ATTENDEE PARTSTAT not ACCEPTED: %v", att)
	}

	// ProcessMessageCancel must only cancel matching UID when msg.UID is set.
	other := updated.AddComponent("VEVENT", vobject.WithoutDefaults())
	other.AddProperty("UID", "other-uid")
	other.AddProperty("DTSTART", "20260305T090000Z")
	other.AddProperty("STATUS", "CONFIRMED")
	cancelMsg := &vobject.ITipMessage{UID: "recur-reply-1", Component: "VEVENT", Method: "CANCEL", Sequence: 3}
	broker.ProcessMessageCancel(cancelMsg, updated)
	if other.GetString("STATUS") != "CONFIRMED" {
		t.Fatalf("unrelated UID was cancelled: STATUS=%q", other.GetString("STATUS"))
	}

	// Invalid broker / birthday options propagate errors.
	badBroker := vobject.NewITipBroker(vobject.WithLimits(vobject.Limits{MaxInputBytes: -1}))
	if _, err := badBroker.ParseEvent(existing, []string{"mailto:org@example.test"}, nil); !errors.Is(err, vobject.ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument from invalid broker options, got %v", err)
	}
	badBday := vobject.NewBirthdayCalendarGenerator(nil, vobject.WithLimits(vobject.Limits{MaxInputBytes: -1}))
	if _, err := badBday.Result(); !errors.Is(err, vobject.ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument from invalid birthday options, got %v", err)
	}

	// ICalendarSplitter NextWithError enforces clone budget.
	bigTZ := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VTIMEZONE\r\nTZID:BigTZ\r\nX-PAD:" + strings.Repeat("A", 512) + "\r\nEND:VTIMEZONE\r\nBEGIN:VEVENT\r\nUID:u1\r\nDTSTART:20260101T000000Z\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:u2\r\nDTSTART:20260102T000000Z\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:u3\r\nDTSTART:20260103T000000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	sp, err := vobject.NewICalendarSplitter(bytes.NewBufferString(bigTZ), vobject.WithLimits(vobject.Limits{MaxInputBytes: 2048}))
	if err != nil {
		t.Fatalf("NewICalendarSplitter: %v", err)
	}
	yielded := 0
	for {
		c, err := sp.NextWithError()
		if err != nil {
			t.Fatalf("unexpected error on normal split: %v", err)
		}
		if c == nil {
			break
		}
		yielded++
	}
	if yielded != 3 {
		t.Fatalf("yielded %d calendars, want 3", yielded)
	}
}

func TestRecheckRegressions(t *testing.T) {
	t.Run("COUNT=1 does not fail scan limit on exhaustion", func(t *testing.T) {
		ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:c1\r\nDTSTART:20260105T090000Z\r\nRRULE:FREQ=DAILY;BYDAY=MO,TU;COUNT=1\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		it, err := vobject.NewEventIterator(cal, "c1", time.UTC, vobject.WithLimits(vobject.Limits{MaxRecurrenceScanSteps: 1}))
		if err != nil {
			t.Fatalf("NewEventIterator COUNT=1 with scan limit 1 failed: %v", err)
		}
		if !it.Valid() || it.DTStart().Format("20060102T150405Z") != "20260105T090000Z" {
			t.Fatalf("unexpected first instance: valid=%v start=%v", it.Valid(), it.DTStart())
		}
	})

	t.Run("Recurring GMT+0200 event expands to accurate UTC", func(t *testing.T) {
		ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:off-1\r\nDTSTART;TZID=GMT+0200:20260110T090000\r\nDTEND;TZID=GMT+0200:20260110T100000\r\nRRULE:FREQ=DAILY;COUNT=2\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		exp, err := cal.Expand(
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
			time.UTC,
		)
		if err != nil {
			t.Fatalf("Expand: %v", err)
		}
		evs := exp.SelectComponents("VEVENT")
		if len(evs) != 2 || evs[0].GetString("DTSTART") != "20260110T070000Z" || evs[1].GetString("DTSTART") != "20260111T070000Z" {
			t.Fatalf("unexpected expanded GMT+0200 starts: %v", evs)
		}
	})

	t.Run("Unsorted RDATE included in FreeBusyGenerator", func(t *testing.T) {
		ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:rd-unsorted\r\nDTSTART:20260201T100000Z\r\nDTEND:20260201T110000Z\r\nRDATE:20260210T100000Z,20260203T100000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		gen, err := vobject.NewFreeBusyGenerator(
			time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 2, 5, 0, 0, 0, 0, time.UTC),
			time.UTC,
		)
		if err != nil {
			t.Fatalf("NewFreeBusyGenerator: %v", err)
		}
		gen.SetObjects(cal)
		res, err := gen.Result()
		if err != nil {
			t.Fatalf("Result: %v", err)
		}
		var slots []string
		for _, p := range res.GetComponent("VFREEBUSY").SelectProperties("FREEBUSY") {
			slots = append(slots, p.Value())
		}
		if len(slots) != 2 || slots[1] != "20260203T100000Z/20260203T110000Z" {
			t.Fatalf("unsorted RDATE Feb 3 missing: got %v", slots)
		}
	})

	t.Run("OptionStrictSingle allows trailing space/tab-only lines", func(t *testing.T) {
		ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n \t \r\n\t\r\n"
		if _, err := vobject.ReadString(ics, vobject.WithStrictSingle()); err != nil {
			t.Fatalf("expected trailing whitespace-only lines to pass OptionStrictSingle, got %v", err)
		}
	})

	t.Run("JSON and XML reject reserved BEGIN/END property names and deduplicate RRULE keys", func(t *testing.T) {
		if _, err := vobject.ReadJSONString(`["vcalendar",[["begin",{},"text","VEVENT"]],[]]`); !errors.Is(err, vobject.ErrParse) {
			t.Fatalf("expected ErrParse for JSON BEGIN property, got %v", err)
		}
		if _, err := vobject.ReadXMLString(`<icalendar xmlns="urn:ietf:params:xml:ns:icalendar-2.0"><vcalendar><properties><end><text>VCALENDAR</text></end></properties></vcalendar></icalendar>`); !errors.Is(err, vobject.ErrParse) {
			t.Fatalf("expected ErrParse for XML END property, got %v", err)
		}
		doc, err := vobject.ReadJSONString(`["vcalendar",[["version",{},"text","2.0"]],[["vevent",[["rrule",{},"recur",{"freq":"DAILY","FREQ":"WEEKLY"}]],[]]]]`)
		if err != nil {
			t.Fatalf("ReadJSONString: %v", err)
		}
		if got := doc.GetComponent("VEVENT").GetString("RRULE"); got != "FREQ=WEEKLY" {
			t.Fatalf("duplicate-case RRULE serialized as %q, want FREQ=WEEKLY", got)
		}
	})

	t.Run("ProcessMessageRequest empty calendar does not wipe existing and VERSION SetValue invalidates cache", func(t *testing.T) {
		existing, _ := vobject.ReadVCalendar(strings.NewReader("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:keep-1\r\nDTSTART:20260101T100000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
		emptyReq := vobject.NewVCalendar()
		broker := vobject.NewITipBroker()
		if _, err := broker.ProcessMessage(&vobject.ITipMessage{UID: "keep-1", Component: "VEVENT", Method: "REQUEST", Message: emptyReq}, existing); !errors.Is(err, vobject.ErrITip) {
			t.Fatalf("expected ErrITip for empty REQUEST, got %v", err)
		}
		if len(existing.SelectComponents("VEVENT")) != 1 {
			t.Fatalf("existing VEVENT was wiped by empty REQUEST")
		}

		card := vobject.NewVCard()
		if card.DocumentType() != vobject.VCard40 {
			t.Fatalf("want VCard40, got %v", card.DocumentType())
		}
		card.GetProperty("VERSION").SetValue("3.0")
		if card.DocumentType() != vobject.VCard30 {
			t.Fatalf("VERSION.SetValue did not invalidate cache: got %v", card.DocumentType())
		}
	})
}
