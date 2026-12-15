// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"fmt"
	"time"
)

const (
	// DefaultMaxInputBytes bounds the total bytes read from any input stream (10 MiB).
	DefaultMaxInputBytes = 10 << 20
	// DefaultMaxLineBytes bounds a single raw physical line in MIME Dir input (64 KiB).
	DefaultMaxLineBytes = 64 << 10
	// DefaultMaxUnfoldedPropertyBytes bounds a single unfolded property line (2 MiB).
	DefaultMaxUnfoldedPropertyBytes = 2 << 20
	// DefaultMaxNestingDepth bounds component nesting depth across MIME Dir, JSON, and XML.
	DefaultMaxNestingDepth = 16
	// DefaultMaxComponents bounds the total components in one parsed document.
	DefaultMaxComponents = 10_000
	// DefaultMaxProperties bounds the total properties in one parsed document.
	DefaultMaxProperties = 100_000
	// DefaultMaxParametersPerProperty bounds distinct parameters on a single property.
	DefaultMaxParametersPerProperty = 128
	// DefaultMaxParameterValues bounds values on a single parameter.
	DefaultMaxParameterValues = 256
	// DefaultMaxPropertyParts bounds multi-value parts on a single property.
	DefaultMaxPropertyParts = 4_096
	// DefaultMaxRecurrences matches Sabre\VObject\Settings::$maxRecurrences (3500).
	DefaultMaxRecurrences = 3500
	// DefaultMaxRecurrenceScanSteps bounds internal candidate search iterations so
	// unsatisfiable RRULEs cannot cause CPU exhaustion.
	DefaultMaxRecurrenceScanSteps = 100_000
	// DefaultMaxXMLTokens bounds the total XML tokens consumed while parsing xCal/xCard.
	DefaultMaxXMLTokens = 250_000
	// DefaultMaxXMLDepth bounds XML element nesting depth.
	DefaultMaxXMLDepth = 32
	// DefaultMaxJSONDepth bounds JSON array/object nesting depth.
	DefaultMaxJSONDepth = 32
	// DefaultMaxBinaryBytes bounds decoded binary payloads (e.g., PHOTO / data: URIs) (2 MiB).
	DefaultMaxBinaryBytes = 2 << 20
)

// Limits defines resource ceilings enforced across parsing, conversion, and
// recurrence expansion to defend against untrusted calendar and contact files.
//
// Zero-valued fields fall back to their Default* constants. Negative values are
// rejected by [Limits.Validate].
type Limits struct {
	MaxInputBytes            int
	MaxLineBytes             int
	MaxUnfoldedPropertyBytes int
	MaxNestingDepth          int
	MaxComponents            int
	MaxProperties            int
	MaxParametersPerProperty int
	MaxParameterValues       int
	MaxPropertyParts         int
	MaxRecurrences           int
	MaxRecurrenceScanSteps   int
	MaxXMLTokens             int
	MaxXMLDepth              int
	MaxJSONDepth             int
	MaxBinaryBytes           int
	// MaxExpandRange bounds the duration between start and end in VCalendar.Expand
	// and FreeBusyGenerator when non-zero. Zero disables the range cap.
	MaxExpandRange time.Duration
}

// DefaultLimits returns the recommended safety bounds for untrusted inputs.
func DefaultLimits() Limits {
	return Limits{
		MaxInputBytes:            DefaultMaxInputBytes,
		MaxLineBytes:             DefaultMaxLineBytes,
		MaxUnfoldedPropertyBytes: DefaultMaxUnfoldedPropertyBytes,
		MaxNestingDepth:          DefaultMaxNestingDepth,
		MaxComponents:            DefaultMaxComponents,
		MaxProperties:            DefaultMaxProperties,
		MaxParametersPerProperty: DefaultMaxParametersPerProperty,
		MaxParameterValues:       DefaultMaxParameterValues,
		MaxPropertyParts:         DefaultMaxPropertyParts,
		MaxRecurrences:           DefaultMaxRecurrences,
		MaxRecurrenceScanSteps:   DefaultMaxRecurrenceScanSteps,
		MaxXMLTokens:             DefaultMaxXMLTokens,
		MaxXMLDepth:              DefaultMaxXMLDepth,
		MaxJSONDepth:             DefaultMaxJSONDepth,
		MaxBinaryBytes:           DefaultMaxBinaryBytes,
	}
}

// normalized fills zero fields with defaults and rejects negative values.
func (l Limits) normalized() (Limits, error) {
	d := DefaultLimits()
	check := func(name string, val, def int) (int, error) {
		if val < 0 {
			return 0, fmt.Errorf("%w: %s must be non-negative", ErrInvalidArgument, name)
		}
		if val == 0 {
			return def, nil
		}
		return val, nil
	}
	var err error
	if l.MaxInputBytes, err = check("MaxInputBytes", l.MaxInputBytes, d.MaxInputBytes); err != nil {
		return Limits{}, err
	}
	if l.MaxLineBytes, err = check("MaxLineBytes", l.MaxLineBytes, d.MaxLineBytes); err != nil {
		return Limits{}, err
	}
	if l.MaxUnfoldedPropertyBytes, err = check("MaxUnfoldedPropertyBytes", l.MaxUnfoldedPropertyBytes, d.MaxUnfoldedPropertyBytes); err != nil {
		return Limits{}, err
	}
	if l.MaxNestingDepth, err = check("MaxNestingDepth", l.MaxNestingDepth, d.MaxNestingDepth); err != nil {
		return Limits{}, err
	}
	if l.MaxComponents, err = check("MaxComponents", l.MaxComponents, d.MaxComponents); err != nil {
		return Limits{}, err
	}
	if l.MaxProperties, err = check("MaxProperties", l.MaxProperties, d.MaxProperties); err != nil {
		return Limits{}, err
	}
	if l.MaxParametersPerProperty, err = check("MaxParametersPerProperty", l.MaxParametersPerProperty, d.MaxParametersPerProperty); err != nil {
		return Limits{}, err
	}
	if l.MaxParameterValues, err = check("MaxParameterValues", l.MaxParameterValues, d.MaxParameterValues); err != nil {
		return Limits{}, err
	}
	if l.MaxPropertyParts, err = check("MaxPropertyParts", l.MaxPropertyParts, d.MaxPropertyParts); err != nil {
		return Limits{}, err
	}
	if l.MaxRecurrences, err = check("MaxRecurrences", l.MaxRecurrences, d.MaxRecurrences); err != nil {
		return Limits{}, err
	}
	if l.MaxRecurrenceScanSteps, err = check("MaxRecurrenceScanSteps", l.MaxRecurrenceScanSteps, d.MaxRecurrenceScanSteps); err != nil {
		return Limits{}, err
	}
	if l.MaxXMLTokens, err = check("MaxXMLTokens", l.MaxXMLTokens, d.MaxXMLTokens); err != nil {
		return Limits{}, err
	}
	if l.MaxXMLDepth, err = check("MaxXMLDepth", l.MaxXMLDepth, d.MaxXMLDepth); err != nil {
		return Limits{}, err
	}
	if l.MaxJSONDepth, err = check("MaxJSONDepth", l.MaxJSONDepth, d.MaxJSONDepth); err != nil {
		return Limits{}, err
	}
	if l.MaxBinaryBytes, err = check("MaxBinaryBytes", l.MaxBinaryBytes, d.MaxBinaryBytes); err != nil {
		return Limits{}, err
	}
	if l.MaxExpandRange < 0 {
		return Limits{}, fmt.Errorf("%w: MaxExpandRange must be non-negative", ErrInvalidArgument)
	}
	return l, nil
}

// Validate checks that every configured bound is non-negative.
func (l Limits) Validate() error {
	_, err := l.normalized()
	return err
}

// ParseOption bitflags match Sabre\VObject\Reader::OPTION_* and
// Sabre\VObject\Parser\Parser::OPTION_*.
type ParseOption uint

const (
	// OptionForgiving enables forgiving parsing for non-standard property names
	// (allowing _, \, /) and broken Microsoft vCard 2.1 quoted-printable folding.
	//
	// PHP equivalent: Sabre\VObject\Reader::OPTION_FORGIVING.
	OptionForgiving ParseOption = 1

	// OptionIgnoreInvalidLines causes the MIME Dir parser to silently skip
	// malformed lines instead of returning ErrParse.
	//
	// PHP equivalent: Sabre\VObject\Reader::OPTION_IGNORE_INVALID_LINES.
	OptionIgnoreInvalidLines ParseOption = 2

	// OptionStrictSingle requires MIME Dir input to contain exactly one
	// complete document with an explicit closing END: line and no trailing
	// non-whitespace data before EOF (consuming up to MaxInputBytes+1 bytes).
	// Used by upload validation rules to reject truncated or concatenated input.
	OptionStrictSingle ParseOption = 4
)

// Option configures parsing, construction, expansion, and generation operations.
type Option func(*options)

type options struct {
	limits             Limits
	limitsSet          bool
	parseOptions       ParseOption
	charset            string
	clock              func() time.Time
	clockSet           bool
	uuidGen            func() string
	uuidGenSet         bool
	defaultLocation    *time.Location
	defaultLocationSet bool
	defaults           *bool
}

func resolveOptions(opts []Option) (options, error) {
	cfg := options{
		limits:          DefaultLimits(),
		charset:         "UTF-8",
		clock:           func() time.Time { return time.Now().UTC() },
		uuidGen:         GenerateUUID,
		defaultLocation: time.UTC,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	norm, err := cfg.limits.normalized()
	if err != nil {
		return options{}, err
	}
	cfg.limits = norm
	return cfg, nil
}

// WithLimits configures the security and resource limits for the operation.
func WithLimits(limits Limits) Option {
	return func(o *options) {
		o.limits = limits
		o.limitsSet = true
	}
}

// WithParseOptions sets Reader / Parser bitflags (OptionForgiving, OptionIgnoreInvalidLines, OptionStrictSingle).
func WithParseOptions(flags ParseOption) Option {
	return func(o *options) {
		o.parseOptions |= flags
	}
}

// WithStrictSingle enables OptionStrictSingle, requiring one complete document
// with an explicit END: terminator and no trailing non-whitespace bytes.
func WithStrictSingle() Option {
	return WithParseOptions(OptionStrictSingle)
}

// WithForgiving enables OptionForgiving during parsing.
//
// PHP equivalent: Reader::OPTION_FORGIVING.
func WithForgiving() Option {
	return WithParseOptions(OptionForgiving)
}

// WithIgnoreInvalidLines enables OptionIgnoreInvalidLines during parsing.
//
// PHP equivalent: Reader::OPTION_IGNORE_INVALID_LINES.
func WithIgnoreInvalidLines() Option {
	return WithParseOptions(OptionIgnoreInvalidLines)
}

// WithCharset sets the input character set for MIME Dir parsing.
// Supported values are "UTF-8", "ISO-8859-1", and "Windows-1252".
//
// PHP equivalent: Reader::read($data, $options, $charset).
func WithCharset(charset string) Option {
	return func(o *options) {
		o.charset = charset
	}
}

// WithClock overrides the clock used for generated DTSTAMP and default dates.
func WithClock(fn func() time.Time) Option {
	return func(o *options) {
		if fn != nil {
			o.clock = fn
			o.clockSet = true
		}
	}
}

// WithUUIDGenerator overrides the UUID v4 generator used for default UIDs and
// vCard UID repair.
func WithUUIDGenerator(fn func() string) Option {
	return func(o *options) {
		if fn != nil {
			o.uuidGen = fn
			o.uuidGenSet = true
		}
	}
}

// WithDefaultLocation overrides the fallback timezone used when a TZID cannot
// be resolved in non-strict mode (defaults to UTC).
func WithDefaultLocation(loc *time.Location) Option {
	return func(o *options) {
		if loc != nil {
			o.defaultLocation = loc
			o.defaultLocationSet = true
		}
	}
}

// WithoutDefaults disables automatic population of default properties (VERSION,
// PRODID, CALSCALE, UID, DTSTAMP) when constructing new components.
func WithoutDefaults() Option {
	return func(o *options) {
		f := false
		o.defaults = &f
	}
}
