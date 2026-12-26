# Troubleshooting

Diagnose common parsing, validation, timezone, recurrence, and Laravel adapter errors with exact sentinel errors and fixes.

## Sentinel error reference

| Sentinel error | Meaning |
| --- | --- |
| `vobject.ErrParse` | Malformed MIME Dir, JSON, or XML syntax, or disallowed XML directive |
| `vobject.ErrEOF` | Unexpected end of input (wraps `ErrParse`) |
| `vobject.ErrInvalidData` | Invalid date, duration, RRULE clause, or missing required property (`DTSTART`/`UID`) |
| `vobject.ErrInvalidArgument` | Invalid caller argument (e.g., unsupported vCard target version, invalid TZID in strict mode, unsafe filename) |
| `vobject.ErrLimitExceeded` | Input exceeded a configured `Limits` ceiling |
| `vobject.ErrMaxInstancesExceeded` | Recurrence expansion exceeded `Limits.MaxRecurrences` (wraps `ErrLimitExceeded`) |
| `vobject.ErrNoInstances` | Recurring event yields zero instances (e.g., all instances excluded by `EXDATE`) |
| `vobject.ErrUnsupportedCharset` | Unsupported `CHARSET` parameter or parser charset (wraps `ErrParse`) |
| `vobject.ErrUnsupportedXML` | XML root namespace/element is neither xCal nor xCard (wraps `ErrParse`) |
| `vobject.ErrITip` | Invalid calendar structure during iTIP processing |
| `vobject.ErrSameOrganizer` | Multiple `VEVENT`s in one calendar have conflicting `ORGANIZER` values (wraps `ErrITip`) |

## Common symptoms and fixes

### Parse fails on non-standard property names (`X_CUSTOM` or `/`)

- **Cause:** Strict RFC 5545 parsing accepts only `A-Z`, `0-9`, `-`, and `.` in property names.
- **Fix:** Pass `vobject.WithForgiving()` to `Read` / `ReadString`, or enable `.Forgiving()` on `laravelvobject` validation rules. Pass `vobject.WithIgnoreInvalidLines()` to skip corrupted lines altogether.

### `ErrLimitExceeded` on large photo vCards or big calendars

- **Cause:** Default `Limits` cap single unfolded properties at 2 MiB (`MaxUnfoldedPropertyBytes`) and total input at 10 MiB (`MaxInputBytes`).
- **Fix:** Pass `vobject.WithLimits(...)` with a higher bound for trusted sources, or keep the defaults for public uploads.

### `ErrMaxInstancesExceeded` during `Expand` or `FreeBusyGenerator`

- **Cause:** An event expanded past `Limits.MaxRecurrences` (default `3500`), often because an infinite `RRULE` starts decades before the target window.
- **Fix:** Narrow the `[start, end)` window or raise `Limits.MaxRecurrences` for trusted calendars. For untrusted calendars, treat `ErrMaxInstancesExceeded` as a validation error.

### `ReadXML` rejects a document with `XML directives (DOCTYPE/ENTITY) are not allowed`

- **Cause:** The XML payload contains a `<!DOCTYPE` or `<!ENTITY` declaration.
- **Fix:** Strip DTD declarations before parsing. `ReadXML` intentionally refuses DTDs to block XXE and entity-expansion attacks.

### `ReadXML` rejects a document with `namespace prefix that is not declared`

- **Cause:** An element or an attribute uses a prefix that no `xmlns` declaration binds on its own element or on one around it. `ReadXML` also refuses a prefix declared with an empty namespace name, a declaration that XML forbids (such as `xml` bound to another namespace), and a closing tag that differs from its opening tag. PHP's parser refuses these documents too. `ReadXML` refuses more than 256 namespace declarations in scope at once as well (`MaxXMLNamespaceDeclarations`, a fixed bound that is not a field of `Limits`); PHP's parser reads those documents.
- **Fix:** Declare every prefix the document uses, and declare namespaces on the outer elements instead of again on each element inside. A namespace name may be written with character references: `icalendar&#45;2.0` is the namespace of xCal.

### `GetTimeZone` falls back to UTC unexpectedly

- **Cause:** The `TZID` was not found in IANA, CLDR Windows, Lotus, Exchange, or a matching `VTIMEZONE` component in the supplied calendar, and `failIfUncertain` was `false`.
- **Fix:** Pass the enclosing `*vobject.Component` (`cal.Component`) as the second argument so `X-LIC-LOCATION` and `X-MICROSOFT-CDO-TZID` can be inspected, or pass `failIfUncertain = true` to detect unknown timezones explicitly.

### `laravelvobject.From(ctx)` panics in tests

- **Cause:** `laravelvobject.New()` (or `&laravelvobject.Package{}`) was not registered in `laravel.Options.Packages`.
- **Fix:** Register `laravelvobject.New()` in `laraveltest.New(t, laravel.Options{Packages: ...})`, or use `.WithLimits(...)` on standalone validation rules when testing outside a Laravel app.
