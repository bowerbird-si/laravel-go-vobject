# Recurrence and scheduling

Expand recurring iCalendar events, resolve Windows and Exchange timezones, build free-busy reports, split multi-object streams, generate birthday calendars, and process iTIP scheduling messages.

## Date/time parsing and timezone resolution

`ParseDateTime`, `ParseDate`, `ParseDuration`, `ParseDurationAsString`, `ParseICalDateOrDuration`, `ParseVCardDateTime`, `ParseVCardTime`, and `ParseVCardDateAndOrTime` implement `sabre/vobject`'s date and duration parsers.

`GetTimeZone(tzid, cal, failIfUncertain)` resolves timezone identifiers in order:

1. IANA timezone identifiers, `GMT±HHMM` fixed offsets, and legacy PHP BC timezone names.
2. CLDR Windows timezone names, Lotus/Domino names, Exchange names, and Microsoft `(UTC±HH:MM) ...` prefixed names.
3. Matching `VTIMEZONE` components in `cal` via `X-LIC-LOCATION` (stripping `SystemV/`) and `X-MICROSOFT-CDO-TZID` (including the Sarajevo special case for ID `2`).

When `failIfUncertain` is `false`, unrecognized timezones fall back to UTC (or the calendar's configured default location). When `true`, `ErrInvalidArgument` is returned.

## Recurrence expansion

- `NewRRuleIterator(rrule, startDate, opts...)` iterates RFC 5545 recurrence rules with `sabre/vobject`'s exact rules (`FREQ`, `INTERVAL`, `COUNT`, `UNTIL`, `BYDAY`, `BYHOUR`, `BYMONTH`, `BYMONTHDAY`, `BYYEARDAY`, `BYWEEKNO`, `BYSETPOS`, `WKST`, DST wall-clock preservation, `FastForward`, `IsInfinite`).
- `NewRDateIterator(dates, startDate)` iterates explicit `RDATE` occurrences.
- `NewEventIterator(cal, uid, loc, opts...)` combines master `VEVENT`, `RRULE`/`RDATE`, `EXDATE`, and `RECURRENCE-ID` override components while enforcing `Limits.MaxRecurrences` (default `3500`).
- `cal.Expand(start, end, loc, opts...)` expands all `VEVENT`s overlapping `[start, end)`, normalizes timestamps with time to UTC, and strips `VTIMEZONE` and recurrence properties.

## Component time-range queries

Call `comp.IsInTimeRange(start, end)` on `VEVENT`, `VTODO`, `VJOURNAL`, `VALARM`, or `VAVAILABILITY` components, `comp.IsFree(start, end)` on `VFREEBUSY`, `comp.EffectiveTriggerTime()` on `VALARM`, and `comp.EffectiveStartEnd()` on `VAVAILABILITY` and `AVAILABLE`.

## Free-busy generation

`FreeBusyGenerator` aggregates `VEVENT` (`TRANSP`, `STATUS`, `RRULE`), `VFREEBUSY`, and `VAVAILABILITY`/`AVAILABLE` priorities into a `VCALENDAR` containing a `VFREEBUSY` component:

```go
gen, err := vobject.NewFreeBusyGenerator(start, end, time.UTC)
if err != nil {
	return err
}
gen.SetObjects(cal)
report, err := gen.Result()
```

## Splitters and birthday calendars

- `NewICalendarSplitter(r, opts...)` splits a multi-event `VCALENDAR` into one `VCALENDAR` per `UID` (grouping master + `RECURRENCE-ID` overrides) and attaches all `VTIMEZONE` components to every yielded calendar.
- `NewVCardSplitter(r, opts...)` streams concatenated `VCARD` documents one at a time without loading the full stream into memory.
- `NewBirthdayCalendarGenerator(cards, opts...)` converts vCards with `BDAY` and `FN` into yearly recurring all-day `VEVENT`s with `X-SABRE-BDAY` metadata.

## iTIP scheduling broker

`NewITipBroker(opts...)` implements RFC 5546 / RFC 6638 scheduling workflows:

- `broker.ParseEvent(newCal, userHrefs, oldCal)` compares old and new calendars and produces outgoing `ITipMessage` values (`REQUEST`, `CANCEL`, or `REPLY`) with `SignificantChange` detection and `SCHEDULE-AGENT=CLIENT` handling.
- `broker.ProcessMessage(msg, existing)` applies incoming `REQUEST`, `CANCEL`, or `REPLY` messages to an existing calendar, updating attendee `PARTSTAT` and materializing recurrence override replies.
