# laravel-go-vobject

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-vobject/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-vobject/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-vobject) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-vobject/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20100%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND BSD-3-Clause AND Unicode-DFS-2016](https://img.shields.io/badge/licence-MIT%20AND%20BSD--3--Clause%20AND%20Unicode--DFS--2016-blue?style=flat)](#status-and-licence)
<!-- /kit:badges -->

Go port of [`sabre/vobject`](https://github.com/sabre-io/vobject): parse, validate, repair, convert, and serialize iCalendar, vCard, jCal, jCard, xCal, and xCard documents.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** in development, not released yet.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-vobject
```

```go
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

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [sabre/vobject](https://github.com/sabre-io/vobject) 5.0.0 (commit `2533eb0d67b2`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 33 | 29 | 4 | 0 | 100 | 2026-12-15 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-vobject/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- **No CLI binary (`cli.vobject`):** Ships Go library packages (`vobject` and `laravelvobject`) rather than a `vobject` CLI executable; all validate, repair, convert, and format operations are exposed through the library API.
- **No PHPUnit trait (`testing.phpunit_assertions`):** `PHPUnitAssertions` is PHPUnit-specific; Go tests compare serialized output or parsed structures using standard `testing` assertions.
- **Typed methods instead of PHP magic access (`node.php_magic_access`):** `__get`/`__set`/`__isset`/`__unset`, `ArrayAccess`, `ElementList`, and manual `Node::destroy()` are replaced by explicit typed methods (`Get`, `GetProperty`, `Select`, `SetProperty`, `Remove`, `Param`, `SetParam`) and Go garbage collection.
- **Per-call `Limits` instead of mutable global `Settings` (`settings.global_state`):** Static globals (`Settings::$minDate`, `$maxDate`, `$maxRecurrences`, and global `TimeZoneUtil` registration) are replaced by immutable `DefaultMinDate()`/`DefaultMaxDate()` helpers and explicit per-call `Option` values so concurrent callers remain isolated.
- **Hardened parsing and strict XML/cross-format safety:** Parsers and recurrence iterators enforce `DefaultLimits()` (including operation-wide expansion, free-busy, splitter, and iTIP budgets); `ReadXML` rejects `<!DOCTYPE`/`<!ENTITY` directives and ambiguous roots; `WriteXML` validates foreign `XML` fragments; `ReadJSON` validates token names and rejects CR/LF in non-text values; and `laravelvobject` upload rules enforce `OptionStrictSingle`.
- **Stricter date, recurrence, and free-busy edge cases:** `ParseDate`/`ParseDateTime` reject non-calendar dates such as day `0`, month `0`, or `24:00:00` instead of silently rolling them over; `RRuleIterator` advances `SECONDLY` and `MINUTELY` monotonically under `MaxRecurrenceScanSteps` rather than stalling on the start timestamp; and `FreeBusyGenerator` honors `RDATE`-only events and per-override `TRANSP`/`STATUS` properties.

## Installation and configuration

See the [guide](https://github.com/bowerbird-si/laravel-go-vobject/blob/main/docs/index.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-vobject` | `go.laravel.com` v0.3.0 | v0.3.0 | v0.3.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
48 tests · 100 PHP fixtures · 5 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-vobject`](https://github.com/bowerbird-si/laravel-rust-vobject): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Original Go code and the Laravel for Go adapter are licensed under the [MIT licence](LICENSE). Code translated from [sabre/vobject](https://github.com/sabre-io/vobject) 5.0.0 and [sabre/xml](https://github.com/sabre-io/xml) remains under BSD-3-Clause ([LICENSES/BSD-3-Clause.txt](LICENSES/BSD-3-Clause.txt)), and Windows timezone mappings derived from [Unicode CLDR](https://github.com/unicode-org/cldr) (`windowsZones.xml`, 2020-12-13 snapshot) remain under Unicode-DFS-2016 ([LICENSES/Unicode-DFS-2016.txt](LICENSES/Unicode-DFS-2016.txt)). Full third-party notices appear in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: `MIT AND BSD-3-Clause AND Unicode-DFS-2016`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
