package vobject_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func TestVersion(t *testing.T) {
	if vobject.Version != "5.0.0" {
		t.Fatalf("Version = %q, want 5.0.0", vobject.Version)
	}
}

func TestMimeDirParseAndSerializeRoundTrip(t *testing.T) {
	ics := "\xEF\xBB\xBFBEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example Corp//Cal 1.0//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:evt-1@example.test\r\n" +
		"DTSTAMP:20260115T090000Z\r\n" +
		"DTSTART:20260120T100000Z\r\n" +
		"DTEND:20260120T110000Z\r\n" +
		"SUMMARY;ALTREP=\"http://example.test/doc^nline^'q^^\":Team Sync\\, Q1\\;\r\n" +
		"  Notes\\nSecond line\r\n" +
		"CATEGORIES:WORK,PLANNING\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	doc, err := vobject.ReadString(ics)
	if err != nil {
		t.Fatalf("ReadString: %v", err)
	}
	cal, ok := doc.AsVCalendar()
	if !ok {
		t.Fatalf("expected VCalendar, got %s", doc.Name)
	}
	if cal.DocumentType() != vobject.ICalendar20 {
		t.Fatalf("DocumentType = %v, want ICalendar20", cal.DocumentType())
	}
	ev := cal.GetBaseComponent("VEVENT")
	if ev == nil {
		t.Fatal("missing VEVENT")
	}
	sum := ev.GetProperty("SUMMARY")
	if got, want := sum.Value(), "Team Sync, Q1; Notes\nSecond line"; got != want {
		t.Errorf("SUMMARY = %q, want %q", got, want)
	}
	altrep := sum.Param("ALTREP")
	if altrep == nil || altrep.Value() != "http://example.test/doc\nline\"q^" {
		t.Errorf("ALTREP = %v, want RFC 6868 unescaped value", altrep)
	}
	cats := ev.GetProperty("CATEGORIES").Parts()
	if len(cats) != 2 || cats[0] != "WORK" || cats[1] != "PLANNING" {
		t.Errorf("CATEGORIES parts = %v", cats)
	}

	out := vobject.Write(cal)
	if !strings.HasPrefix(out, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n") {
		t.Errorf("unexpected serialized prefix: %q", out[:min(len(out), 80)])
	}
	if !strings.Contains(out, `ALTREP="http://example.test/doc^nline^'q^^"`) {
		t.Errorf("serialized output missing RFC 6868 param escaping:\n%s", out)
	}

	// Re-parse serialized output and verify equality.
	doc2, err := vobject.ReadString(out)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if got := doc2.GetComponent("VEVENT").GetString("SUMMARY"); got != sum.Value() {
		t.Errorf("round-trip SUMMARY = %q, want %q", got, sum.Value())
	}
}

func TestMimeDirFoldingUTF8(t *testing.T) {
	cal := vobject.NewVCalendar()
	ev := cal.AddComponent("VEVENT")
	// 40 2-byte UTF-8 characters = 80 bytes (must fold cleanly without splitting a rune).
	longText := strings.Repeat("é", 40)
	ev.AddProperty("SUMMARY", longText)
	out := cal.Serialize()

	// Every physical line must be <= 75 bytes and valid UTF-8.
	for _, line := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Errorf("line exceeds 75 octets (%d): %q", len(line), line)
		}
		if !vobject.IsUTF8(line) {
			t.Errorf("folded line split UTF-8 sequence: %q", line)
		}
	}

	doc, err := vobject.ReadString(out)
	if err != nil {
		t.Fatalf("re-parse folded UTF-8: %v", err)
	}
	if got := doc.GetComponent("VEVENT").GetString("SUMMARY"); got != longText {
		t.Errorf("unfolded UTF-8 mismatch: got %q, want %q", got, longText)
	}
}

func TestMimeDirVCard21BareParamsQuotedPrintableAndCharset(t *testing.T) {
	vcf := "BEGIN:VCARD\r\n" +
		"VERSION:2.1\r\n" +
		"N;CHARSET=ISO-8859-1:Van Placeholder;Jan\xe9;;;\r\n" +
		"FN;QUOTED-PRINTABLE:Jane=20Van=0A=\r\n" +
		" Placeholder\r\n" +
		"ITEM1.EMAIL;WORK;PREF:jane@example.test\r\n" +
		"TEL;HOME;VOICE:+1-555-0100\r\n" +
		"END:VCARD\r\n"

	card, err := vobject.ReadVCard(strings.NewReader(vcf))
	if err != nil {
		t.Fatalf("ReadVCard: %v", err)
	}
	if card.DocumentType() != vobject.VCard21 {
		t.Fatalf("DocumentType = %v, want VCard21", card.DocumentType())
	}
	nParts := card.GetProperty("N").Parts()
	if len(nParts) < 2 || nParts[1] != "Jané" {
		t.Errorf("N parts = %v, want Jané", nParts)
	}
	if got := card.GetString("FN"); got != "Jane Van\nPlaceholder" {
		t.Errorf("FN = %q, want %q", got, "Jane Van\nPlaceholder")
	}

	// Group selection: ITEM1.EMAIL, ITEM1., .EMAIL
	if got := len(card.Select("ITEM1.EMAIL")); got != 1 {
		t.Errorf("Select(ITEM1.EMAIL) len = %d, want 1", got)
	}
	if got := len(card.Select("ITEM1.")); got != 1 {
		t.Errorf("Select(ITEM1.) len = %d, want 1", got)
	}
	if got := len(card.Select(".EMAIL")); got != 0 {
		t.Errorf("Select(.EMAIL) len = %d, want 0", got)
	}

	// Preferred / GetByType / GetByTypes
	pref := card.Preferred("EMAIL")
	if pref == nil || pref.Value() != "jane@example.test" {
		t.Errorf("Preferred(EMAIL) = %v", pref)
	}
	if got := card.GetByType("TEL", "home"); got == nil || got.Value() != "+1-555-0100" {
		t.Errorf("GetByType(TEL, home) = %v", got)
	}
	if got := card.GetByTypes("TEL", []string{"VOICE", "HOME"}); got == nil {
		t.Errorf("GetByTypes(TEL, [VOICE, HOME]) = nil")
	}

	// vCard 2.1 serialization uses QUOTED-PRINTABLE for multiline FN and bare params.
	ser := card.Serialize()
	if !strings.Contains(ser, "FN;ENCODING=QUOTED-PRINTABLE:Jane Van=0APlaceholder") {
		t.Errorf("unexpected vCard 2.1 QP serialization:\n%s", ser)
	}
	if !strings.Contains(ser, "ITEM1.EMAIL;WORK;PREF:jane@example.test") {
		t.Errorf("unexpected vCard 2.1 bare params:\n%s", ser)
	}
}

func TestMimeDirForgivingAndIgnoreInvalidLines(t *testing.T) {
	bad := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"X_CUSTOM/PROP:val\r\n" +
		"NOT A VALID LINE\r\n" +
		"END:VCALENDAR\r\n"

	if _, err := vobject.ReadString(bad); !errors.Is(err, vobject.ErrParse) {
		t.Fatalf("expected ErrParse in strict mode, got %v", err)
	}
	doc, err := vobject.ReadString(bad, vobject.WithForgiving(), vobject.WithIgnoreInvalidLines())
	if err != nil {
		t.Fatalf("ReadString forgiving+ignore: %v", err)
	}
	if got := doc.GetString("X_CUSTOM/PROP"); got != "val" {
		t.Errorf("X_CUSTOM/PROP = %q, want val", got)
	}
}

func TestMimeDirPrematureEOFAtRootTolerated(t *testing.T) {
	doc, err := vobject.ReadString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n")
	if err != nil {
		t.Fatalf("expected root premature EOF tolerance, got %v", err)
	}
	if doc.GetString("VERSION") != "2.0" {
		t.Errorf("VERSION = %q", doc.GetString("VERSION"))
	}

	// Premature EOF inside nested component MUST fail with ErrParse (not clean ErrEOF).
	_, err = vobject.ReadString("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:1\r\n")
	if !errors.Is(err, vobject.ErrParse) {
		t.Fatalf("expected ErrParse inside nested component, got %v", err)
	}
}

func TestStringUtilAndUUID(t *testing.T) {
	u := vobject.GenerateUUID()
	if !vobject.ValidateUUID(u) {
		t.Errorf("generated UUID invalid: %q", u)
	}
	if vobject.ValidateUUID("not-a-uuid") {
		t.Error("invalid UUID accepted")
	}
	if vobject.IsUTF8("hello\x00world") {
		t.Error("NUL byte should fail IsUTF8")
	}
	if !vobject.IsUTF8("hello\tworld\r\n") {
		t.Error("tab/CRLF should pass IsUTF8")
	}
	if got := vobject.ConvertToUTF8("caf\xe9\x00!"); got != "café!" {
		t.Errorf("ConvertToUTF8 = %q, want %q", got, "café!")
	}
}
