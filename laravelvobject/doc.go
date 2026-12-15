// Package laravelvobject integrates github.com/bowerbird-si/laravel-go-vobject
// with Laravel for Go (go.laravel.com v0.3.0).
//
// It provides:
//   - [Package] and [Service] for registering VObject parsing, expansion, and
//     free-busy generation with the application's timezone, limits, and
//     testable clock (date.Now).
//   - Upload and string validation rules ([ICalendarRule], [VCardRule],
//     [VObjectRule], [ICalendarStringRule], [VCardStringRule]) for form
//     validation with go.laravel.com/validation.
//   - Safe HTTP response and download helpers ([CalendarResponse],
//     [CalendarDownload], [VCardResponse], [VCardDownload], [JSONResponse],
//     [XMLResponse]) for go.laravel.com/web.
package laravelvobject
