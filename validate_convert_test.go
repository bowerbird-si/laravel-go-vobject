package vobject_test

import (
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func TestValidateAndRepairVCard(t *testing.T) {
	vcf := "BEGIN:VCARD\r\n" +
		"VERSION:3.0\r\n" +
		"N:Van Placeholder;Jane\r\n" +
		"PHOTO;ENCODING=BASE64;TYPE=JPEG:AQID\r\n" +
		"X_BAD:hello\x00world\r\n" +
		"END:VCARD\r\n"

	card, err := vobject.ReadVCard(strings.NewReader(vcf), vobject.WithForgiving())
	if err != nil {
		t.Fatalf("ReadVCard: %v", err)
	}

	// Without repair: expect errors for missing FN, short N, BASE64, control char, bad prop name, warning for UID.
	msgs := card.Validate(0)
	if len(msgs) < 5 {
		t.Fatalf("expected >= 5 validation messages, got %d: %+v", len(msgs), msgs)
	}

	// With repair:
	repaired := card.Validate(vobject.ValidateRepair)
	for _, m := range repaired {
		if m.Level == vobject.LevelError {
			t.Errorf("unexpected unrepaired error: %s", m.Message)
		}
	}
	if got := card.GetString("FN"); got != "Jane Van Placeholder" {
		t.Errorf("repaired FN = %q, want Jane Van Placeholder", got)
	}
	if len(card.GetProperty("N").Parts()) != 5 {
		t.Errorf("repaired N parts = %v, want 5", card.GetProperty("N").Parts())
	}
	if got := card.GetProperty("PHOTO").Param("ENCODING").Value(); got != "B" {
		t.Errorf("repaired ENCODING = %q, want B", got)
	}
	if !card.Has("UID") {
		t.Error("repaired vCard missing UID")
	}
}

func TestValidateVCalendarCalDAVProfile(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//Test//EN\r\n" +
		"METHOD:REQUEST\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:1@example.test\r\n" +
		"DTSTAMP:20260101T000000Z\r\n" +
		"DTSTART:20260102T000000Z\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VTODO\r\n" +
		"UID:2@example.test\r\n" +
		"DTSTAMP:20260101T000000Z\r\n" +
		"DTSTART:20260105T000000Z\r\n" +
		"DUE:20260104T000000Z\r\n" +
		"END:VTODO\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	msgs := cal.Validate(vobject.ValidateProfileCalDAV)
	wantSubstrs := []string{
		"DUE must occur after DTSTART",
		"same UID",
		"1 type of component",
		"MUST NOT have a METHOD",
	}
	joined := ""
	for _, m := range msgs {
		joined += m.Message + "\n"
	}
	for _, sub := range wantSubstrs {
		if !strings.Contains(joined, sub) {
			t.Errorf("expected validation message containing %q, got:\n%s", sub, joined)
		}
	}
}

func TestValidateRecurRepair(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:r1@example.test\r\n" +
		"DTSTAMP:20260101T000000Z\r\n" +
		"DTSTART:20260101T100000Z\r\n" +
		"RRULE:FREQ=YEARLY;BYMONTH=1,13;BYWEEKNO=0,5;BYYEARDAY=0,100;COUNT=\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	msgs := cal.Validate(vobject.ValidateRepair)
	if len(msgs) != 4 {
		t.Fatalf("expected 4 repaired RRULE issues, got %d: %+v", len(msgs), msgs)
	}
	rr := cal.GetComponent("VEVENT").GetString("RRULE")
	if strings.Contains(rr, "13") || strings.Contains(rr, "COUNT") || strings.Contains(rr, "=0") {
		t.Errorf("repaired RRULE still contains invalid parts: %q", rr)
	}
}

func TestVCardConvert30To40AndBack(t *testing.T) {
	v3 := "BEGIN:VCARD\r\n" +
		"VERSION:3.0\r\n" +
		"FN:Jane Van Placeholder\r\n" +
		"PHOTO;ENCODING=b;TYPE=JPEG:AQID\r\n" +
		"BDAY;X-APPLE-OMIT-YEAR=1604:1604-04-15\r\n" +
		"EMAIL;TYPE=WORK,PREF:jane@example.test\r\n" +
		"X-ABSHOWAS:COMPANY\r\n" +
		"X-ANNIVERSARY;VALUE=DATE-AND-OR-TIME:2020-06-01\r\n" +
		"LABEL:123 Test St\r\n" +
		"END:VCARD\r\n"

	card3, err := vobject.ReadVCard(strings.NewReader(v3))
	if err != nil {
		t.Fatalf("ReadVCard: %v", err)
	}
	card4, err := card3.Convert(vobject.VCard40)
	if err != nil {
		t.Fatalf("Convert(VCard40): %v", err)
	}
	if card4.DocumentType() != vobject.VCard40 {
		t.Fatalf("converted DocumentType = %v, want VCard40", card4.DocumentType())
	}
	if card4.Has("LABEL") {
		t.Error("LABEL must be removed in vCard 4.0")
	}
	if got := card4.GetString("PHOTO"); got != "data:image/jpeg;base64,AQID" {
		t.Errorf("vCard 4.0 PHOTO = %q", got)
	}
	if got := card4.GetString("BDAY"); got != "--04-15" {
		t.Errorf("vCard 4.0 BDAY = %q, want --04-15", got)
	}
	if got := card4.GetString("KIND"); got != "ORG" {
		t.Errorf("vCard 4.0 KIND = %q, want ORG", got)
	}
	if got := card4.GetString("ANNIVERSARY"); got != "2020-06-01" {
		t.Errorf("vCard 4.0 ANNIVERSARY = %q", got)
	}
	email := card4.GetProperty("EMAIL")
	if email.Param("PREF") == nil || email.Param("PREF").Value() != "1" {
		t.Errorf("vCard 4.0 EMAIL missing PREF=1: %s", email.Serialize())
	}

	// Convert back 4.0 -> 3.0.
	back3, err := card4.Convert(vobject.VCard30)
	if err != nil {
		t.Fatalf("Convert(VCard30): %v", err)
	}
	if got := back3.GetString("BDAY"); got != "1604-04-15" {
		t.Errorf("back3 BDAY = %q, want 1604-04-15", got)
	}
	if back3.GetProperty("BDAY").Param("X-APPLE-OMIT-YEAR") == nil {
		t.Error("back3 BDAY missing X-APPLE-OMIT-YEAR")
	}
	if got := back3.GetString("X-ABSHOWAS"); got != "COMPANY" {
		t.Errorf("back3 X-ABSHOWAS = %q, want COMPANY", got)
	}
	if got := back3.GetString("X-ANNIVERSARY"); got != "2020-06-01" {
		t.Errorf("back3 X-ANNIVERSARY = %q", got)
	}
	if back3.GetProperty("PHOTO").Param("ENCODING").Value() != "b" {
		t.Errorf("back3 PHOTO ENCODING = %q, want b", back3.GetProperty("PHOTO").Param("ENCODING").Value())
	}
}
