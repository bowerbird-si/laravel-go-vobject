// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// maxDurationDays caps total days in a parsed RFC 5545 duration (~10,000 years)
	// so TotalDays and AddDate never overflow 32-bit int or wrap calendar years.
	maxDurationDays = 3_652_425
	// maxDurationSeconds caps the sub-day time.Duration component so Hours/Minutes/Seconds
	// never overflow int64 nanoseconds (~292 years).
	maxDurationSeconds = math.MaxInt64 / int64(time.Second)
)

// Duration represents a parsed RFC 5545 duration (weeks, days, hours, minutes,
// seconds, and sign). Weeks are folded into Days (Weeks*7 + Days) when applied
// to a time.Time, matching PHP's DateInterval produced by DateTimeParser::parseDuration.
type Duration struct {
	Weeks   int
	Days    int
	Hours   int
	Minutes int
	Seconds int
	Invert  bool
}

// TotalDays returns Weeks*7 + Days.
func (d Duration) TotalDays() int {
	return d.Weeks*7 + d.Days
}

// AddTo applies d to t using calendar-day addition for days/weeks and exact
// elapsed duration for hours/minutes/seconds, matching PHP DateTimeImmutable::add.
func (d Duration) AddTo(t time.Time) time.Time {
	sign := 1
	if d.Invert {
		sign = -1
	}
	days := sign * d.TotalDays()
	res := t
	if days != 0 {
		res = res.AddDate(0, 0, days)
	}
	delta := time.Duration(sign) * (time.Duration(d.Hours)*time.Hour +
		time.Duration(d.Minutes)*time.Minute +
		time.Duration(d.Seconds)*time.Second)
	if delta != 0 {
		res = res.Add(delta)
	}
	return res
}

// ISOString returns the normalized ISO 8601 duration string matching PHP's
// reconstructed DateInterval format (e.g. "P7DT1H", "PT0S", "-PT15M").
func (d Duration) ISOString() string {
	var b strings.Builder
	if d.Invert {
		b.WriteByte('-')
	}
	b.WriteByte('P')
	days := d.TotalDays()
	if days != 0 {
		b.WriteString(strconv.Itoa(days))
		b.WriteByte('D')
	}
	if d.Hours != 0 || d.Minutes != 0 || d.Seconds != 0 {
		b.WriteByte('T')
		if d.Hours != 0 {
			b.WriteString(strconv.Itoa(d.Hours))
			b.WriteByte('H')
		}
		if d.Minutes != 0 {
			b.WriteString(strconv.Itoa(d.Minutes))
			b.WriteByte('M')
		}
		if d.Seconds != 0 {
			b.WriteString(strconv.Itoa(d.Seconds))
			b.WriteByte('S')
		}
	}
	s := b.String()
	if s == "P" {
		return "PT0S"
	}
	if s == "-P" {
		return "-PT0S"
	}
	return s
}

// VCardDateParts holds the parsed components of a vCard date, time, or
// date-and-or-time string. Empty string means omitted (null in PHP).
//
// PHP equivalent: return array of DateTimeParser::parseVCardDateTime / parseVCardDateAndOrTime.
type VCardDateParts struct {
	Year     string
	Month    string
	Date     string
	Hour     string
	Minute   string
	Second   string
	Timezone string
}

// VCardTimeParts holds the parsed components of a vCard time string.
//
// PHP equivalent: return array of DateTimeParser::parseVCardTime.
type VCardTimeParts struct {
	Hour     string
	Minute   string
	Second   string
	Timezone string
}

var (
	reICalDateTime = regexp.MustCompile(`^([0-9]{4})([0-1][0-9])([0-3][0-9])T([0-2][0-9])([0-5][0-9])([0-5][0-9])(Z?)$`)
	reICalDate     = regexp.MustCompile(`^([0-9]{4})([0-1][0-9])([0-3][0-9])$`)
	reICalDuration = regexp.MustCompile(`^([+\-])?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

	reVCardDTBasic = regexp.MustCompile(`^(?:(?:(?:([0-9]{4})-?|--)(?:([0-9]{2}))?|---)([0-9]{2})?)?(?:T([0-9]{2}|-)([0-9]{2}|-)?([0-9]{2})?(?:\.[0-9]{3})?(Z|[+\-][0-9]{4})?)?$`)
	reVCardDTExt   = regexp.MustCompile(`^(?:(?:([0-9]{4})-|--)([0-9]{2})-([0-9]{2}))?(?:T(?:([0-9]{2}):|-)(?:([0-9]{2}):|-)?([0-9]{2})?(?:\.[0-9]{3})?(Z|[+\-][0-9]{2}:[0-9]{2})?)?$`)

	reVCardTimeBasic = regexp.MustCompile(`^([0-9]{2}|-)([0-9]{2}|-)?([0-9]{2})?(?:\.[0-9]{3})?(Z|[+\-][0-9]{4})?$`)
	reVCardTimeExt   = regexp.MustCompile(`^(?:([0-9]{2}):|-)(?:([0-9]{2}):|-)?([0-9]{2})?(?:\.[0-9]{3})?(Z|[+\-][0-9]{2}:[0-9]{2})?$`)

	// Strict RFC 6350/6351 date / date-time / time patterns for ParseVCardDateAndOrTime.
	reVCardStrictDate1 = regexp.MustCompile(`^(\d{4})(\d\d)(\d\d)$`)
	reVCardStrictDate2 = regexp.MustCompile(`^(\d{4})-(\d\d)$`)
	reVCardStrictDate3 = regexp.MustCompile(`^--(\d\d)(\d\d)?$`)
	reVCardStrictDate4 = regexp.MustCompile(`^---(\d\d)$`)

	reVCardStrictDT = regexp.MustCompile(`^(?:(\d{4})(\d\d)(\d\d)|--(\d\d)(\d\d)|---(\d\d))T(\d\d)(?:(\d\d)(\d\d)?)?(Z|[+\-]\d\d(?:\d\d?))?$`)

	reVCardStrictTime1 = regexp.MustCompile(`^(\d\d)(?:(\d\d)(\d\d)?)?(Z|[+\-]\d\d(?:\d\d)?)?$`)
	reVCardStrictTime2 = regexp.MustCompile(`^-(\d\d)(\d\d)?(Z|[+\-]\d\d(?:\d\d)?)?$`)
	reVCardStrictTime3 = regexp.MustCompile(`^--(\d\d)(Z|[+\-]\d\d(?:\d\d)?)?$`)
)

// ParseDateTime parses an RFC 5545 DATE-TIME value (YYYYMMDDTHHMMSS[Z]).
// If the value ends with 'Z' or loc is nil, the returned time uses UTC;
// otherwise it uses loc.
//
// PHP equivalent: Sabre\VObject\DateTimeParser::parseDateTime.
func ParseDateTime(dt string, loc *time.Location) (time.Time, error) {
	m := reICalDateTime.FindStringSubmatch(dt)
	if m == nil {
		return time.Time{}, fmt.Errorf("%w: The supplied iCalendar datetime value is incorrect: %s", ErrInvalidData, dt)
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	hour, _ := strconv.Atoi(m[4])
	minute, _ := strconv.Atoi(m[5])
	second, _ := strconv.Atoi(m[6])
	if month < 1 || month > 12 || day < 1 || day > 31 || hour < 0 || hour > 23 || minute < 0 || minute > 59 || second < 0 || second > 59 {
		return time.Time{}, fmt.Errorf("%w: The supplied iCalendar datetime value is incorrect: %s", ErrInvalidData, dt)
	}
	if m[7] == "Z" || loc == nil {
		loc = time.UTC
	}
	return time.Date(year, time.Month(month), day, hour, minute, second, 0, loc), nil
}

// ParseDate parses an RFC 5545 DATE value (YYYYMMDD).
// If loc is nil, UTC is used.
//
// PHP equivalent: Sabre\VObject\DateTimeParser::parseDate.
func ParseDate(date string, loc *time.Location) (time.Time, error) {
	m := reICalDate.FindStringSubmatch(date)
	if m == nil {
		return time.Time{}, fmt.Errorf("%w: The supplied iCalendar date value is incorrect: %s", ErrInvalidData, date)
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return time.Time{}, fmt.Errorf("%w: The supplied iCalendar date value is incorrect: %s", ErrInvalidData, date)
	}
	if loc == nil {
		loc = time.UTC
	}
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, loc), nil
}

// ParseDuration parses an RFC 5545 DURATION string (e.g. "P1W", "-PT15M", "P2DT3H4M5S").
//
// PHP equivalent: Sabre\VObject\DateTimeParser::parseDuration.
func ParseDuration(duration string) (Duration, error) {
	m := reICalDuration.FindStringSubmatch(duration)
	if m == nil {
		return Duration{}, fmt.Errorf("%w: The supplied iCalendar duration value is incorrect: %s", ErrInvalidData, duration)
	}
	parseOptInt := func(s string) (int, error) {
		if s == "" {
			return 0, nil
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("%w: The supplied iCalendar duration value is incorrect: %s", ErrInvalidData, duration)
		}
		return v, nil
	}
	var d Duration
	var err error
	d.Invert = m[1] == "-"
	if d.Weeks, err = parseOptInt(m[2]); err != nil {
		return Duration{}, err
	}
	if d.Days, err = parseOptInt(m[3]); err != nil {
		return Duration{}, err
	}
	if d.Hours, err = parseOptInt(m[4]); err != nil {
		return Duration{}, err
	}
	if d.Minutes, err = parseOptInt(m[5]); err != nil {
		return Duration{}, err
	}
	if d.Seconds, err = parseOptInt(m[6]); err != nil {
		return Duration{}, err
	}
	if d.Weeks > maxDurationDays/7 || d.Days > maxDurationDays || d.Weeks*7+d.Days > maxDurationDays {
		return Duration{}, fmt.Errorf("%w: duration days overflow: %s", ErrInvalidData, duration)
	}
	hSec := int64(d.Hours)
	mSec := int64(d.Minutes)
	sSec := int64(d.Seconds)
	if hSec > maxDurationSeconds/3600 || mSec > maxDurationSeconds/60 || sSec > maxDurationSeconds {
		return Duration{}, fmt.Errorf("%w: duration time component overflow: %s", ErrInvalidData, duration)
	}
	totalTimeSec := hSec * 3600
	if mSec*60 > maxDurationSeconds-totalTimeSec {
		return Duration{}, fmt.Errorf("%w: duration time component overflow: %s", ErrInvalidData, duration)
	}
	totalTimeSec += mSec * 60
	if sSec > maxDurationSeconds-totalTimeSec {
		return Duration{}, fmt.Errorf("%w: duration time component overflow: %s", ErrInvalidData, duration)
	}
	return d, nil
}

// ParseDurationAsString converts an RFC 5545 duration string into the relative
// phrase format returned by Sabre\VObject\DateTimeParser::parseDuration($d, true),
// such as "+1 weeks 2 days 3 hours" or "+0 seconds".
//
// PHP equivalent: Sabre\VObject\DateTimeParser::parseDuration($duration, true).
func ParseDurationAsString(duration string) (string, error) {
	m := reICalDuration.FindStringSubmatch(duration)
	if m == nil {
		return "", fmt.Errorf("%w: The supplied iCalendar duration value is incorrect: %s", ErrInvalidData, duration)
	}
	var parts []string
	names := []struct {
		idx  int
		name string
	}{
		{2, "week"},
		{3, "day"},
		{4, "hour"},
		{5, "minute"},
		{6, "second"},
	}
	for _, item := range names {
		if m[item.idx] != "" && m[item.idx] != "0" {
			parts = append(parts, m[item.idx]+" "+item.name+"s")
		}
	}
	prefix := "+"
	if m[1] == "-" {
		prefix = "-"
	}
	res := prefix + strings.Join(parts, " ")
	if res == "+" {
		return "+0 seconds", nil
	}
	return res, nil
}

// ParseICalDateOrDuration parses an iCalendar DATE, DATE-TIME, or DURATION.
// Returns either a time.Time (with isDuration=false) or a Duration (with isDuration=true).
//
// PHP equivalent: Sabre\VObject\DateTimeParser::parse.
func ParseICalDateOrDuration(input string, loc *time.Location) (time.Time, Duration, bool, error) {
	if len(input) == 0 {
		return time.Time{}, Duration{}, false, fmt.Errorf("%w: empty date/duration value", ErrInvalidData)
	}
	if input[0] == 'P' || (len(input) >= 2 && input[0] == '-' && input[1] == 'P') {
		d, err := ParseDuration(input)
		return time.Time{}, d, true, err
	}
	if len(input) == 8 {
		t, err := ParseDate(input, loc)
		return t, Duration{}, false, err
	}
	t, err := ParseDateTime(input, loc)
	return t, Duration{}, false, err
}

func cleanVCardPart(s string) string {
	if s == "-" || s == "--" {
		return ""
	}
	return s
}

// ParseVCardDateTime parses a vCard 2.1, 3.0, or 4.0 date-time string (both
// basic and extended ISO 8601 forms, including truncated dates/times).
//
// PHP equivalent: Sabre\VObject\DateTimeParser::parseVCardDateTime.
func ParseVCardDateTime(date string) (VCardDateParts, error) {
	m := reVCardDTBasic.FindStringSubmatch(date)
	if m == nil {
		m = reVCardDTExt.FindStringSubmatch(date)
	}
	if m == nil {
		return VCardDateParts{}, fmt.Errorf("%w: Invalid vCard date-time string: %s", ErrInvalidData, date)
	}
	return VCardDateParts{
		Year:     cleanVCardPart(m[1]),
		Month:    cleanVCardPart(m[2]),
		Date:     cleanVCardPart(m[3]),
		Hour:     cleanVCardPart(m[4]),
		Minute:   cleanVCardPart(m[5]),
		Second:   cleanVCardPart(m[6]),
		Timezone: cleanVCardPart(m[7]),
	}, nil
}

// ParseVCardTime parses a vCard time string (basic or extended format).
//
// PHP equivalent: Sabre\VObject\DateTimeParser::parseVCardTime.
func ParseVCardTime(s string) (VCardTimeParts, error) {
	m := reVCardTimeBasic.FindStringSubmatch(s)
	if m == nil {
		m = reVCardTimeExt.FindStringSubmatch(s)
	}
	if m == nil {
		return VCardTimeParts{}, fmt.Errorf("%w: Invalid vCard time string: %s", ErrInvalidData, s)
	}
	return VCardTimeParts{
		Hour:     cleanVCardPart(m[1]),
		Minute:   cleanVCardPart(m[2]),
		Second:   cleanVCardPart(m[3]),
		Timezone: cleanVCardPart(m[4]),
	}, nil
}

// ParseVCardDateAndOrTime parses a strict RFC 6350 / RFC 6351 date, date-time,
// or time string used by xCard serialization.
//
// PHP equivalent: Sabre\VObject\DateTimeParser::parseVCardDateAndOrTime.
func ParseVCardDateAndOrTime(date string) (VCardDateParts, error) {
	if m := reVCardStrictDate1.FindStringSubmatch(date); m != nil {
		return VCardDateParts{Year: m[1], Month: m[2], Date: m[3]}, nil
	}
	if m := reVCardStrictDate2.FindStringSubmatch(date); m != nil {
		return VCardDateParts{Year: m[1], Month: m[2]}, nil
	}
	if m := reVCardStrictDate3.FindStringSubmatch(date); m != nil {
		return VCardDateParts{Month: m[1], Date: m[2]}, nil
	}
	if m := reVCardStrictDate4.FindStringSubmatch(date); m != nil {
		return VCardDateParts{Date: m[1]}, nil
	}
	if m := reVCardStrictDT.FindStringSubmatch(date); m != nil {
		p := VCardDateParts{
			Hour:     m[7],
			Minute:   m[8],
			Second:   m[9],
			Timezone: m[10],
		}
		if m[1] != "" {
			p.Year, p.Month, p.Date = m[1], m[2], m[3]
		} else if m[4] != "" {
			p.Month, p.Date = m[4], m[5]
		} else {
			p.Date = m[6]
		}
		return p, nil
	}
	if m := reVCardStrictTime1.FindStringSubmatch(date); m != nil {
		return VCardDateParts{Hour: m[1], Minute: m[2], Second: m[3], Timezone: m[4]}, nil
	}
	if m := reVCardStrictTime2.FindStringSubmatch(date); m != nil {
		return VCardDateParts{Minute: m[1], Second: m[2], Timezone: m[3]}, nil
	}
	if m := reVCardStrictTime3.FindStringSubmatch(date); m != nil {
		return VCardDateParts{Second: m[1], Timezone: m[2]}, nil
	}
	return VCardDateParts{}, fmt.Errorf("%w: Invalid vCard date-time string: %s", ErrInvalidData, date)
}
