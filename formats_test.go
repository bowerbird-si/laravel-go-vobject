package vobject_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func TestJCalRoundTrip(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:jcal-1@example.test\r\n" +
		"DTSTART;VALUE=DATE:20260501\r\n" +
		"DTSTAMP:20260501T080000Z\r\n" +
		"SUMMARY:Launch Day\r\n" +
		"GEO:52.3676;4.9041\r\n" +
		"PRIORITY:5\r\n" +
		"RRULE:FREQ=WEEKLY;COUNT=3;BYDAY=MO,FR;UNTIL=20260601T000000Z\r\n" +
		"FREEBUSY:20260501T090000Z/PT1H\r\n" +
		"REQUEST-STATUS:2.0;Success\r\n" +
		"DEFAULT-ALARM:TRUE\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	doc, err := vobject.ReadString(ics)
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	jBytes, err := vobject.WriteJSON(doc)
	if err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}

	var parsed []any
	if err := json.Unmarshal(jBytes, &parsed); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if len(parsed) != 3 || parsed[0] != "vcalendar" {
		t.Fatalf("unexpected jCal root: %s", string(jBytes))
	}

	doc2, err := vobject.ReadJSONString(string(jBytes))
	if err != nil {
		t.Fatalf("ReadJSONString: %v", err)
	}
	ev := doc2.GetComponent("VEVENT")
	if ev == nil {
		t.Fatal("missing VEVENT after jCal round-trip")
	}
	if got := ev.GetProperty("DTSTART").ValueType(); got != "DATE" {
		t.Errorf("DTSTART value type = %q, want DATE", got)
	}
	if !ev.GetProperty("DTSTART").HasParam("VALUE") {
		t.Errorf("DTSTART should restore explicit VALUE=DATE parameter")
	}
	if got := ev.GetString("GEO"); got != "52.3676;4.9041" {
		t.Errorf("GEO = %q, want 52.3676;4.9041", got)
	}
	if !ev.GetProperty("DEFAULT-ALARM").Bool() {
		t.Errorf("DEFAULT-ALARM = false, want true")
	}
	if got := ev.GetString("FREEBUSY"); got != "20260501T090000Z/PT1H" {
		t.Errorf("FREEBUSY = %q, want 20260501T090000Z/PT1H", got)
	}
}

func TestJCardRoundTrip(t *testing.T) {
	vcf := "BEGIN:VCARD\r\n" +
		"VERSION:4.0\r\n" +
		"FN:Jane Van Placeholder\r\n" +
		"N:Van Placeholder;Jane;;;\r\n" +
		"BDAY:--0415\r\n" +
		"REV:20260101T120000Z\r\n" +
		"ITEM1.EMAIL;TYPE=work:jane@example.test\r\n" +
		"END:VCARD\r\n"

	card, err := vobject.ReadVCard(strings.NewReader(vcf))
	if err != nil {
		t.Fatalf("ReadVCard: %v", err)
	}
	jBytes, err := vobject.WriteJSON(card)
	if err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	var parsed []any
	if err := json.Unmarshal(jBytes, &parsed); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(parsed) != 2 || parsed[0] != "vcard" {
		t.Fatalf("jCard should have 2 elements, got: %s", string(jBytes))
	}
	if !strings.Contains(string(jBytes), `"group":"ITEM1"`) {
		t.Errorf("jCard missing group parameter: %s", string(jBytes))
	}

	doc2, err := vobject.ReadJSONString(string(jBytes))
	if err != nil {
		t.Fatalf("ReadJSONString: %v", err)
	}
	if got := doc2.GetString("ITEM1.EMAIL"); got != "jane@example.test" {
		t.Errorf("ITEM1.EMAIL = %q", got)
	}
}

func TestXCalAndXCardRoundTrip(t *testing.T) {
	emptyCal, err := vobject.ReadString("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n")
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	xmlOut, err := vobject.WriteXML(emptyCal)
	if err != nil {
		t.Fatalf("WriteXML: %v", err)
	}
	wantEmpty := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
		"<icalendar xmlns=\"urn:ietf:params:xml:ns:icalendar-2.0\">\n" +
		" <vcalendar/>\n" +
		"</icalendar>\n"
	if xmlOut != wantEmpty {
		t.Errorf("empty xCal:\ngot:\n%s\nwant:\n%s", xmlOut, wantEmpty)
	}

	ics := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:xcal-1@example.test\r\n" +
		"DTSTART;TZID=Europe/Berlin:20260701T090000\r\n" +
		"GEO:52.52;13.405\r\n" +
		"RRULE:FREQ=DAILY;COUNT=2\r\n" +
		"SUMMARY:Berlin Summit\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	doc, err := vobject.ReadString(ics)
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	xcalStr, err := vobject.WriteXML(doc)
	if err != nil {
		t.Fatalf("WriteXML: %v", err)
	}
	doc2, err := vobject.ReadXMLString(xcalStr)
	if err != nil {
		t.Fatalf("ReadXMLString: %v", err)
	}
	ev := doc2.GetComponent("VEVENT")
	if ev == nil || ev.GetString("SUMMARY") != "Berlin Summit" || ev.GetString("GEO") != "52.52;13.405" {
		t.Errorf("xCal round-trip mismatch:\nXML:\n%s\nICS:\n%s", xcalStr, doc2.Serialize())
	}
	if tz := ev.GetProperty("DTSTART").Param("TZID"); tz == nil || tz.Value() != "Europe/Berlin" {
		t.Errorf("xCal lost TZID parameter: %v", tz)
	}

	vcf := "BEGIN:VCARD\r\n" +
		"VERSION:4.0\r\n" +
		"FN:Jane Van Placeholder\r\n" +
		"N:Van Placeholder;Jane;;;\r\n" +
		"ITEM1.EMAIL;TYPE=work:jane@example.test\r\n" +
		"END:VCARD\r\n"
	card, err := vobject.ReadVCard(strings.NewReader(vcf))
	if err != nil {
		t.Fatalf("ReadVCard: %v", err)
	}
	xcardStr, err := vobject.WriteXML(card)
	if err != nil {
		t.Fatalf("WriteXML vCard: %v", err)
	}
	if strings.Contains(xcardStr, "<version>") {
		t.Errorf("xCard must omit VERSION:\n%s", xcardStr)
	}
	if !strings.Contains(xcardStr, `<group name="item1">`) {
		t.Errorf("xCard missing group element:\n%s", xcardStr)
	}
	card2, err := vobject.ReadXMLString(xcardStr)
	if err != nil {
		t.Fatalf("ReadXMLString vCard: %v", err)
	}
	if card2.GetString("VERSION") != "4.0" {
		t.Errorf("xCard parse should synthesize VERSION:4.0, got %q", card2.GetString("VERSION"))
	}
	if got := card2.GetString("ITEM1.EMAIL"); got != "jane@example.test" {
		t.Errorf("xCard ITEM1.EMAIL = %q", got)
	}
}

func TestXMLRejectsDoctypeAndEntities(t *testing.T) {
	xxe := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE foo [ <!ENTITY xxe SYSTEM "file:///etc/passwd"> ]>
<icalendar xmlns="urn:ietf:params:xml:ns:icalendar-2.0"><vcalendar/></icalendar>`
	if _, err := vobject.ReadXMLString(xxe); !errors.Is(err, vobject.ErrParse) {
		t.Fatalf("expected ErrParse rejecting DOCTYPE/ENTITY, got %v", err)
	}
}
