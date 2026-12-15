package vobject_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func TestDateTimeParserAndTimeZoneUtil(t *testing.T) {
	dt, err := vobject.ParseDateTime("20260715T143000Z", nil)
	if err != nil {
		t.Fatalf("ParseDateTime: %v", err)
	}
	if dt.Format(time.RFC3339) != "2026-07-15T14:30:00Z" {
		t.Errorf("got %s", dt.Format(time.RFC3339))
	}

	dur, err := vobject.ParseDuration("-P1W2DT3H4M5S")
	if err != nil {
		t.Fatalf("ParseDuration: %v", err)
	}
	if !dur.Invert || dur.TotalDays() != 9 || dur.Hours != 3 || dur.Minutes != 4 || dur.Seconds != 5 {
		t.Errorf("unexpected duration: %+v", dur)
	}
	if got := dur.ISOString(); got != "-P9DT3H4M5S" {
		t.Errorf("ISOString = %q, want -P9DT3H4M5S", got)
	}

	strDur, err := vobject.ParseDurationAsString("P2DT1H")
	if err != nil || strDur != "+2 days 1 hours" {
		t.Errorf("ParseDurationAsString = %q, err=%v", strDur, err)
	}

	// Windows CLDR timezone + Microsoft prefix + VTIMEZONE X-MICROSOFT-CDO-TZID Sarajevo
	loc, err := vobject.GetTimeZone("W. Europe Standard Time", nil, true)
	if err != nil || loc.String() != "Europe/Berlin" {
		t.Errorf("Windows TZ = %v, err=%v", loc, err)
	}
	loc2, err := vobject.GetTimeZone("(UTC+01:00) Amsterdam, Berlin, Bern, Rome, Stockholm, Vienna", nil, true)
	if err != nil || loc2.String() != "Europe/Berlin" {
		t.Errorf("MS prefixed TZ = %v, err=%v", loc2, err)
	}
	loc3, err := vobject.GetTimeZone("GMT+0200", nil, true)
	if err != nil {
		t.Fatalf("GMT+0200: %v", err)
	}
	_, off := time.Date(2026, 1, 1, 0, 0, 0, 0, loc3).Zone()
	if off != 7200 {
		t.Errorf("GMT+0200 offset = %d, want 7200", off)
	}

	calICS := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VTIMEZONE\r\nTZID:Custom Sarajevo Zone\r\nX-MICROSOFT-CDO-TZID:2\r\nEND:VTIMEZONE\r\nEND:VCALENDAR\r\n"
	cal, err := vobject.ReadVCalendar(strings.NewReader(calICS))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	loc4, err := vobject.GetTimeZone("Custom Sarajevo Zone", cal.Component, true)
	if err != nil || loc4.String() != "Europe/Sarajevo" {
		t.Errorf("Sarajevo CDO TZ = %v, err=%v", loc4, err)
	}
}

func TestRRuleIteratorAndExpand(t *testing.T) {
	start := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC) // Monday
	it, err := vobject.NewRRuleIterator("FREQ=WEEKLY;COUNT=4;BYDAY=MO,WE", start)
	if err != nil {
		t.Fatalf("NewRRuleIterator: %v", err)
	}
	var got []string
	for ; it.Valid(); it.Next() {
		got = append(got, it.Current().Format("2006-01-02"))
	}
	want := []string{"2026-01-05", "2026-01-07", "2026-01-12", "2026-01-14"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("weekly occurrences = %v, want %v", got, want)
	}

	// Monthly last workday using BYDAY + BYSETPOS=-1
	mStart := time.Date(2026, 1, 30, 10, 0, 0, 0, time.UTC)
	mit, err := vobject.NewRRuleIterator("FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=3", mStart)
	if err != nil {
		t.Fatalf("monthly BYSETPOS: %v", err)
	}
	var mgot []string
	for ; mit.Valid(); mit.Next() {
		mgot = append(mgot, mit.Current().Format("2006-01-02"))
	}
	mwant := []string{"2026-01-30", "2026-02-27", "2026-03-31"}
	if strings.Join(mgot, ",") != strings.Join(mwant, ",") {
		t.Errorf("monthly last workday = %v, want %v", mgot, mwant)
	}

	// VCalendar.Expand with EXDATE and RECURRENCE-ID override
	ics := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:rec-1@example.test\r\n" +
		"DTSTAMP:20260101T000000Z\r\n" +
		"DTSTART:20260101T100000Z\r\n" +
		"DTEND:20260101T110000Z\r\n" +
		"RRULE:FREQ=DAILY;COUNT=4\r\n" +
		"EXDATE:20260102T100000Z\r\n" +
		"SUMMARY:Standup\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:rec-1@example.test\r\n" +
		"DTSTAMP:20260101T000000Z\r\n" +
		"RECURRENCE-ID:20260103T100000Z\r\n" +
		"DTSTART:20260103T140000Z\r\n" +
		"DTEND:20260103T150000Z\r\n" +
		"SUMMARY:Moved Standup\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	exp, err := cal.Expand(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
		time.UTC,
	)
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	evs := exp.SelectComponents("VEVENT")
	if len(evs) != 3 {
		t.Fatalf("expanded event count = %d, want 3 (Jan 1, Jan 3 moved, Jan 4)", len(evs))
	}
	if evs[1].GetString("SUMMARY") != "Moved Standup" || evs[1].GetString("DTSTART") != "20260103T140000Z" {
		t.Errorf("override event mismatch: %s", evs[1].Serialize())
	}
}

func TestFreeBusyGenerator(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:fb-1@example.test\r\n" +
		"DTSTART:20260201T090000Z\r\n" +
		"DTEND:20260201T100000Z\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:fb-2@example.test\r\n" +
		"DTSTART:20260201T110000Z\r\n" +
		"DTEND:20260201T120000Z\r\n" +
		"STATUS:TENTATIVE\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:fb-3@example.test\r\n" +
		"DTSTART:20260201T130000Z\r\n" +
		"DTEND:20260201T140000Z\r\n" +
		"TRANSP:TRANSPARENT\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	gen, err := vobject.NewFreeBusyGenerator(
		time.Date(2026, 2, 1, 8, 0, 0, 0, time.UTC),
		time.Date(2026, 2, 1, 18, 0, 0, 0, time.UTC),
		time.UTC,
	)
	if err != nil {
		t.Fatalf("NewFreeBusyGenerator: %v", err)
	}
	if err := gen.AddObjectStrings(ics); err != nil {
		t.Fatalf("AddObjectStrings: %v", err)
	}
	res, err := gen.Result()
	if err != nil {
		t.Fatalf("Result: %v", err)
	}
	vfb := res.GetComponent("VFREEBUSY")
	if vfb == nil {
		t.Fatal("missing VFREEBUSY")
	}
	free1, err := vfb.IsFree(
		time.Date(2026, 2, 1, 9, 30, 0, 0, time.UTC),
		time.Date(2026, 2, 1, 9, 45, 0, 0, time.UTC),
	)
	if err != nil || free1 {
		t.Errorf("09:30-09:45 should be busy, free=%v err=%v", free1, err)
	}
	free2, err := vfb.IsFree(
		time.Date(2026, 2, 1, 13, 15, 0, 0, time.UTC),
		time.Date(2026, 2, 1, 13, 45, 0, 0, time.UTC),
	)
	if err != nil || !free2 {
		t.Errorf("13:15-13:45 (transparent) should be free, free=%v err=%v", free2, err)
	}
}

func TestSplitters(t *testing.T) {
	multiICS := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"BEGIN:VTIMEZONE\r\nTZID:Europe/Berlin\r\nEND:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\nUID:u1\r\nDTSTART:20260301T090000Z\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:u2\r\nDTSTART:20260302T090000Z\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:u1\r\nRECURRENCE-ID:20260301T090000Z\r\nDTSTART:20260301T100000Z\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	sp, err := vobject.NewICalendarSplitterString(multiICS)
	if err != nil {
		t.Fatalf("NewICalendarSplitterString: %v", err)
	}
	c1 := sp.Next()
	c2 := sp.Next()
	c3 := sp.Next()
	if c1 == nil || c2 == nil || c3 != nil {
		t.Fatalf("expected 2 split calendars, got c1=%v c2=%v c3=%v", c1 != nil, c2 != nil, c3 != nil)
	}
	if len(c1.SelectComponents("VEVENT")) != 2 {
		t.Errorf("u1 calendar should group 2 VEVENTs, got %d", len(c1.SelectComponents("VEVENT")))
	}
	if len(c2.SelectComponents("VTIMEZONE")) != 1 {
		t.Errorf("u2 calendar should preserve VTIMEZONE, got %d", len(c2.SelectComponents("VTIMEZONE")))
	}

	multiVCF := "BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Alpha\r\nEND:VCARD\r\nBEGIN:VCARD\r\nVERSION:4.0\r\nFN:Beta\r\nEND:VCARD\r\n"
	vsp, err := vobject.NewVCardSplitterString(multiVCF)
	if err != nil {
		t.Fatalf("NewVCardSplitterString: %v", err)
	}
	vc1, err := vsp.Next()
	if err != nil || vc1 == nil || vc1.GetString("FN") != "Alpha" {
		t.Fatalf("first vCard = %v, err=%v", vc1, err)
	}
	vc2, err := vsp.Next()
	if err != nil || vc2 == nil || vc2.GetString("FN") != "Beta" {
		t.Fatalf("second vCard = %v, err=%v", vc2, err)
	}
	vc3, err := vsp.Next()
	if err != nil || vc3 != nil {
		t.Fatalf("expected EOF nil, got vc3=%v err=%v", vc3, err)
	}
}

func TestITipBrokerAndBirthdayCalendar(t *testing.T) {
	invite := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:itip-1@example.test\r\n" +
		"DTSTART:20260401T100000Z\r\n" +
		"DTEND:20260401T110000Z\r\n" +
		"SUMMARY:Design Review\r\n" +
		"ORGANIZER;CN=Organizer:mailto:org@example.test\r\n" +
		"ATTENDEE;CN=Guest:mailto:guest@example.test\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := vobject.ReadVCalendar(strings.NewReader(invite))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	broker := vobject.NewITipBroker()
	msgs, err := broker.ParseEvent(cal, []string{"mailto:org@example.test"}, nil)
	if err != nil {
		t.Fatalf("ParseEvent: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Method != "REQUEST" || msgs[0].Recipient != "mailto:guest@example.test" {
		t.Fatalf("unexpected iTIP REQUEST messages: %+v", msgs)
	}

	// Guest accepts and replies
	guestCal, err := broker.ProcessMessage(msgs[0], nil)
	if err != nil || guestCal == nil {
		t.Fatalf("ProcessMessage(REQUEST): %v", err)
	}
	guestCalAccepted := &vobject.VCalendar{Component: guestCal.Clone()}
	guestCalAccepted.GetComponent("VEVENT").GetProperty("ATTENDEE").SetParam("PARTSTAT", "ACCEPTED")
	replies, err := broker.ParseEvent(guestCalAccepted, []string{"mailto:guest@example.test"}, guestCal)
	if err != nil || len(replies) != 1 || replies[0].Method != "REPLY" {
		t.Fatalf("expected REPLY message, got %+v err=%v", replies, err)
	}
	updatedOrg, err := broker.ProcessMessage(replies[0], cal)
	if err != nil || updatedOrg == nil {
		t.Fatalf("ProcessMessage(REPLY): %v", err)
	}
	if got := updatedOrg.GetComponent("VEVENT").GetProperty("ATTENDEE").Param("PARTSTAT").Value(); got != "ACCEPTED" {
		t.Errorf("organizer PARTSTAT = %q, want ACCEPTED", got)
	}

	// BirthdayCalendarGenerator
	bdayCard := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:card-1\r\nFN:Jane Van Placeholder\r\nBDAY:--04-15\r\nEND:VCARD\r\n"
	bgen := vobject.NewBirthdayCalendarGenerator(nil)
	if err := bgen.AddObjectStrings(bdayCard); err != nil {
		t.Fatalf("AddObjectStrings: %v", err)
	}
	bcal, err := bgen.Result()
	if err != nil {
		t.Fatalf("BirthdayCalendarGenerator.Result: %v", err)
	}
	bev := bcal.GetComponent("VEVENT")
	if bev == nil {
		t.Fatal("missing birthday VEVENT")
	}
	if got := bev.GetString("SUMMARY"); got != "Jane Van Placeholder's Birthday" {
		t.Errorf("birthday SUMMARY = %q", got)
	}
	if got := bev.GetString("DTSTART"); got != "20000415" {
		t.Errorf("birthday DTSTART = %q, want 20000415", got)
	}
	if got := bev.GetProperty("X-SABRE-BDAY").Param("X-SABRE-OMIT-YEAR").Value(); got != "2000" {
		t.Errorf("X-SABRE-OMIT-YEAR = %q, want 2000", got)
	}

	// Verify VAlarm EffectiveTriggerTime & IsInTimeRange
	alarmCal := vobject.NewVCalendar()
	ev := alarmCal.AddComponent("VEVENT")
	ev.AddProperty("DTSTART", "20260401T100000Z")
	ev.AddProperty("DTEND", "20260401T110000Z")
	al := ev.AddComponent("VALARM", vobject.WithoutDefaults())
	al.AddProperty("ACTION", "DISPLAY")
	al.AddProperty("TRIGGER", "-PT15M")
	trig, err := al.EffectiveTriggerTime()
	if err != nil || trig.Format(time.RFC3339) != "2026-04-01T09:45:00Z" {
		t.Errorf("EffectiveTriggerTime = %v, err=%v", trig, err)
	}
	if _, err := vobject.NewEventIterator(cal, "", time.UTC); !errors.Is(err, vobject.ErrInvalidArgument) {
		t.Errorf("empty UID should return ErrInvalidArgument, got %v", err)
	}
}
