# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.4.1] - 2026-12-29

### Changed

- xCal and xCard XML parsing now refuses elements with duplicate attributes (repeated attribute names, repeated `xmlns`/`xmlns:*` declarations, and two prefixes bound to the same namespace with the same local attribute name) with `ErrParse`, matching `sabre/vobject` 5.0.0; documents that were previously read are now refused.

## [0.4.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.5.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.5.0).

### Migration from 0.3

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-vobject v0.3.0
    go.laravel.com v0.5.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-vobject@v0.4.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-vobject v0.4.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.3.0] - 2026-12-26

Requires `go.laravel.com` v0.5.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.5.0 (was v0.4.0).
- Upgrades the package kit to kit-v0.3.31.
- xCal and xCard: at most 256 namespace declarations (`MaxXMLNamespaceDeclarations`) may be in scope at one time. A document with more is refused with `ErrLimitExceeded`; before, any number was read. See [Security](docs/security.md).
- xCal and xCard: a closing tag must repeat the name of its opening tag as it is written. `</b:x>` does not close `<a:x>`; before, it did.
- xCal and xCard: namespace names are resolved once per declaration.

### Added

- A Discord community badge, a "Questions and help" contact in the issue chooser and `SUPPORT.md`.

### Fixed

- xCal and xCard: an element or an attribute whose namespace prefix is not declared, a prefix declared with an empty namespace name, and a declaration that XML forbids (such as `xml` bound to another namespace) are refused with `ErrParse`. PHP's parser refuses them; the port read the document and turned those elements into `XML` properties, or bound the prefix anyway.
- xCard: a `<group>` whose `name` attribute has a prefix is skipped, as PHP's parser skips it. Before, the prefix was ignored and the group was read under that name.

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-vobject v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.5.0 github.com/bowerbird-si/laravel-go-vobject@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-vobject v0.3.0
    go.laravel.com v0.5.0
)
```

No package API changes are needed.

## [0.2.1] - 2026-12-30

### Fixed

- Handle XML namespace declarations more strictly.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-vobject v0.1.1
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-vobject@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-vobject v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.2] - 2026-12-30

### Fixed

- Handle XML namespace declarations more strictly.

## [0.1.1] - 2026-12-15

### Changed

- Reworded migration and README notes in `docs/migrating-from-php.md` and `README.md` to use neutral language describing Go behaviour, and removed the stale pre-release status note from `README.md`.

## [0.1.0] - 2026-12-15

### Added

- Framework-free core package (`vobject`) porting `sabre/vobject` 5.0.0:
  - RFC 5545 iCalendar (`.ics`) and RFC 6350 / 2426 vCard (`.vcf`) MIME Dir parser and serializer with 75-octet UTF-8 folding, property groups, RFC 6868 parameters, charsets, and vCard 2.1 quoted-printable support.
  - jCal / jCard (RFC 7265 / 7095) JSON and xCal / xCard (RFC 6321 / 6351) XML readers and writers with strict XXE/DTD rejection and safe cross-format token validation.
  - Document validation and automatic repair (`Validate`, `ValidateRepair`, CalDAV and CardDAV profiles) plus vCard 2.1/3.0/4.0 conversion to 3.0 and 4.0.
  - `DateTimeParser`, `TimeZoneUtil` (IANA, CLDR Windows, Lotus, Exchange, `X-LIC-LOCATION`, and `X-MICROSOFT-CDO-TZID`), `RRuleIterator`, `RDateIterator`, `EventIterator`, `VCalendar.Expand`, `FreeBusyData`, `FreeBusyGenerator`, `BirthdayCalendarGenerator`, `ICalendarSplitter`, `VCardSplitter`, and `ITipBroker`.
  - Configurable `Limits` for untrusted inputs (byte, line, property, nesting, token, binary, recurrence, and operation-wide clone budgets) plus 5 Go fuzz targets with seed corpora.
- Laravel for Go `v0.3.0` adapter (`laravelvobject`) with per-application `Service`, strict single-document upload validation rules (`ICalendarRule`, `VCardRule`, `VObjectRule`), and safe HTTP response/download helpers (`CalendarResponse`, `CalendarDownload`, `VCardResponse`, `VCardDownload`, `JSONResponse`, `XMLResponse`).
- Shared PHP conformance test suite verified against 100 `sabre/vobject` 5.0.0 fixtures (29/33 abilities covered, 4 PHP/CLI-only divergences) and complete user documentation under `docs/`.
