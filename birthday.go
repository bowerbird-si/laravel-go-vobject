// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DefaultBirthdayYear is substituted when a vCard BDAY omits the birth year.
//
// PHP equivalent: Sabre\VObject\BirthdayCalendarGenerator::DEFAULT_YEAR.
const DefaultBirthdayYear = 2000

// BirthdayCalendarGenerator creates a yearly recurring VCALENDAR of birthdays
// from one or more vCards.
//
// PHP equivalent: Sabre\VObject\BirthdayCalendarGenerator.
type BirthdayCalendarGenerator struct {
	objects []*VCard
	format  string
	cfg     options
	initErr error
}

// NewBirthdayCalendarGenerator creates a BirthdayCalendarGenerator with the
// default summary format "%s's Birthday".
//
// PHP equivalent: new Sabre\VObject\BirthdayCalendarGenerator($objects).
func NewBirthdayCalendarGenerator(objects []*VCard, opts ...Option) *BirthdayCalendarGenerator {
	cfg, err := resolveOptions(opts)
	return &BirthdayCalendarGenerator{
		objects: append([]*VCard(nil), objects...),
		format:  "%s's Birthday",
		cfg:     cfg,
		initErr: err,
	}
}

// SetFormat sets the summary format string (supports both "%s" and PHP's "%1$s").
//
// PHP equivalent: Sabre\VObject\BirthdayCalendarGenerator::setFormat.
func (g *BirthdayCalendarGenerator) SetFormat(format string) {
	g.format = format
}

// SetObjects replaces the vCards processed by the generator.
func (g *BirthdayCalendarGenerator) SetObjects(objects ...*VCard) {
	g.objects = append([]*VCard(nil), objects...)
}

// AddObjectStrings parses raw vCard strings and adds them to the generator.
func (g *BirthdayCalendarGenerator) AddObjectStrings(inputs ...string) error {
	if g.initErr != nil {
		return g.initErr
	}
	for _, s := range inputs {
		card, err := ReadVCard(strings.NewReader(s), WithLimits(g.cfg.limits))
		if err != nil {
			return fmt.Errorf("%w: String could not be parsed as VCard: %v", ErrInvalidArgument, err)
		}
		g.objects = append(g.objects, card)
	}
	return nil
}

// Result generates a *VCalendar containing one all-day yearly recurring VEVENT
// per vCard that has a valid BDAY and FN.
//
// PHP equivalent: Sabre\VObject\BirthdayCalendarGenerator::getResult.
func (g *BirthdayCalendarGenerator) Result() (*VCalendar, error) {
	if g.initErr != nil {
		return nil, g.initErr
	}
	cal := NewVCalendar(
		WithLimits(g.cfg.limits),
		WithClock(g.cfg.clock),
		WithUUIDGenerator(g.cfg.uuidGen),
		WithDefaultLocation(g.cfg.defaultLocation),
	)

	for _, orig := range g.objects {
		if orig == nil || orig.Component == nil {
			continue
		}
		bdayProp := orig.GetProperty("BDAY")
		if bdayProp == nil || bdayProp.Value() == "" {
			continue
		}

		card, err := orig.Convert(VCard40)
		if err != nil {
			if errors.Is(err, ErrLimitExceeded) {
				return nil, err
			}
			continue
		}
		fnProp := card.GetProperty("FN")
		if fnProp == nil {
			continue
		}
		bdayProp = card.GetProperty("BDAY")
		if bdayProp == nil || !isVCardDateProp(bdayProp.kind) {
			continue
		}

		parts, err := ParseVCardDateTime(bdayProp.Value())
		if err != nil {
			continue
		}
		if parts.Month == "" || parts.Date == "" {
			continue
		}

		unknownYear := false
		year := DefaultBirthdayYear
		if parts.Year == "" {
			unknownYear = true
		} else {
			y, err := strconv.Atoi(parts.Year)
			if err != nil {
				continue
			}
			year = y
		}
		mo, err1 := strconv.Atoi(parts.Month)
		da, err2 := strconv.Atoi(parts.Date)
		if err1 != nil || err2 != nil || mo < 1 || mo > 12 || da < 1 || da > 31 {
			continue
		}

		bdayTime := time.Date(year, time.Month(mo), da, 0, 0, 0, 0, time.UTC)
		summary := formatBirthdaySummary(g.format, fnProp.Value())

		ev := cal.AddComponent("VEVENT")
		ev.AddProperty("SUMMARY", summary)
		dtStart := ev.AddProperty("DTSTART", "")
		dtStart.SetParam("VALUE", "DATE")
		dtStart.SetDateTime(bdayTime, true)
		ev.AddProperty("RRULE", "FREQ=YEARLY")
		ev.AddProperty("TRANSP", "TRANSPARENT")

		bdayEvProp := ev.AddProperty("X-SABRE-BDAY", "BDAY")
		bdayEvProp.SetParam("X-SABRE-VCARD-UID", card.GetString("UID"))
		bdayEvProp.SetParam("X-SABRE-VCARD-FN", fnProp.Value())
		if unknownYear {
			bdayEvProp.SetParam("X-SABRE-OMIT-YEAR", strconv.Itoa(DefaultBirthdayYear))
		}
	}
	return cal, nil
}

func formatBirthdaySummary(format, fn string) string {
	// Support PHP's "%1$s" positional specifier as well as Go's "%s".
	if strings.Contains(format, "%1$s") {
		return strings.ReplaceAll(format, "%1$s", fn)
	}
	if strings.Contains(format, "%s") {
		return fmt.Sprintf(format, fn)
	}
	return format
}
