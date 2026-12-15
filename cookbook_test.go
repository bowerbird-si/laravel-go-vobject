package vobject_test

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func TestCookbookRecipes(t *testing.T) {
	t.Run("recipe 1 repair and upgrade vcard", func(t *testing.T) {
		raw := "BEGIN:VCARD\r\nVERSION:3.0\r\nN:Van Placeholder;Jane;;;\r\nEMAIL;TYPE=WORK,PREF:jane@example.test\r\nEND:VCARD\r\n"
		card, err := vobject.ReadVCard(strings.NewReader(raw), vobject.WithForgiving())
		if err != nil {
			t.Fatalf("ReadVCard: %v", err)
		}
		warnings := card.Validate(vobject.ValidateRepair)
		if len(warnings) == 0 {
			t.Fatal("expected repair warnings")
		}
		v4, err := card.Convert(vobject.VCard40)
		if err != nil {
			t.Fatalf("Convert: %v", err)
		}
		out := v4.Serialize()
		if !strings.Contains(out, "VERSION:4.0\r\n") || !strings.Contains(out, "FN:Jane Van Placeholder\r\n") {
			t.Errorf("unexpected v4 output:\n%s", out)
		}
	})

	t.Run("recipe 2 expand month in timezone", func(t *testing.T) {
		rawICS := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Example//Test//EN\r\n" +
			"BEGIN:VEVENT\r\nUID:m1@example.test\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20260301T090000Z\r\nDTEND:20260301T100000Z\r\nRRULE:FREQ=WEEKLY;COUNT=6\r\nEND:VEVENT\r\n" +
			"END:VCALENDAR\r\n"
		loc, err := vobject.GetTimeZone("Europe/Amsterdam", nil, true)
		if err != nil {
			t.Fatalf("GetTimeZone: %v", err)
		}
		cal, err := vobject.ReadVCalendar(strings.NewReader(rawICS))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		start := time.Date(2026, time.March, 1, 0, 0, 0, 0, loc)
		end := start.AddDate(0, 1, 0)
		expanded, err := cal.Expand(start, end, loc, vobject.WithLimits(vobject.Limits{
			MaxRecurrences: 500,
			MaxExpandRange: 40 * 24 * time.Hour,
		}))
		if err != nil {
			t.Fatalf("Expand: %v", err)
		}
		if got := len(expanded.SelectComponents("VEVENT")); got != 5 {
			t.Errorf("March weekly count = %d, want 5", got)
		}
	})

	t.Run("recipe 3 split vcard stream and build birthday calendar", func(t *testing.T) {
		stream := "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:c1\r\nFN:Jane Van Placeholder\r\nBDAY:1990-05-20\r\nEND:VCARD\r\n" +
			"BEGIN:VCARD\r\nVERSION:4.0\r\nUID:c2\r\nFN:No Birthday\r\nEND:VCARD\r\n"
		var r io.Reader = strings.NewReader(stream)
		splitter, err := vobject.NewVCardSplitter(r)
		if err != nil {
			t.Fatalf("NewVCardSplitter: %v", err)
		}
		var cards []*vobject.VCard
		for {
			card, err := splitter.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if card == nil {
				break
			}
			cards = append(cards, card)
		}
		gen := vobject.NewBirthdayCalendarGenerator(cards)
		cal, err := gen.Result()
		if err != nil {
			t.Fatalf("Result: %v", err)
		}
		if got := len(cal.SelectComponents("VEVENT")); got != 1 {
			t.Errorf("birthday events = %d, want 1", got)
		}
	})

	t.Run("recipe 4 free-busy slot availability", func(t *testing.T) {
		rawICS := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:b1\r\nDTSTART:20260410T100000Z\r\nDTEND:20260410T110000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		cal, err := vobject.ReadVCalendar(strings.NewReader(rawICS))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		gen, err := vobject.NewFreeBusyGenerator(
			time.Date(2026, 4, 10, 8, 0, 0, 0, time.UTC),
			time.Date(2026, 4, 10, 18, 0, 0, 0, time.UTC),
			time.UTC,
		)
		if err != nil {
			t.Fatalf("NewFreeBusyGenerator: %v", err)
		}
		gen.SetObjects(cal)
		report, err := gen.Result()
		if err != nil {
			t.Fatalf("Result: %v", err)
		}
		vfb := report.GetComponent("VFREEBUSY")
		free, err := vfb.IsFree(
			time.Date(2026, 4, 10, 11, 0, 0, 0, time.UTC),
			time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC),
		)
		if err != nil || !free {
			t.Errorf("11:00-12:00 should be free, free=%v err=%v", free, err)
		}
	})
}
