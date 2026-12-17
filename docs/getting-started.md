# Getting started

Install `laravel-go-vobject`, parse and expand a recurring iCalendar feed with the stdlib-only core package, and optionally wire the Laravel for Go adapter.

## Prerequisites

- Go 1.27 or newer
- For the `laravelvobject` adapter: Laravel for Go (`go.laravel.com` v0.4.0)

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-vobject
```

## Parse and expand a calendar

The root `vobject` package imports only the Go standard library:

```go
package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

func main() {
	ics := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Example//Calendar//EN",
		"BEGIN:VEVENT",
		"UID:standup-001",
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
```

## Register with Laravel for Go

Register `laravelvobject.New(...)` in your application options to bind default limits, timezone, product identifier, and Laravel's testable clock:

```go
app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelvobject.New(func(cfg *laravelvobject.Config) {
			cfg.Timezone = "Europe/Amsterdam"
			cfg.ProductIdentifier = "-//Example App//Calendar//EN"
		}),
	},
})
```

## Next

- [Formats, validation, and conversion](formats-and-validation.md) for JSON/XML conversion, validation, and vCard upgrades.
- [Recurrence and scheduling](recurrence-and-scheduling.md) for `EventIterator`, `FreeBusyGenerator`, and `ITipBroker`.
- [Laravel for Go integration](laravel.md) for upload validation rules and HTTP response helpers.
