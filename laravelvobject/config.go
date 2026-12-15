package laravelvobject

import (
	"fmt"
	"strings"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

const (
	// DefaultCalendarMessage is the default validation failure message for iCalendar rules.
	DefaultCalendarMessage = ":attribute must be a valid iCalendar file."
	// DefaultVCardMessage is the default validation failure message for vCard rules.
	DefaultVCardMessage = ":attribute must be a valid vCard file."
	// DefaultVObjectMessage is the default validation failure message for combined VObject rules.
	DefaultVObjectMessage = ":attribute must be a valid iCalendar or vCard file."
)

// Config configures the [Package] and its application [*Service].
type Config struct {
	// Timezone is the default IANA timezone used for floating dates and times
	// (defaults to "UTC").
	Timezone string

	// Limits bounds untrusted input sizes, nesting depth, component/property
	// counts, and recurrence expansion (defaults to vobject.DefaultLimits()).
	Limits vobject.Limits

	// ParseOptions configures default MIME Dir parsing flags (for example
	// vobject.OptionForgiving).
	ParseOptions vobject.ParseOption

	// ProductIdentifier optionally overrides the PRODID property on generated
	// calendar and vCard responses when non-empty.
	ProductIdentifier string

	// DefaultMethod optionally sets a default RFC 5546 iCalendar METHOD
	// parameter (for example "PUBLISH") on calendar responses.
	DefaultMethod string

	// CalendarMessage overrides the default validation failure message for ICalendarRule.
	CalendarMessage string

	// VCardMessage overrides the default validation failure message for VCardRule.
	VCardMessage string

	// VObjectMessage overrides the default validation failure message for VObjectRule.
	VObjectMessage string
}

// DefaultConfig returns the default adapter configuration.
func DefaultConfig() Config {
	return Config{
		Timezone:        "UTC",
		Limits:          vobject.DefaultLimits(),
		CalendarMessage: DefaultCalendarMessage,
		VCardMessage:    DefaultVCardMessage,
		VObjectMessage:  DefaultVObjectMessage,
	}
}

// Clone returns a copy of c.
func (c Config) Clone() Config {
	return c
}

// Validate checks that Timezone, Limits, and DefaultMethod are valid.
func (c Config) Validate() error {
	_, err := c.build()
	return err
}

func (c Config) build() (*time.Location, error) {
	tz := strings.TrimSpace(c.Timezone)
	if tz == "" {
		tz = "UTC"
	}
	loc, err := vobject.GetTimeZone(tz, nil, true)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	if err := c.Limits.Validate(); err != nil {
		return nil, fmt.Errorf("invalid limits: %w", err)
	}
	if c.DefaultMethod != "" {
		if _, err := normalizeMethod(c.DefaultMethod); err != nil {
			return nil, err
		}
	}
	if c.ProductIdentifier != "" {
		for i := 0; i < len(c.ProductIdentifier); i++ {
			if c.ProductIdentifier[i] < 0x20 || c.ProductIdentifier[i] == 0x7f {
				return nil, fmt.Errorf("%w: ProductIdentifier contains control characters", vobject.ErrInvalidArgument)
			}
		}
	}
	return loc, nil
}
