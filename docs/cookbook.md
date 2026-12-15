# Cookbook

End-to-end recipes for common iCalendar, vCard, recurrence, scheduling, and Laravel for Go upload/download workflows.

## 1. Validate and repair an uploaded vCard, then upgrade to vCard 4.0

**Goal:** Accept a legacy vCard 2.1 or 3.0 payload, repair missing `FN` or `UID` properties, and normalize it to vCard 4.0 before storage.

**Setup:** Import `github.com/bowerbird-si/laravel-go-vobject`.

```go
func normalizeVCard(raw string) (string, []vobject.ValidationMessage, error) {
	card, err := vobject.ReadVCard(strings.NewReader(raw), vobject.WithForgiving())
	if err != nil {
		return "", nil, err
	}
	warnings := card.Validate(vobject.ValidateRepair)
	v4, err := card.Convert(vobject.VCard40)
	if err != nil {
		return "", warnings, err
	}
	return v4.Serialize(), warnings, nil
}
```

**How it works and pitfalls:** `Validate(vobject.ValidateRepair)` repairs missing `FN` (falling back to `N`, `ORG`, `NICKNAME`, or `EMAIL`), pads `N` and `ADR`, and adds a `UID` before `Convert(vobject.VCard40)` turns binary `PHOTO` values into `data:` URIs and `TYPE=PREF` into `PREF=1`. Check `warnings` for any remaining `vobject.LevelError` entries before saving.

## 2. Expand recurring events in a user's timezone for a month view

**Goal:** Parse a multi-event `.ics` calendar with `RRULE`, `EXDATE`, and `RECURRENCE-ID` overrides, and return concrete UTC occurrences inside a bounded window.

**Setup:** Import `github.com/bowerbird-si/laravel-go-vobject` and `time`.

```go
func expandMonth(rawICS string, year int, month time.Month, tzName string) ([]*vobject.Component, error) {
	loc, err := vobject.GetTimeZone(tzName, nil, true)
	if err != nil {
		return nil, err
	}
	cal, err := vobject.ReadVCalendar(strings.NewReader(rawICS))
	if err != nil {
		return nil, err
	}
	start := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 1, 0)
	expanded, err := cal.Expand(start, end, loc, vobject.WithLimits(vobject.Limits{
		MaxRecurrences: 500,
		MaxExpandRange: 40 * 24 * time.Hour,
	}))
	if err != nil {
		return nil, err
	}
	return expanded.SelectComponents("VEVENT"), nil
}
```

**How it works and pitfalls:** Always set `MaxExpandRange` and `MaxRecurrences` when expanding user-supplied calendars so infinite rules cannot exhaust CPU or memory. `Expand` normalizes timed events to UTC and drops `VTIMEZONE` components.

## 3. Split a multi-contact `.vcf` export and generate a birthday calendar

**Goal:** Stream an address book export containing many vCards without buffering every card into memory at once, and generate a yearly birthday `.ics` feed.

**Setup:** Import `github.com/bowerbird-si/laravel-go-vobject`.

```go
func buildBirthdayFeed(r io.Reader) (*vobject.VCalendar, error) {
	splitter, err := vobject.NewVCardSplitter(r)
	if err != nil {
		return nil, err
	}
	var cards []*vobject.VCard
	for {
		card, err := splitter.Next()
		if err != nil {
			return nil, err
		}
		if card == nil {
			break
		}
		cards = append(cards, card)
	}
	gen := vobject.NewBirthdayCalendarGenerator(cards)
	return gen.Result()
}
```

**How it works and pitfalls:** `VCardSplitter.Next()` returns `(nil, nil)` at clean EOF and returns `ErrParse` if any non-`VCARD` component appears in the stream. Cards without `BDAY` or `FN` are skipped silently by `BirthdayCalendarGenerator`.

## 4. Compute free-busy availability across multiple calendars

**Goal:** Combine busy events and `VAVAILABILITY` working hours into an RFC 5545 `VFREEBUSY` report and check whether a proposed meeting slot is open.

**Setup:** Import `github.com/bowerbird-si/laravel-go-vobject` and `time`.

```go
func isSlotAvailable(cals []*vobject.VCalendar, windowStart, windowEnd, slotStart, slotEnd time.Time) (bool, error) {
	gen, err := vobject.NewFreeBusyGenerator(windowStart, windowEnd, time.UTC)
	if err != nil {
		return false, err
	}
	gen.SetObjects(cals...)
	report, err := gen.Result()
	if err != nil {
		return false, err
	}
	vfb := report.GetComponent("VFREEBUSY")
	if vfb == nil {
		return true, nil
	}
	return vfb.IsFree(slotStart, slotEnd)
}
```

**How it works and pitfalls:** `VEVENT` components with `TRANSP:TRANSPARENT` or `STATUS:CANCELLED` are ignored. `STATUS:TENTATIVE` produces `FBTYPE=BUSY-TENTATIVE`, which `IsFree` still treats as busy.

## 5. Validate an `.ics` upload and serve a sanitized download in Laravel for Go

**Goal:** Validate an uploaded calendar file against the CalDAV profile in a Laravel for Go endpoint and return it as a safe `.ics` attachment with `METHOD:PUBLISH`.

**Setup:** Register `laravelvobject.New()` in `laravel.Options.Packages` and import `github.com/bowerbird-si/laravel-go-vobject/laravelvobject`.

```go
type CalendarUploadForm struct {
	File *web.Upload `json:"file"`
}

func (f *CalendarUploadForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required,
			laravelvobject.ICalendarRule().Profile(vobject.ValidateProfileCalDAV),
		),
	)
}

func handleCalendarUpload(r *web.Request) *web.Response {
	var form CalendarUploadForm
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	rc, err := form.File.Open()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	defer func() { _ = rc.Close() }()

	cal, err := laravelvobject.ReadVCalendar(r, rc)
	if err != nil {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	res, err := laravelvobject.From(r).CalendarDownload(cal, "schedule.ics", laravelvobject.WithMethod("PUBLISH"))
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	return res
}
```

**How it works and pitfalls:** `ICalendarRule()` reads only uploaded file objects (never arbitrary string paths), bounds bytes to `Limits.MaxInputBytes`, and rejects documents with CalDAV errors. `CalendarDownload` sets `X-Content-Type-Options: nosniff` and validates both filename and `METHOD`.
