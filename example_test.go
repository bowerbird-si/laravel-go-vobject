package vobject_test

import (
	"fmt"
	"strings"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Example//Calendar//EN",
		"BEGIN:VEVENT",
		"UID:standup@example.test",
		"DTSTAMP:20260101T080000Z",
		"DTSTART:20260105T090000Z",
		"DTEND:20260105T093000Z",
		"RRULE:FREQ=DAILY;COUNT=3",
		"SUMMARY:Morning Standup",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n") + "\r\n"

	cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
	if err != nil {
		panic(err)
	}

	expanded, err := cal.Expand(
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
		time.UTC,
	)
	if err != nil {
		panic(err)
	}

	fmt.Println(len(expanded.SelectComponents("VEVENT")))
	// Output: 3
}
