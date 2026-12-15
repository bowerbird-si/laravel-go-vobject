package laravelvobject_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
	"github.com/bowerbird-si/laravel-go-vobject/laravelvobject"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type memFile struct {
	name        string
	contentType string
	ext         string
	data        []byte
}

func (f memFile) Name() string                 { return f.name }
func (f memFile) ContentType() string          { return f.contentType }
func (f memFile) Extension() string            { return f.ext }
func (f memFile) Size() int64                  { return int64(len(f.data)) }
func (f memFile) Open() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(f.data)), nil }

const sampleValidICS = "BEGIN:VCALENDAR\r\n" +
	"VERSION:2.0\r\n" +
	"PRODID:-//Example//Test//EN\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:u1@example.test\r\n" +
	"DTSTAMP:20260101T000000Z\r\n" +
	"DTSTART:20260110T090000Z\r\n" +
	"DTEND:20260110T100000Z\r\n" +
	"SUMMARY:Standup\r\n" +
	"END:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

const sampleValidVCF = "BEGIN:VCARD\r\n" +
	"VERSION:4.0\r\n" +
	"UID:card-1@example.test\r\n" +
	"FN:Jane Van Placeholder\r\n" +
	"EMAIL:jane@example.test\r\n" +
	"END:VCARD\r\n"

func TestPackageRegistersServiceAndClock(t *testing.T) {
	t.Parallel()

	frozen := time.Date(2026, 6, 15, 8, 30, 0, 0, time.UTC)
	pkg := laravelvobject.New(func(cfg *laravelvobject.Config) {
		cfg.Timezone = "Europe/Amsterdam"
		cfg.ProductIdentifier = "-//Example App//Calendar//EN"
		cfg.DefaultMethod = "PUBLISH"
	})

	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
	}).TravelTo(frozen)

	ctx := app.Context()
	cfg := laravelvobject.ConfigFrom(ctx)
	if cfg.Timezone != "Europe/Amsterdam" || cfg.DefaultMethod != "PUBLISH" {
		t.Fatalf("unexpected ConfigFrom: %+v", cfg)
	}

	svc := laravelvobject.From(ctx)
	cal := svc.NewVCalendar(ctx)
	if cal.GetString("PRODID") != "-//Example App//Calendar//EN" {
		t.Errorf("PRODID = %q", cal.GetString("PRODID"))
	}
	ev := cal.AddComponent("VEVENT")
	if got := ev.GetString("DTSTAMP"); got != "20260615T083000Z" {
		t.Errorf("DTSTAMP = %q, want frozen clock 20260615T083000Z", got)
	}

	parsed, err := laravelvobject.ReadVCalendar(ctx, strings.NewReader(sampleValidICS))
	if err != nil || parsed.GetBaseComponent("VEVENT") == nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}

	fb, err := svc.FreeBusy(ctx,
		time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC),
		parsed,
	)
	if err != nil || fb.GetComponent("VFREEBUSY") == nil {
		t.Fatalf("FreeBusy: %v", err)
	}
}

func TestConfigValidation(t *testing.T) {
	t.Parallel()

	badTZ := laravelvobject.DefaultConfig()
	badTZ.Timezone = "Not/A_Real_Zone"
	if err := badTZ.Validate(); err == nil {
		t.Error("expected error for invalid timezone")
	}

	badMethod := laravelvobject.DefaultConfig()
	badMethod.DefaultMethod = "PUBLISH\r\nX-Inject: 1"
	if err := badMethod.Validate(); err == nil {
		t.Error("expected error for CRLF in DefaultMethod")
	}
}

type uploadICSForm struct {
	File validation.File `json:"file"`
}

func (f *uploadICSForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, laravelvobject.ICalendarRule().Profile(vobject.ValidateProfileCalDAV)),
	)
}

type uploadVCFForm struct {
	Card validation.File `json:"card"`
}

func (f *uploadVCFForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Card,
			laravelvobject.VCardRule().Profile(vobject.ValidateProfileCardDAV).VCardVersions(vobject.VCard30, vobject.VCard40),
			laravelvobject.VObjectRule(),
		),
	)
}

type stringPathForm struct {
	File string `json:"file"`
}

func (f *stringPathForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, laravelvobject.ICalendarRule()),
	)
}

type inlineTextForm struct {
	ICS string `json:"ics"`
	VCF string `json:"vcf"`
}

func (f *inlineTextForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ICS, laravelvobject.ICalendarStringRule().Strict()),
		rule.Field(&f.VCF, laravelvobject.VCardStringRule().Strict()),
	)
}

func TestUploadValidationRules(t *testing.T) {
	t.Parallel()

	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{&laravelvobject.Package{}},
	})
	ctx := app.Context()

	t.Run("valid ics upload passes", func(t *testing.T) {
		f := uploadICSForm{File: memFile{name: "invite.ics", contentType: "text/calendar", ext: "ics", data: []byte(sampleValidICS)}}
		if errs, err := validation.Validate(ctx, &f); err != nil || len(errs) > 0 {
			t.Fatalf("expected valid ICS to pass, got errs=%v err=%v", errs, err)
		}
	})

	t.Run("vcard uploaded to ICalendarRule fails", func(t *testing.T) {
		f := uploadICSForm{File: memFile{name: "card.vcf", contentType: "text/vcard", ext: "vcf", data: []byte(sampleValidVCF)}}
		if errs, err := validation.Validate(ctx, &f); err != nil || len(errs) == 0 {
			t.Fatalf("expected vCard to fail ICalendarRule, got errs=%v err=%v", errs, err)
		}
	})

	t.Run("valid vcf upload passes VCardRule and VObjectRule", func(t *testing.T) {
		f := uploadVCFForm{Card: memFile{name: "jane.vcf", contentType: "text/vcard", ext: "vcf", data: []byte(sampleValidVCF)}}
		if errs, err := validation.Validate(ctx, &f); err != nil || len(errs) > 0 {
			t.Fatalf("expected valid VCF to pass, got errs=%v err=%v", errs, err)
		}
	})

	t.Run("vCard 2.1 rejected by VCardVersions", func(t *testing.T) {
		v21 := "BEGIN:VCARD\r\nVERSION:2.1\r\nFN:Jane\r\nEND:VCARD\r\n"
		f := uploadVCFForm{Card: memFile{name: "old.vcf", contentType: "text/vcard", ext: "vcf", data: []byte(v21)}}
		if errs, err := validation.Validate(ctx, &f); err != nil || len(errs) == 0 {
			t.Fatalf("expected vCard 2.1 to be rejected, got errs=%v err=%v", errs, err)
		}
	})

	t.Run("raw string path rejected by file rule", func(t *testing.T) {
		f := stringPathForm{File: "/etc/passwd"}
		if errs, err := validation.Validate(ctx, &f); err != nil || len(errs) == 0 {
			t.Fatalf("expected string path to fail file rule, got errs=%v err=%v", errs, err)
		}
	})

	t.Run("oversized upload rejected", func(t *testing.T) {
		type smallForm struct {
			File validation.File `json:"file"`
		}
		f := smallForm{File: memFile{name: "big.ics", contentType: "text/calendar", ext: "ics", data: []byte(sampleValidICS)}}
		errs, err := validation.Validate(context.Background(), &f,
			rule.Field(&f.File, laravelvobject.ICalendarRule().WithLimits(vobject.Limits{MaxInputBytes: 32})),
		)
		if err != nil || len(errs) == 0 {
			t.Fatalf("expected oversized upload to fail, got errs=%v err=%v", errs, err)
		}
	})

	t.Run("string rules validate inline text end-to-end HTTP", func(t *testing.T) {
		client := laraveltest.New(t, laravel.Options{
			Packages: []laravel.Package{laravelvobject.New()},
			Routes: laravel.Routes{
				API: func(r *routing.Router, _ *config.Config) {
					r.Post("/validate", func(r *web.Request) *web.Response {
						var form inlineTextForm
						if err := r.ValidateInto(&form); err != nil {
							return web.Fail(err)
						}
						cal, err := laravelvobject.ReadVCalendar(r, strings.NewReader(form.ICS))
						if err != nil {
							return web.Abort(http.StatusBadRequest)
						}
						res, err := laravelvobject.From(r).CalendarDownload(cal, "event.ics")
						if err != nil {
							return web.Abort(http.StatusInternalServerError)
						}
						return res
					})
				},
			},
		})
		res := client.PostJSON("/api/validate", map[string]any{
			"ics": sampleValidICS,
			"vcf": sampleValidVCF,
		})
		res.AssertStatus(http.StatusOK)
		if got := res.Header.Get("Content-Type"); got != laravelvobject.ContentTypeICalendar {
			t.Errorf("HTTP Content-Type = %q", got)
		}
		resBad := client.PostJSON("/api/validate", map[string]any{
			"ics": "NOT A CALENDAR",
		})
		resBad.AssertStatus(http.StatusUnprocessableEntity)
	})
}

type repairUploadForm struct {
	File validation.File `json:"file"`
}

func (f *repairUploadForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, laravelvobject.ICalendarRule().Profile(vobject.ValidateProfileCalDAV|vobject.ValidateRepair).WithLimits(vobject.Limits{MaxInputBytes: 512})),
	)
}

type spoofedSizeFile struct {
	memFile
	reportedSize int64
}

func (f spoofedSizeFile) Size() int64 { return f.reportedSize }

func TestResponseHelpers(t *testing.T) {
	t.Parallel()

	cal, err := vobject.ReadVCalendar(strings.NewReader(sampleValidICS))
	if err != nil {
		t.Fatalf("ReadVCalendar: %v", err)
	}
	res, err := laravelvobject.CalendarDownload(cal, "team-sync.ics", laravelvobject.WithMethod("REQUEST"))
	if err != nil {
		t.Fatalf("CalendarDownload: %v", err)
	}
	if res.Status != http.StatusOK {
		t.Errorf("Status = %d, want 200", res.Status)
	}
	if got := res.Header.Get("Content-Type"); got != "text/calendar; charset=utf-8; method=REQUEST" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := res.Header.Get("Content-Disposition"); got != `attachment; filename="team-sync.ics"` {
		t.Errorf("Content-Disposition = %q", got)
	}
	if !strings.Contains(string(res.Body), "METHOD:REQUEST\r\n") {
		t.Errorf("body missing METHOD:REQUEST:\n%s", string(res.Body))
	}

	// Conflicting METHOD rejected.
	cal.SetProperty("METHOD", "CANCEL")
	if _, err := laravelvobject.CalendarResponse(cal, laravelvobject.WithMethod("REQUEST")); !errors.Is(err, vobject.ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument for conflicting METHOD, got %v", err)
	}

	// Existing METHOD derived automatically into Content-Type when no option is passed.
	derivedRes, err := laravelvobject.CalendarResponse(cal)
	if err != nil {
		t.Fatalf("CalendarResponse with existing METHOD: %v", err)
	}
	if got := derivedRes.Header.Get("Content-Type"); got != "text/calendar; charset=utf-8; method=CANCEL" {
		t.Errorf("derived Content-Type = %q, want method=CANCEL", got)
	}

	// Duplicate METHOD rejected.
	calDup := cal.Clone()
	calDup.AddProperty("METHOD", "CANCEL")
	if _, err := laravelvobject.CalendarResponse(&vobject.VCalendar{Component: calDup}); !errors.Is(err, vobject.ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument for duplicate METHOD, got %v", err)
	}

	// Upload rule rejects truncated calendar, concatenated second document, understated File.Size, and repair-only bypass.
	t.Run("strict single upload validation", func(t *testing.T) {
		badPayloads := map[string]validation.File{
			"truncated":    memFile{name: "trunc.ics", data: []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\n")},
			"concatenated": memFile{name: "concat.ics", data: []byte(sampleValidICS + sampleValidICS)},
			"missing_prod": memFile{name: "missing.ics", data: []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n")},
			"spoofed_size": spoofedSizeFile{
				memFile:      memFile{name: "big.ics", data: []byte(sampleValidICS + strings.Repeat(" ", 600))},
				reportedSize: 10,
			},
		}
		for name, file := range badPayloads {
			f := repairUploadForm{File: file}
			errs, err := validation.Validate(context.Background(), &f)
			if err != nil {
				t.Fatalf("%s: unexpected err: %v", name, err)
			}
			if len(errs) == 0 {
				t.Errorf("%s: expected upload validation to fail, but it passed", name)
			}
		}
	})

	// Filename injection rejected.
	if _, err := laravelvobject.CalendarDownload(cal, "bad\r\nname.ics"); !errors.Is(err, vobject.ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument for CRLF filename, got %v", err)
	}

	// UTF-8 filename uses RFC 5987 filename*.
	card, err := vobject.ReadVCard(strings.NewReader(sampleValidVCF))
	if err != nil {
		t.Fatalf("ReadVCard: %v", err)
	}
	vRes, err := laravelvobject.VCardDownload(card, "café.vcf")
	if err != nil {
		t.Fatalf("VCardDownload: %v", err)
	}
	if got := vRes.Header.Get("Content-Type"); got != laravelvobject.ContentTypeVCard {
		t.Errorf("vCard Content-Type = %q", got)
	}
	if got := vRes.Header.Get("Content-Disposition"); !strings.Contains(got, "filename*=UTF-8''") {
		t.Errorf("expected RFC 5987 filename*, got %q", got)
	}

	// JSON and XML responses.
	jRes, err := laravelvobject.JSONResponse(card.Component)
	if err != nil || jRes.Header.Get("Content-Type") != laravelvobject.ContentTypeJCard {
		t.Errorf("JSONResponse: ct=%q err=%v", jRes.Header.Get("Content-Type"), err)
	}
	xRes, err := laravelvobject.XMLResponse(cal.Component)
	if err != nil || xRes.Header.Get("Content-Type") != laravelvobject.ContentTypeXCal {
		t.Errorf("XMLResponse: ct=%q err=%v", xRes.Header.Get("Content-Type"), err)
	}
}
