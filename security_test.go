package vobject_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func TestSecurityLimitsMimeDir(t *testing.T) {
	t.Run("max input bytes", func(t *testing.T) {
		big := "BEGIN:VCALENDAR\r\nSUMMARY:" + strings.Repeat("A", 200) + "\r\nEND:VCALENDAR\r\n"
		_, err := vobject.ReadString(big, vobject.WithLimits(vobject.Limits{MaxInputBytes: 100}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("max line bytes", func(t *testing.T) {
		longLine := "BEGIN:VCALENDAR\r\nSUMMARY:" + strings.Repeat("B", 200) + "\r\nEND:VCALENDAR\r\n"
		_, err := vobject.ReadString(longLine, vobject.WithLimits(vobject.Limits{MaxLineBytes: 80}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("max unfolded property bytes", func(t *testing.T) {
		folded := "BEGIN:VCALENDAR\r\nSUMMARY:start\r\n" + strings.Repeat(" "+strings.Repeat("C", 40)+"\r\n", 10) + "END:VCALENDAR\r\n"
		_, err := vobject.ReadString(folded, vobject.WithLimits(vobject.Limits{MaxUnfoldedPropertyBytes: 120}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("max nesting depth", func(t *testing.T) {
		nested := "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nBEGIN:VALARM\r\nBEGIN:X-DEEP\r\nEND:X-DEEP\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		_, err := vobject.ReadString(nested, vobject.WithLimits(vobject.Limits{MaxNestingDepth: 2}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("max properties", func(t *testing.T) {
		ics := "BEGIN:VCALENDAR\r\n" + strings.Repeat("X-A:1\r\n", 15) + "END:VCALENDAR\r\n"
		_, err := vobject.ReadString(ics, vobject.WithLimits(vobject.Limits{MaxProperties: 10}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("max parameters per property", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("BEGIN:VCALENDAR\r\nSUMMARY")
		for i := 0; i < 10; i++ {
			b.WriteString(";X-P" + string(rune('A'+i)) + "=1")
		}
		b.WriteString(":hello\r\nEND:VCALENDAR\r\n")
		_, err := vobject.ReadString(b.String(), vobject.WithLimits(vobject.Limits{MaxParametersPerProperty: 5}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("max parameter values", func(t *testing.T) {
		ics := "BEGIN:VCALENDAR\r\nSUMMARY;X-LIST=1,2,3,4,5,6:hi\r\nEND:VCALENDAR\r\n"
		_, err := vobject.ReadString(ics, vobject.WithLimits(vobject.Limits{MaxParameterValues: 3}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})
}

func TestSecurityLimitsJSONXMLAndRecurrence(t *testing.T) {
	t.Run("max JSON depth", func(t *testing.T) {
		deep := strings.Repeat("[", 40) + strings.Repeat("]", 40)
		_, err := vobject.ReadJSONString(deep, vobject.WithLimits(vobject.Limits{MaxJSONDepth: 16}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("max XML depth", func(t *testing.T) {
		deepXML := `<icalendar xmlns="urn:ietf:params:xml:ns:icalendar-2.0">` +
			strings.Repeat("<a>", 25) + strings.Repeat("</a>", 25) + `</icalendar>`
		_, err := vobject.ReadXMLString(deepXML, vobject.WithLimits(vobject.Limits{MaxXMLDepth: 10}))
		if !errors.Is(err, vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("max recurrence instances", func(t *testing.T) {
		ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:inf@example.test\r\nDTSTART:20260101T000000Z\r\nDTEND:20260101T010000Z\r\nRRULE:FREQ=DAILY\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		_, err = cal.Expand(
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
			time.UTC,
			vobject.WithLimits(vobject.Limits{MaxRecurrences: 50}),
		)
		if !errors.Is(err, vobject.ErrMaxInstancesExceeded) {
			t.Fatalf("expected ErrMaxInstancesExceeded, got %v", err)
		}
	})

	t.Run("unsatisfiable RRULE bounded by MaxRecurrenceScanSteps", func(t *testing.T) {
		// Feb 30 never exists: must terminate via MaxRecurrenceScanSteps rather than hanging.
		it, err := vobject.NewRRuleIterator(
			"FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30",
			time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			vobject.WithLimits(vobject.Limits{MaxRecurrenceScanSteps: 500}),
		)
		if err != nil {
			t.Fatalf("NewRRuleIterator: %v", err)
		}
		it.Next()
		if !errors.Is(it.Err(), vobject.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded on unsatisfiable RRULE, got %v", it.Err())
		}
	})

	t.Run("path traversal TZID rejected", func(t *testing.T) {
		if _, err := vobject.GetTimeZone("../../etc/passwd", nil, true); !errors.Is(err, vobject.ErrInvalidArgument) {
			t.Fatalf("expected ErrInvalidArgument for traversal TZID, got %v", err)
		}
		if _, err := vobject.GetTimeZone("Local", nil, true); !errors.Is(err, vobject.ErrInvalidArgument) {
			t.Fatalf("expected ErrInvalidArgument for Local TZID, got %v", err)
		}
	})

	t.Run("negative limits rejected", func(t *testing.T) {
		if err := (vobject.Limits{MaxInputBytes: -1}).Validate(); !errors.Is(err, vobject.ErrInvalidArgument) {
			t.Fatalf("expected ErrInvalidArgument, got %v", err)
		}
	})
}
