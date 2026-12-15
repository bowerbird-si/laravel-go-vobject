package laravelvobject

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
	laravel "go.laravel.com"
	"go.laravel.com/date"
)

// Package installs the VObject [*Service] into a Laravel for Go application.
// Its zero value installs [DefaultConfig]. Register builds fresh immutable
// state per application, so one Package value can be reused across parallel
// tests.
type Package struct {
	configure []func(cfg *Config)
}

// New returns a [*Package] with optional configuration callbacks applied in
// order on top of [DefaultConfig].
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register validates configuration and installs [*Service] into app.
func (p *Package) Register(app *laravel.Registrar) error {
	if app == nil {
		return errors.New("laravelvobject: registrar is nil")
	}
	cfg := DefaultConfig()
	if p != nil {
		for _, fn := range p.configure {
			if fn != nil {
				fn(&cfg)
			}
		}
	}
	if cfg.Timezone == "" {
		cfg.Timezone = "UTC"
	}
	if cfg.CalendarMessage == "" {
		cfg.CalendarMessage = DefaultCalendarMessage
	}
	if cfg.VCardMessage == "" {
		cfg.VCardMessage = DefaultVCardMessage
	}
	if cfg.VObjectMessage == "" {
		cfg.VObjectMessage = DefaultVObjectMessage
	}

	loc, err := cfg.build()
	if err != nil {
		return fmt.Errorf("laravelvobject: %w", err)
	}
	if cfg.DefaultMethod != "" {
		cfg.DefaultMethod, _ = normalizeMethod(cfg.DefaultMethod)
	}

	svc := &Service{
		defaultLoc: loc,
		config:     cfg.Clone(),
	}
	app.Services(svc)
	return nil
}

// Service provides VObject parsing, creation, recurrence expansion, free-busy
// generation, and HTTP responses bound to the application's configuration and
// testable clock ([date.Now]).
type Service struct {
	defaultLoc *time.Location
	config     Config
}

// Config returns a copy of the validated [Config] installed for this application.
func (s *Service) Config() Config {
	return s.config.Clone()
}

func (s *Service) baseOptions(ctx context.Context, opts []vobject.Option) []vobject.Option {
	all := make([]vobject.Option, 0, len(opts)+4)
	all = append(all,
		vobject.WithLimits(s.config.Limits),
		vobject.WithDefaultLocation(s.defaultLoc),
		vobject.WithParseOptions(s.config.ParseOptions),
		vobject.WithClock(func() time.Time {
			return date.Now(ctx).In(s.defaultLoc)
		}),
	)
	all = append(all, opts...)
	return all
}

// Read parses an iCalendar or vCard MIME Dir stream using the application's
// configured limits, parse options, default timezone, and testable clock.
func (s *Service) Read(ctx context.Context, r io.Reader, opts ...vobject.Option) (*vobject.Component, error) {
	return vobject.Read(r, s.baseOptions(ctx, opts)...)
}

// ReadVCalendar parses an iCalendar stream using the application's service defaults.
func (s *Service) ReadVCalendar(ctx context.Context, r io.Reader, opts ...vobject.Option) (*vobject.VCalendar, error) {
	return vobject.ReadVCalendar(r, s.baseOptions(ctx, opts)...)
}

// ReadVCard parses a vCard stream using the application's service defaults.
func (s *Service) ReadVCard(ctx context.Context, r io.Reader, opts ...vobject.Option) (*vobject.VCard, error) {
	return vobject.ReadVCard(r, s.baseOptions(ctx, opts)...)
}

// ReadJSON parses a jCal or jCard JSON stream using the application's service defaults.
func (s *Service) ReadJSON(ctx context.Context, r io.Reader, opts ...vobject.Option) (*vobject.Component, error) {
	return vobject.ReadJSON(r, s.baseOptions(ctx, opts)...)
}

// ReadXML parses an xCal or xCard XML stream using the application's service defaults.
func (s *Service) ReadXML(ctx context.Context, r io.Reader, opts ...vobject.Option) (*vobject.Component, error) {
	return vobject.ReadXML(r, s.baseOptions(ctx, opts)...)
}

// NewVCalendar creates a new *vobject.VCalendar wired to the application's
// timezone, limits, testable clock, and optional ProductIdentifier.
func (s *Service) NewVCalendar(ctx context.Context, opts ...vobject.Option) *vobject.VCalendar {
	cal := vobject.NewVCalendar(s.baseOptions(ctx, opts)...)
	if s.config.ProductIdentifier != "" && cal.GetString("PRODID") == vobject.DefaultProdID {
		cal.SetProperty("PRODID", s.config.ProductIdentifier)
	}
	return cal
}

// NewVCard creates a new *vobject.VCard wired to the application's limits,
// testable clock, and optional ProductIdentifier.
func (s *Service) NewVCard(ctx context.Context, opts ...vobject.Option) *vobject.VCard {
	card := vobject.NewVCard(s.baseOptions(ctx, opts)...)
	if s.config.ProductIdentifier != "" && card.GetString("PRODID") == vobject.DefaultProdID {
		card.SetProperty("PRODID", s.config.ProductIdentifier)
	}
	return card
}

// Expand expands recurring events in cal within [start, end) using the
// application's default timezone and limits.
func (s *Service) Expand(ctx context.Context, cal *vobject.VCalendar, start, end time.Time, opts ...vobject.Option) (*vobject.VCalendar, error) {
	return cal.Expand(start, end, s.defaultLoc, s.baseOptions(ctx, opts)...)
}

// FreeBusy generates a VFREEBUSY calendar for [start, end] across objects using
// the application's default timezone, limits, and testable clock.
func (s *Service) FreeBusy(ctx context.Context, start, end time.Time, objects ...*vobject.VCalendar) (*vobject.VCalendar, error) {
	gen, err := vobject.NewFreeBusyGenerator(start, end, s.defaultLoc, s.baseOptions(ctx, nil)...)
	if err != nil {
		return nil, err
	}
	gen.SetObjects(objects...)
	return gen.Result()
}

// From returns the application's registered [*Service]. Like [laravel.ServicesOf],
// it panics when ctx does not carry an application that registered [Package].
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// ConfigFrom returns a copy of the application's validated [Config].
func ConfigFrom(ctx context.Context) Config {
	return From(ctx).Config()
}

// Read parses an iCalendar or vCard stream using the application's [*Service].
func Read(ctx context.Context, r io.Reader, opts ...vobject.Option) (*vobject.Component, error) {
	return From(ctx).Read(ctx, r, opts...)
}

// ReadVCalendar parses an iCalendar stream using the application's [*Service].
func ReadVCalendar(ctx context.Context, r io.Reader, opts ...vobject.Option) (*vobject.VCalendar, error) {
	return From(ctx).ReadVCalendar(ctx, r, opts...)
}

// ReadVCard parses a vCard stream using the application's [*Service].
func ReadVCard(ctx context.Context, r io.Reader, opts ...vobject.Option) (*vobject.VCard, error) {
	return From(ctx).ReadVCard(ctx, r, opts...)
}
