# Threat model: laravel-go-vobject

`laravel-go-vobject` parses, validates, repairs, converts, expands, and serializes iCalendar (`.ics`), vCard (`.vcf`), jCal/jCard (JSON), and xCal/xCard (XML) documents. Calendar invites, subscription feeds, and contact uploads come from untrusted external senders and user uploads.

## Assets and trust boundaries

1. **Application CPU and memory** when ingesting untrusted `.ics`, `.vcf`, `.json`, or `.xml` payloads via `Read`, `ReadJSON`, `ReadXML`, `Splitter`, `VCalendar.Expand`, `FreeBusyGenerator`, `ITipBroker`, `ConvertVCard`, or `laravelvobject` upload validation rules.
2. **Document integrity across formats** when translating untrusted JSON, XML, or MIME Dir documents across formats (`ReadJSON` -> `Write` / `WriteXML`, `ReadXML` -> `Write`, `VCard` -> `WriteXML`).
3. **Host filesystem and timezone state** when parsing XML (xCal/xCard), resolving `TZID` parameters, or validating uploaded files.
4. **HTTP responses and client consumers** when serving `.ics` or `.vcf` downloads through `laravelvobject` response helpers (header injection, MIME sniffing, filename traversal).

## Threats and mitigations

### 1. Memory exhaustion and algorithmic blowup (input, folding, QP, JSON, XML, conversion, cloning)
- **Threat:** Huge files, folded-line or quoted-printable continuation bombs, wide shallow JSON arrays, repeated XML namespace/group string expansion, cubic vCard anniversary group probing, or clone amplification in `Expand`, `ICalendarSplitter`, and `ITipBroker`.
- **Mitigation:**
  - **Reader & decoder limits (`Limits`):** `MaxInputBytes` (10 MiB default), `MaxLineBytes` (64 KiB), `MaxUnfoldedPropertyBytes` (2 MiB, including streaming `strings.Builder` accumulation for forgiving quoted-printable continuations), `MaxNestingDepth` (16), `MaxComponents` (10,000), `MaxProperties` (100,000), `MaxParametersPerProperty` (128), `MaxParameterValues` (256), `MaxPropertyParts` (4,096 — checked prior to allocation across MIME Dir, quoted-printable, JSON arrays/subparts/RRULEs, and XML), and `MaxBinaryBytes` (2 MiB — checked on both base64 with exact padding calculation and raw `data:` URIs).
  - **JSON decoder token ceiling:** `ReadJSON` counts tokens during streaming `json.Decoder.Token()` traversal (before constructing huge arrays) in addition to pre-checking `MaxJSONDepth` (32).
  - **XML decoded-byte and namespace-scope ceilings:** `ReadXML` stores xCard `<group>` names separately, emits `xmlns` only when namespace scope changes, and enforces a cumulative decoded-byte budget (`2 * MaxInputBytes`) before fragment rendering.
  - **Linear-time vCard conversion & cached version lookups:** `ConvertVCard` tracks occupied `ITEMn` groups in a map with a monotonic counter and caps emitted properties at `MaxProperties`; `Component.DocumentType()` caches resolved versions (including unknown) and `Get`/`GetProperty`/`GetComponent` do O(1) first-match lookups.
  - **Operation-wide output & clone budgets:** `VCalendar.Expand`, `FreeBusyGenerator`, `ICalendarSplitter.NextWithError`, and `ITipBroker.ParseEvent` enforce cumulative component, property, interval, and estimated cloned-byte budgets across the entire operation. `ICalendarSplitter` releases each yielded calendar from its internal map on `Next`/`NextWithError`.

### 2. XML External Entity (XXE), entity expansion, and ambiguous XML framing
- **Threat:** Crafted xCal/xCard XML containing `<!DOCTYPE ...>`, `<!ENTITY ...>`, multiple roots, unexpected wrapper children, or raw untrusted markup smuggled via a vCard `XML` property.
- **Mitigation:** `ReadXML` uses Go's `encoding/xml` with `Strict = true`, installs no custom entity map, rejects any `xml.Directive` token, rejects multiple top-level roots and non-whitespace outside the root, validates `<vcalendar>`/`<vcard>` wrappers explicitly, and caps total tokens (`MaxXMLTokens` = 250,000) and depth (`MaxXMLDepth` = 32). `WriteXML` parses and re-serializes vCard `XML` properties through `parseSafeXMLTree` and requires a valid foreign namespace before emitting them.
- **Namespace declarations:** the decoder only splits the document; the port keeps the declarations itself. A namespace name is resolved once, at its declaration, and elements and attributes hold the identity of their namespace, never a copy or a comparison of the bytes of its name. At most 256 declarations are in scope at one time (`MaxXMLNamespaceDeclarations`, a fixed bound), a prefix that is not declared is refused, and a closing tag must repeat the name of its opening tag.

### 3. Cross-format document injection
- **Threat:** Crafted JSON or XML property names, group names, parameter names, RRULE keys, or non-text values containing `:`, `;`, `<`, `>`, or CR/LF injecting forged MIME Dir lines or XML elements on re-serialization.
- **Mitigation:** `ReadJSON`, `ReadXML`, and `WriteXML` validate component, property, group, parameter, value-type, and RRULE token names against `[A-Za-z0-9-]+` (bounded to 256 bytes); `ReadJSON` rejects CR/LF in non-text values and checks `PERIOD` tuple arity; `Serialize` strips CR/LF from non-text values and escapes CR/LF in parameter values and vCard 2.1 text.

### 4. Recurrence expansion CPU / infinite-loop DoS and overflow
- **Threat:** Stationary frequencies (`SECONDLY`/`MINUTELY`), unbounded `RRULE`s, duplicate `BY*` Cartesian blowup, exclusion-loop spinning, integer overflow in `INTERVAL` or `DURATION`, or multi-series amplification in `Expand` / `FreeBusyGenerator`.
- **Mitigation:**
  - `RRuleIterator` implements bounded `SECONDLY` and `MINUTELY` advancement, enforces strict monotonic progress on every `Next()` call, validates and deduplicates every `BY*` clause against its legal domain, avoids Cartesian slice allocation in `BYWEEKNO`/`BYYEARDAY`, and caps `INTERVAL` and `ParseDuration` against `int`/`time.Duration` overflow.
  - `MaxRecurrences` (default 3,500) and `MaxRecurrenceScanSteps` (default 100,000) bound per-iterator and operation-wide scans across `Next()`, `FastForward()`, `EventIterator` exclusion loops, `VCalendar.Expand`, and `FreeBusyGenerator`.
  - `DateUpperLimit` (9999-12-31T23:59:59Z) caps future date advancement.
  - `MaxExpandRange` (default `0`, uncapped) lets applications enforce a hard maximum duration between `start` and `end` in `Expand` and `FreeBusyGenerator`; calendars inherit their configured `Limits` into `Expand` unless explicitly overridden with `WithLimits`.

### 5. Timezone path traversal and host-local leakage
- **Threat:** Malicious `TZID` values such as `../../etc/passwd`, `Local`, `localtime`, or `posixrules` passed to `time.LoadLocation`.
- **Mitigation:** `loadSafeLocation` allows only `[A-Za-z0-9/_+-]`, rejects leading `/`, `..`, `posix/`, `right/`, and host-local aliases (`Local`, `localtime`, `posixrules`, case-insensitively) before calling `time.LoadLocation`. `X-LIC-LOCATION` recursion drops the calendar argument and enforces a depth limit.

### 6. HTTP header injection, MIME confusion, and upload validation bypasses in Laravel adapter
- **Threat:** Untrusted filenames or `METHOD` values injecting headers; browsers sniffing `.ics`/`.vcf` as HTML; truncated or concatenated multi-document uploads passing prefix-only validation; understated `File.Size()` bypassing `MaxInputBytes`; or repair mode approving broken uploads whose raw bytes are stored untouched.
- **Mitigation:**
  - `laravelvobject` upload rules read strictly from `validation.File` / `*web.Upload` (never opening arbitrary string paths), check `File.Size()` early, parse with `OptionStrictSingle` (requiring an explicit closing `END:` line, consuming the full stream up to `MaxInputBytes+1`, and rejecting trailing non-whitespace data), and strip `ValidateRepair` so invalid uploads are rejected rather than silently repaired in memory.
  - Response helpers validate filenames (rejecting control characters, `/`, `\`, `"`, `.`, `..`, invalid UTF-8), encode RFC 5987 `filename*`, validate explicit or derived `METHOD` tokens against `[A-Z0-9-]`, reject duplicate/conflicting `METHOD` properties, and set `X-Content-Type-Options: nosniff`.

## Residual risks for applications

- **iTIP sender authentication and single-UID routing:** `ITipBroker.ProcessMessage` expects the caller to authenticate the scheduling sender and pass the single-UID calendar resource matching `msg.UID`.
- **Untrusted URIs (`URL`, `ATTACH`, `PHOTO`, `TZURL`, `CALURI`):** This package parses and stores URIs without fetching them. Applications that fetch remote calendar resources must enforce their own URL scheme allowlists and SSRF protections.
- **Upload buffering limits:** Configure HTTP server/multipart body limits alongside `Limits.MaxInputBytes` to bound request buffering before validation runs.

## Fuzzing

Fuzz targets in `fuzz_test.go` cover `FuzzReadMimeDir` (MIME Dir, `OptionStrictSingle`, forgiving mode, conversion, expansion, free-busy, vCard splitter, JSON/XML serialization), `FuzzReadJSON` (jCal/jCard + cross-format MIME/XML round-trip), `FuzzReadXML` (xCal/xCard + directive rejection invariant), `FuzzDateTimeParser`, and `FuzzRRuleIterator` (strict monotonic progress + `FastForward`), with seed corpora committed under `testdata/fuzz/`.
