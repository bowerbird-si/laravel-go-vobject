# laravel-go-vobject

Go port of [`sabre/vobject`](https://github.com/sabre-io/vobject) 5.0.0 for parsing, validating, repairing, converting, expanding, and serializing iCalendar and vCard documents.

The root `vobject` package uses only the Go standard library and enforces configurable resource limits for untrusted calendar and contact input. The `laravelvobject` subpackage integrates with Laravel for Go (`go.laravel.com` v0.4.0) for upload validation rules, testable clock defaults, and safe HTTP responses.

## Reading order

| If you want to... | Read |
| --- | --- |
| Install the module and run your first parse and expansion | [Getting started](getting-started.md) |
| Work with MIME Dir, jCal/jCard, xCal/xCard, validation, and vCard conversion | [Formats, validation, and conversion](formats-and-validation.md) |
| Expand recurrences, build free-busy reports, split streams, or process iTIP | [Recurrence and scheduling](recurrence-and-scheduling.md) |
| Register the Laravel service, validate `.ics`/`.vcf` uploads, and serve downloads | [Laravel for Go integration](laravel.md) |
| Copy complete end-to-end patterns for real application tasks | [Cookbook](cookbook.md) |
| Migrate existing PHP code from `sabre/vobject` 5.0.0 | [Migrating from PHP](migrating-from-php.md) |
| Diagnose parse errors, timezone fallbacks, or limit rejections | [Troubleshooting](troubleshooting.md) |
| Review trust boundaries, resource bounds, and XML/upload hardening | [Security](security.md) |

Community package, not affiliated with Laravel.
