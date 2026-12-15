# Laravel for Go integration

Install `laravelvobject.Package` to register a configured `Service`, validate uploaded `.ics` and `.vcf` files in form requests, and return safe iCalendar, vCard, jCal/jCard, and xCal/xCard HTTP responses.

## Registration and configuration

Register `laravelvobject.New(...)` in `laravel.Options.Packages`:

```go
app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelvobject.New(func(cfg *laravelvobject.Config) {
			cfg.Timezone = "Europe/Amsterdam"
			cfg.ProductIdentifier = "-//Example App//Calendar//EN"
			cfg.DefaultMethod = "PUBLISH"
			cfg.Limits.MaxInputBytes = 2 << 20
		}),
	},
})
```

| Config field | Default | Purpose |
| --- | --- | --- |
| `Timezone` | `"UTC"` | Default IANA timezone for floating dates and `Expand`/`FreeBusy` |
| `Limits` | `vobject.DefaultLimits()` | Input, nesting, component, property, and recurrence bounds |
| `ParseOptions` | `0` | Default MIME Dir parser flags (`OptionForgiving`, `OptionIgnoreInvalidLines`) |
| `ProductIdentifier` | `""` | Overrides `vobject.DefaultProdID` on generated calendars and vCards |
| `DefaultMethod` | `""` | Default RFC 5546 `METHOD` header/property for `CalendarResponse` |
| `CalendarMessage` | `":attribute must be a valid iCalendar file."` | Default error message for `ICalendarRule` |
| `VCardMessage` | `":attribute must be a valid vCard file."` | Default error message for `VCardRule` |
| `VObjectMessage` | `":attribute must be a valid iCalendar or vCard file."` | Default error message for `VObjectRule` |

`Package.Register` validates `Timezone`, `Limits`, `DefaultMethod`, and `ProductIdentifier` at boot time so invalid configuration fails fast.

## Service and testable clock

Resolve the service from a request or app context with `laravelvobject.From(ctx)`:

- `svc.Read(ctx, r)` / `svc.ReadVCalendar(ctx, r)` / `svc.ReadVCard(ctx, r)` / `svc.ReadJSON(ctx, r)` / `svc.ReadXML(ctx, r)`
- `svc.NewVCalendar(ctx)` / `svc.NewVCard(ctx)` (automatically uses Laravel's testable `date.Now(ctx)` clock for `DTSTAMP`)
- `svc.Expand(ctx, cal, start, end)` / `svc.FreeBusy(ctx, start, end, cals...)`

## Upload and string validation rules

Attach file rules to `*web.Upload` or `validation.File` fields (or slices of them):

```go
type ImportForm struct {
	Calendar *web.Upload `json:"calendar"`
	Contact  *web.Upload `json:"contact"`
}

func (f *ImportForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Calendar, rule.Required,
			laravelvobject.ICalendarRule().Profile(vobject.ValidateProfileCalDAV),
		),
		rule.Field(&f.Contact,
			laravelvobject.VCardRule().
				Profile(vobject.ValidateProfileCardDAV).
				VCardVersions(vobject.VCard30, vobject.VCard40),
		),
	)
}
```

Available rules and modifiers:

- `ICalendarRule()`, `VCardRule()`, `VObjectRule()` for uploaded files (raw strings or paths always fail validation without touching disk)
- `ICalendarStringRule()`, `VCardStringRule()` for inline text fields
- `.Strict()`, `.Profile(vobject.ValidateOption)`, `.Forgiving()`, `.VCardVersions(...)`, `.Message(...)`, `.WithLimits(...)`

## HTTP response helpers

Return iCalendar, vCard, jCal/jCard, or xCal/xCard documents directly from route handlers:

- `CalendarResponse(cal, opts...)` / `CalendarDownload(cal, "invite.ics", opts...)` (`text/calendar; charset=utf-8`)
- `VCardResponse(card, opts...)` / `VCardDownload(card, "contact.vcf", opts...)` (`text/vcard; charset=utf-8`)
- `JSONResponse(doc, opts...)` (`application/calendar+json` or `application/vcard+json`)
- `XMLResponse(doc, opts...)` (`application/calendar+xml` or `application/vcard+xml`)
- Options: `WithMethod("REQUEST")`, `WithFilename(...)`, `WithInlineDisposition(...)`

Every response sets `X-Content-Type-Options: nosniff`, rejects unsafe filenames or conflicting `METHOD` properties with `vobject.ErrInvalidArgument`, and encodes non-ASCII filenames using RFC 5987 `filename*=UTF-8''...`.
