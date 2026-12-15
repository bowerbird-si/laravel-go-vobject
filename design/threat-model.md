# Threat model: laravel-go-vobject

`laravel-go-vobject` parses, validates, repairs, converts, expands, and serializes iCalendar (`.ics`), vCard (`.vcf`), jCal/jCard (JSON), and xCal/xCard (XML) documents. Calendar invites, subscription feeds, and contact uploads come from untrusted external senders and user uploads.

## Assets and trust boundaries

1. **Application CPU and memory** when ingesting untrusted `.ics`, `.vcf`, `.json`, or `.xml` payloads via `Read`, `ReadJSON`, `ReadXML`, `Splitter`, `VCalendar.Expand`, `FreeBusyGenerator`, `ITipBroker`, or `laravelvobject` upload validation rules.
2. **Host filesystem and network** when parsing XML (xCal/xCard), resolving `TZID` parameters, or validating uploaded files.
3. **HTTP responses and client consumers** when serving `.ics` or `.vcf` downloads through `laravelvobject` response helpers (header injection, MIME sniffing, filename traversal).

## Threats and mitigations

### 1. Memory exhaustion (input bombs, folded-line bombs, base64 bombs)
- **Threat:** Huge files, million-line folded properties (`PHOTO` or crafted continuations), or huge base64 `data:` URIs exhausting RAM.
- **Mitigation:** `Limits` enforces `MaxInputBytes` (10 MiB default), `MaxLineBytes` (64 KiB), `MaxUnfoldedPropertyBytes` (2 MiB), `MaxComponents` (10,000), `MaxProperties` (100,000), `MaxParametersPerProperty` (128), `MaxParameterValues` (256), `MaxPropertyParts` (4,096), and `MaxBinaryBytes` (2 MiB) across MIME Dir, JSON, XML, and `VCardConverter`.

### 2. Stack overflow and deeply nested input
- **Threat:** Deeply nested `BEGIN:` components, deeply nested JSON arrays (`[[[[...`), or deeply nested XML elements.
- **Mitigation:** `MaxNestingDepth` (16), `MaxJSONDepth` (32, checked before `json.Unmarshal`), and `MaxXMLDepth` (32) reject overly deep payloads with `ErrLimitExceeded`.

### 3. XML External Entity (XXE) and entity expansion (Billion Laughs)
- **Threat:** Crafted xCal/xCard XML containing `<!DOCTYPE ...>`, `<!ENTITY ...>`, or external entity references.
- **Mitigation:** `ReadXML` uses Go's `encoding/xml` with `Strict = true`, never registers custom or external entities, explicitly rejects any `xml.Directive` token (`<!DOCTYPE`, `<!ENTITY`), and caps total XML tokens with `MaxXMLTokens` (250,000).

### 4. Recurrence expansion CPU / infinite-loop DoS
- **Threat:** Unbounded `RRULE`s (no `COUNT`/`UNTIL`), very wide `Expand`/`FreeBusyGenerator` time windows, or unsatisfiable `BY*` combinations (e.g., `FREQ=DAILY;BYHOUR=99` or `FREQ=YEARLY;BYYEARDAY=366;BYDAY=SU`) causing infinite loops or runaway occurrence generation.
- **Mitigation:**
  - `MaxRecurrences` (default 3,500, matching `sabre/vobject`) caps yielded occurrences and returns `ErrMaxInstancesExceeded`.
  - `MaxRecurrenceScanSteps` (default 100,000) bounds internal candidate search iterations in every `RRuleIterator` advancement loop, aborting with `ErrLimitExceeded`.
  - `DateUpperLimit` (9999-12-31T23:59:59Z) caps future date advancement.
  - `MaxExpandRange` allows applications to bound the window passed to `VCalendar.Expand` and `FreeBusyGenerator`.

### 5. Timezone path traversal and host-local leakage
- **Threat:** Malicious `TZID` values such as `../../etc/passwd` or `Local` passed to `time.LoadLocation`.
- **Mitigation:** `loadSafeLocation` allows only `[A-Za-z0-9/_+-]`, rejects `"Local"`, leading `/`, and `..` before calling `time.LoadLocation`.

### 6. HTTP header injection and MIME confusion in Laravel adapter
- **Threat:** Untrusted filenames or `METHOD` parameters containing CR/LF, quotes, or path separators injected into `Content-Type` or `Content-Disposition`; browsers sniffing `.ics`/`.vcf` as HTML.
- **Mitigation:** `laravelvobject` validates filenames (rejecting control characters, `/`, `\`, `"`, `.`, `..`, invalid UTF-8), encodes RFC 5987 `filename*` when needed, validates `METHOD` against `[A-Z0-9-]`, and sets `X-Content-Type-Options: nosniff`.

### 7. Uploaded file validation symlink/FIFO and non-file inputs
- **Threat:** Non-file form values (e.g., string file paths) causing arbitrary file reads, or unbounded reads of uploaded streams.
- **Mitigation:** `laravelvobject` validation rules read strictly from `validation.File` / `*web.Upload` (or bounded string payloads when explicitly using string rules), never open arbitrary string paths on disk, enforce `MaxInputBytes` via `io.LimitReader`, and return generic validation failure messages without leaking internal errors.

## Residual risks for applications

- **Raw XML fragments in xCard:** xCard foreign-namespace elements stored in the `XML` property are emitted verbatim during `WriteXML`; applications rendering xCard XML inside HTML must apply appropriate HTML escaping or CSP.
- **Untrusted URIs (`URL`, `ATTACH`, `PHOTO`, `TZURL`, `CALURI`):** This package parses and stores URIs without fetching them. Applications that fetch remote calendar resources must enforce their own URL scheme allowlists and SSRF protections.
- **Upload size limits:** Configure HTTP server/form body limits alongside `Limits.MaxInputBytes` to bound multipart upload buffering.

## Fuzzing

Fuzz targets in `fuzz_test.go` cover `FuzzReadMimeDir`, `FuzzReadJSON`, `FuzzReadXML`, `FuzzDateTimeParser`, and `FuzzRRuleIterator`, with seed corpora committed under `testdata/fuzz/`.
