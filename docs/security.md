# Security

Trust boundaries, default resource limits, XML and upload hardening, and application responsibilities when handling untrusted calendar and contact files.

See [SECURITY.md](../SECURITY.md) for reporting vulnerabilities and [design/threat-model.md](../design/threat-model.md) for the full threat model.

## What the package enforces

### Bounded parsing and expansion (`Limits`)

Every parser (`Read`, `ReadJSON`, `ReadXML`, `Splitter`), converter (`ConvertVCard`), and expander (`RRuleIterator`, `EventIterator`, `VCalendar.Expand`, `FreeBusyGenerator`) enforces `vobject.Limits`:

| Limit | Default | Protects against |
| --- | --- | --- |
| `MaxInputBytes` | `10 MiB` | Oversized file / stream exhaustion |
| `MaxLineBytes` | `64 KiB` | Unbounded single-line buffering |
| `MaxUnfoldedPropertyBytes` | `2 MiB` | Folded-line memory bombs |
| `MaxNestingDepth` | `16` | Deeply nested `BEGIN:` components |
| `MaxComponents` | `10,000` | Component flood DoS |
| `MaxProperties` | `100,000` | Property flood DoS |
| `MaxParametersPerProperty` | `128` | Parameter map explosion |
| `MaxParameterValues` | `256` | Multi-value parameter amplification |
| `MaxPropertyParts` | `4,096` | Oversized comma/semicolon value lists |
| `MaxBinaryBytes` | `2 MiB` | Base64 binary / `data:` URI bombs |
| `MaxJSONDepth` | `32` | Deeply nested JSON arrays before `json.Unmarshal` |
| `MaxXMLDepth` / `MaxXMLTokens` | `32` / `250,000` | Deep XML nesting and token floods |
| `MaxRecurrences` | `3,500` | Runaway recurrence instance generation |
| `MaxRecurrenceScanSteps` | `100,000` | Unsatisfiable `RRULE` infinite loops |
| `MaxExpandRange` | `0` (unset) | Optional cap on `[start, end)` window duration |

### XML hardening (xCal / xCard)

`ReadXML` uses Go's `encoding/xml` in strict mode with no custom entity map (disabling external entity loading and custom entity expansion) and explicitly rejects any `<!DOCTYPE` or `<!ENTITY` directive with `ErrParse`.

- A namespace name is resolved once, at its declaration, after its character references are decoded; an element or an attribute refers to that declaration and never reads the name again.
- At most `MaxXMLNamespaceDeclarations` (256) namespace declarations are in scope at one time. A document with more is refused with `ErrLimitExceeded`. The bound is fixed: it is not a field of `Limits`.
- An element or an attribute whose namespace prefix is not declared, a prefix declared with an empty namespace name, and a declaration that XML forbids (`xml` bound to another namespace, `xmlns` bound, or a prefix or the default namespace bound to the namespace of `xml` or `xmlns`) are refused with `ErrParse`, as PHP's parser refuses them.
- A closing tag repeats the name of its opening tag as it is written; a document whose closing tag differs is refused with `ErrParse`.

### Timezone identifier validation

`GetTimeZone` validates candidate IANA names before calling `time.LoadLocation`, rejecting `"Local"`, leading `/`, `..`, and non-IANA bytes so untrusted `TZID` parameters cannot probe host paths or leak host-local timezone state.

### Laravel upload and response hardening

- File validation rules (`ICalendarRule`, `VCardRule`, `VObjectRule`) inspect only `validation.File` / `*web.Upload` values; raw string paths always fail validation without touching disk.
- Response helpers (`CalendarResponse`, `CalendarDownload`, `VCardResponse`, `VCardDownload`, `JSONResponse`, `XMLResponse`) set `X-Content-Type-Options: nosniff`, validate `METHOD` against `[A-Z0-9-]`, reject control characters and path separators in filenames, and encode non-ASCII filenames per RFC 5987.

## What your application must still do

- **Bound HTTP request body size** at the web server / middleware layer alongside `Limits.MaxInputBytes`.
- **Escape xCard `XML` fragments** or enforce strict CSP before embedding raw xCard XML into HTML pages.
- **Validate remote URIs before fetching:** `vobject` parses `URL`, `ATTACH`, `PHOTO`, `TZURL`, and `CALURI` values without making network requests. Apply scheme and SSRF allowlists if your app fetches them.
- **Set `Limits.MaxExpandRange`** when calendar range endpoints come from user query parameters.

## Fuzzing

All five parsers (`FuzzReadMimeDir`, `FuzzReadJSON`, `FuzzReadXML`, `FuzzDateTimeParser`, and `FuzzRRuleIterator`) have Go fuzz targets in `fuzz_test.go` with committed seed corpora under `testdata/fuzz/`.
