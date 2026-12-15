// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxRecurInterval = 1_000_000

var (
	reByDayPart = regexp.MustCompile(`^(?i)([+\-])?([1-5])?(MO|TU|WE|TH|FR|SA|SU)$`)
	dayMap      = map[string]int{
		"SU": 0,
		"MO": 1,
		"TU": 2,
		"WE": 3,
		"TH": 4,
		"FR": 5,
		"SA": 6,
	}
)

// RRuleIterator iterates occurrences of an RFC 5545 RRULE using sabre/vobject's
// exact semantics and bounded scan limits.
//
// PHP equivalent: Sabre\VObject\Recur\RRuleIterator.
type RRuleIterator struct {
	startDate   time.Time
	currentDate time.Time
	hasCurrent  bool
	counter     int
	hourJump    int

	frequency  string
	count      *int
	interval   int
	until      *time.Time
	bySecond   []string
	byMinute   []string
	byHour     []string
	byDay      []string
	byMonthDay []int
	byYearDay  []int
	byWeekNo   []int
	byMonth    []string
	bySetPos   []int
	weekStart  string

	limits    Limits
	scanSteps int
	err       error
}

// NewRRuleIterator creates an RRuleIterator from an RRULE string and startDate.
//
// PHP equivalent: new Sabre\VObject\Recur\RRuleIterator($rrule, $startDate).
func NewRRuleIterator(rrule string, startDate time.Time, opts ...Option) (*RRuleIterator, error) {
	_, parts, err := ParseRecurString(rrule)
	if err != nil {
		return nil, err
	}
	return NewRRuleIteratorFromMap(parts, startDate, opts...)
}

// NewRRuleIteratorFromMap creates an RRuleIterator from parsed RRULE key/values.
func NewRRuleIteratorFromMap(parts map[string][]string, startDate time.Time, opts ...Option) (*RRuleIterator, error) {
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	if startDate.Location() == nil {
		startDate = startDate.UTC()
	}
	it := &RRuleIterator{
		startDate:   startDate,
		currentDate: startDate,
		hasCurrent:  true,
		interval:    1,
		weekStart:   "MO",
		limits:      cfg.limits,
	}
	if err := it.parseParts(parts); err != nil {
		return nil, err
	}
	if it.frequency == "" {
		return nil, fmt.Errorf("%w: FREQ is required in RRULE", ErrInvalidData)
	}
	return it, nil
}

func (it *RRuleIterator) parseParts(parts map[string][]string) error {
	for rawKey, vals := range parts {
		key := strings.ToUpper(rawKey)
		first := ""
		if len(vals) > 0 {
			first = vals[0]
		}
		switch key {
		case "FREQ":
			v := strings.ToLower(first)
			switch v {
			case "secondly", "minutely", "hourly", "daily", "weekly", "monthly", "yearly":
				it.frequency = v
			default:
				return fmt.Errorf("%w: Unknown value for FREQ=%s", ErrInvalidData, strings.ToUpper(v))
			}

		case "UNTIL":
			u, _, isDur, err := ParseICalDateOrDuration(first, it.startDate.Location())
			if err != nil || isDur {
				return fmt.Errorf("%w: invalid UNTIL in RRULE: %s", ErrInvalidData, first)
			}
			// Sabre quirk: if UNTIL < startDate, clamp UNTIL = startDate so 1 instance is yielded.
			if u.Before(it.startDate) {
				u = it.startDate
			}
			it.until = &u

		case "INTERVAL":
			n, err := strconv.Atoi(first)
			if err != nil || n < 1 || n > maxRecurInterval {
				return fmt.Errorf("%w: INTERVAL in RRULE must be a positive integer", ErrInvalidData)
			}
			it.interval = n

		case "COUNT":
			n, err := strconv.Atoi(first)
			if err != nil || n < 1 {
				return fmt.Errorf("%w: COUNT in RRULE must be a positive integer", ErrInvalidData)
			}
			it.count = &n

		case "BYSECOND":
			seen := make(map[int]struct{}, len(vals))
			it.bySecond = make([]string, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 60 {
					return fmt.Errorf("%w: BYSECOND in RRULE must have value(s) between 0 and 60", ErrInvalidData)
				}
				if _, ok := seen[n]; !ok {
					seen[n] = struct{}{}
					it.bySecond = append(it.bySecond, strconv.Itoa(n))
				}
			}

		case "BYMINUTE":
			seen := make(map[int]struct{}, len(vals))
			it.byMinute = make([]string, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 59 {
					return fmt.Errorf("%w: BYMINUTE in RRULE must have value(s) between 0 and 59", ErrInvalidData)
				}
				if _, ok := seen[n]; !ok {
					seen[n] = struct{}{}
					it.byMinute = append(it.byMinute, strconv.Itoa(n))
				}
			}

		case "BYHOUR":
			seen := make(map[int]struct{}, len(vals))
			it.byHour = make([]string, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n > 23 {
					return fmt.Errorf("%w: BYHOUR in RRULE must have value(s) between 0 and 23", ErrInvalidData)
				}
				if _, ok := seen[n]; !ok {
					seen[n] = struct{}{}
					it.byHour = append(it.byHour, strconv.Itoa(n))
				}
			}

		case "BYDAY":
			seen := make(map[string]struct{}, len(vals))
			it.byDay = make([]string, 0, len(vals))
			for _, part := range vals {
				if !reByDayPart.MatchString(part) {
					return fmt.Errorf("%w: Invalid part in BYDAY clause: %s", ErrInvalidData, part)
				}
				up := strings.ToUpper(part)
				if _, ok := seen[up]; !ok {
					seen[up] = struct{}{}
					it.byDay = append(it.byDay, up)
				}
			}

		case "BYMONTHDAY":
			seen := make(map[int]struct{}, len(vals))
			it.byMonthDay = make([]int, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < -31 || n == 0 || n > 31 {
					return fmt.Errorf("%w: invalid BYMONTHDAY value: %s", ErrInvalidData, v)
				}
				if _, ok := seen[n]; !ok {
					seen[n] = struct{}{}
					it.byMonthDay = append(it.byMonthDay, n)
				}
			}

		case "BYYEARDAY":
			seen := make(map[int]struct{}, len(vals))
			it.byYearDay = make([]int, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < -366 || n == 0 || n > 366 {
					return fmt.Errorf("%w: BYYEARDAY in RRULE must have value(s) from 1 to 366, or -366 to -1", ErrInvalidData)
				}
				if _, ok := seen[n]; !ok {
					seen[n] = struct{}{}
					it.byYearDay = append(it.byYearDay, n)
				}
			}

		case "BYWEEKNO":
			seen := make(map[int]struct{}, len(vals))
			it.byWeekNo = make([]int, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < -53 || n == 0 || n > 53 {
					return fmt.Errorf("%w: BYWEEKNO in RRULE must have value(s) from 1 to 53, or -53 to -1", ErrInvalidData)
				}
				if _, ok := seen[n]; !ok {
					seen[n] = struct{}{}
					it.byWeekNo = append(it.byWeekNo, n)
				}
			}

		case "BYMONTH":
			seen := make(map[int]struct{}, len(vals))
			it.byMonth = make([]string, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 || n > 12 {
					return fmt.Errorf("%w: BYMONTH in RRULE must have value(s) between 1 and 12", ErrInvalidData)
				}
				if _, ok := seen[n]; !ok {
					seen[n] = struct{}{}
					it.byMonth = append(it.byMonth, strconv.Itoa(n))
				}
			}

		case "BYSETPOS":
			seen := make(map[int]struct{}, len(vals))
			it.bySetPos = make([]int, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < -366 || n == 0 || n > 366 {
					return fmt.Errorf("%w: invalid BYSETPOS value: %s", ErrInvalidData, v)
				}
				if _, ok := seen[n]; !ok {
					seen[n] = struct{}{}
					it.bySetPos = append(it.bySetPos, n)
				}
			}

		case "WKST":
			ws := strings.ToUpper(first)
			if _, ok := dayMap[ws]; !ok {
				return fmt.Errorf("%w: invalid WKST value: %s", ErrInvalidData, first)
			}
			it.weekStart = ws

		default:
			return fmt.Errorf("%w: Not supported: %s", ErrInvalidData, key)
		}
	}
	return nil
}

// Valid reports whether the iterator currently points to a valid occurrence.
func (it *RRuleIterator) Valid() bool {
	if it == nil || it.err != nil || !it.hasCurrent {
		return false
	}
	if it.count != nil {
		return it.counter < *it.count
	}
	if it.until != nil {
		return !it.currentDate.After(*it.until)
	}
	return true
}

// Current returns the current occurrence (or zero time if not Valid).
func (it *RRuleIterator) Current() time.Time {
	if !it.Valid() {
		return time.Time{}
	}
	return it.currentDate
}

// Key returns the 0-based index of the current occurrence.
func (it *RRuleIterator) Key() int {
	return it.counter
}

// Err returns any resource-limit error encountered while advancing.
func (it *RRuleIterator) Err() error {
	return it.err
}

// IsInfinite reports whether the RRULE has neither COUNT nor UNTIL.
func (it *RRuleIterator) IsInfinite() bool {
	return it.count == nil && it.until == nil
}

// Rewind resets the iterator to the initial startDate.
func (it *RRuleIterator) Rewind() {
	it.currentDate = it.startDate
	it.hasCurrent = true
	it.counter = 0
	it.scanSteps = 0
	it.err = nil
}

// FastForward advances the iterator until Current() >= dt or !Valid().
func (it *RRuleIterator) FastForward(dt time.Time) {
	for it.Valid() && it.currentDate.Before(dt) {
		it.Next()
	}
}

// Next advances to the next occurrence.
func (it *RRuleIterator) Next() {
	if !it.hasCurrent || it.err != nil {
		return
	}
	// If COUNT is already satisfied by the current occurrence, exhaust cleanly
	// without charging scan budget or searching for an unnecessary next date.
	if it.count != nil && it.counter+1 >= *it.count {
		it.counter++
		it.hasCurrent = false
		return
	}
	if !it.checkScanBudget() {
		return
	}
	prev := it.currentDate
	switch it.frequency {
	case "secondly":
		it.nextSecondly()
	case "minutely":
		it.nextMinutely()
	case "hourly":
		it.nextHourly()
	case "daily":
		it.nextDaily()
	case "weekly":
		it.nextWeekly()
	case "monthly":
		it.nextMonthly()
	case "yearly":
		it.nextYearly()
	default:
		it.hasCurrent = false
		it.err = fmt.Errorf("%w: unsupported FREQ=%s", ErrInvalidData, it.frequency)
		return
	}
	if it.hasCurrent && it.err == nil && !it.currentDate.After(prev) {
		it.hasCurrent = false
		it.err = fmt.Errorf("%w: RRULE failed to advance past %s", ErrInvalidData, prev.Format(time.RFC3339))
		return
	}
	it.counter++
}

func (it *RRuleIterator) nextSecondly() {
	if int64(it.interval) > math.MaxInt64/int64(time.Second) {
		it.hasCurrent = false
		return
	}
	next := it.currentDate.Add(time.Duration(it.interval) * time.Second)
	if !next.After(it.currentDate) || next.Unix() > DateUpperLimit {
		it.hasCurrent = false
		return
	}
	it.currentDate = next
}

func (it *RRuleIterator) nextMinutely() {
	if int64(it.interval) > math.MaxInt64/int64(time.Minute) {
		it.hasCurrent = false
		return
	}
	next := it.currentDate.Add(time.Duration(it.interval) * time.Minute)
	if !next.After(it.currentDate) || next.Unix() > DateUpperLimit {
		it.hasCurrent = false
		return
	}
	it.currentDate = next
}

func (it *RRuleIterator) checkScanBudget() bool {
	it.scanSteps++
	if it.scanSteps > it.limits.MaxRecurrenceScanSteps {
		it.hasCurrent = false
		it.err = fmt.Errorf("%w: RRULE scan exceeded MaxRecurrenceScanSteps (%d)", ErrLimitExceeded, it.limits.MaxRecurrenceScanSteps)
		return false
	}
	return true
}

func wallDate(year int, month time.Month, day, hour, minute, sec int, loc *time.Location) time.Time {
	return time.Date(year, month, day, hour, minute, sec, 0, loc).In(loc)
}

func (it *RRuleIterator) advanceWallDate(addYears, addMonths, addDays int) {
	sh, sm, ss := it.startDate.Clock()
	y, m, d := it.currentDate.Date()
	if y+addYears > 9999 || y+addYears < 1 {
		it.hasCurrent = false
		return
	}
	next := wallDate(y+addYears, m+time.Month(addMonths), d+addDays, sh, sm, ss, it.currentDate.Location())
	if next.Year() > 9999 || next.Unix() > DateUpperLimit {
		it.hasCurrent = false
		return
	}
	it.currentDate = next
}

func (it *RRuleIterator) nextHourly() {
	if int64(it.interval) > math.MaxInt64/int64(time.Hour) {
		it.hasCurrent = false
		return
	}
	prev := it.currentDate
	it.currentDate = it.currentDate.Add(time.Duration(it.interval) * time.Hour)
	if it.hourJump == 0 {
		if it.interval > 1 {
			expected := (prev.Hour() + it.interval) % 24
			actual := it.currentDate.Hour()
			if actual > expected {
				it.hourJump = actual - expected
			}
		}
	} else {
		it.currentDate = it.currentDate.Add(-time.Duration(it.hourJump) * time.Hour)
		it.hourJump = 0
	}
	if !it.currentDate.After(prev) || it.currentDate.Unix() > DateUpperLimit {
		it.hasCurrent = false
	}
}

func (it *RRuleIterator) nextDaily() {
	if len(it.byHour) == 0 && len(it.byDay) == 0 {
		it.advanceWallDate(0, 0, it.interval)
		if it.currentDate.Unix() > DateUpperLimit {
			it.hasCurrent = false
		}
		return
	}
	recDays := it.byDayNumbers()
	for {
		if !it.checkScanBudget() {
			return
		}
		if len(it.byHour) > 0 {
			if it.currentDate.Hour() == 23 {
				if it.interval > 1 {
					y, m, d := it.currentDate.Date()
					h, mi, s := it.currentDate.Clock()
					it.currentDate = wallDate(y, m, d+it.interval-1, h, mi, s, it.currentDate.Location())
				}
			}
			it.currentDate = it.currentDate.Add(time.Hour)
		} else {
			y, m, d := it.currentDate.Date()
			h, mi, s := it.currentDate.Clock()
			it.currentDate = wallDate(y, m, d+it.interval, h, mi, s, it.currentDate.Location())
		}

		if it.currentDate.Unix() > DateUpperLimit {
			it.hasCurrent = false
			return
		}
		curMonth := strconv.Itoa(int(it.currentDate.Month()))
		curDay := int(it.currentDate.Weekday())
		curHour := strconv.Itoa(it.currentDate.Hour())
		if (len(it.byDay) == 0 || containsInt(recDays, curDay)) &&
			(len(it.byHour) == 0 || containsStr(it.byHour, curHour)) &&
			(len(it.byMonth) == 0 || containsStr(it.byMonth, curMonth)) {
			return
		}
	}
}

func (it *RRuleIterator) nextWeekly() {
	if len(it.byHour) == 0 && len(it.byDay) == 0 {
		it.advanceWallDate(0, 0, it.interval*7)
		if it.currentDate.Unix() > DateUpperLimit {
			it.hasCurrent = false
		}
		return
	}
	recDays := it.byDayNumbers()
	firstDay := dayMap[it.weekStart]
	for {
		if !it.checkScanBudget() {
			return
		}
		if len(it.byHour) > 0 {
			it.currentDate = it.currentDate.Add(time.Hour)
		} else {
			it.advanceWallDate(0, 0, 1)
		}
		if it.currentDate.Unix() > DateUpperLimit {
			it.hasCurrent = false
			return
		}
		curDay := int(it.currentDate.Weekday())
		curHour := it.currentDate.Hour()
		if curDay == firstDay && (len(it.byHour) == 0 || curHour == 0) {
			if it.interval > 1 {
				y, m, d := it.currentDate.Date()
				h, mi, s := it.currentDate.Clock()
				it.currentDate = wallDate(y, m, d+(it.interval-1)*7, h, mi, s, it.currentDate.Location())
			}
			// Adjust back to weekStart if DST/rollover shifted weekday.
			for int(it.currentDate.Weekday()) != firstDay {
				y, m, d := it.currentDate.Date()
				h, mi, s := it.currentDate.Clock()
				it.currentDate = wallDate(y, m, d-1, h, mi, s, it.currentDate.Location())
			}
			curDay = int(it.currentDate.Weekday())
			curHour = it.currentDate.Hour()
		}
		if (len(it.byDay) == 0 || containsInt(recDays, curDay)) &&
			(len(it.byHour) == 0 || containsStr(it.byHour, strconv.Itoa(curHour))) {
			return
		}
	}
}

func (it *RRuleIterator) nextMonthly() {
	sh, sm, ss := it.startDate.Clock()
	curDay := it.currentDate.Day()
	loc := it.currentDate.Location()

	if len(it.byMonthDay) == 0 && len(it.byDay) == 0 {
		if curDay < 29 {
			it.advanceWallDate(0, it.interval, 0)
		} else {
			y, m, _ := it.currentDate.Date()
			for inc := 1; ; inc++ {
				if !it.checkScanBudget() {
					return
				}
				if int64(it.interval)*int64(inc) > 120_000 {
					it.hasCurrent = false
					return
				}
				cand := wallDate(y, m+time.Month(it.interval*inc), curDay, sh, sm, ss, loc)
				if cand.Year() > 9999 || cand.Unix() > DateUpperLimit {
					it.hasCurrent = false
					return
				}
				if cand.Day() == curDay {
					it.currentDate = cand
					return
				}
			}
		}
		if it.currentDate.Unix() > DateUpperLimit {
			it.hasCurrent = false
		}
		return
	}

	selected := -1
	for {
		if !it.checkScanBudget() {
			return
		}
		occs := it.getMonthlyOccurrences()
		found := false
		for _, occ := range occs {
			if occ > curDay {
				selected = occ
				found = true
				break
			}
		}
		if found {
			break
		}
		y, m, _ := it.currentDate.Date()
		h, mi, s := it.currentDate.Clock()
		it.currentDate = wallDate(y, m+time.Month(it.interval), 1, h, mi, s, loc)
		curDay = 0
		if it.until != nil && it.currentDate.Unix() >= it.until.Unix() {
			return
		}
		if it.currentDate.Unix() > DateUpperLimit {
			it.hasCurrent = false
			return
		}
	}
	y, m, _ := it.currentDate.Date()
	it.currentDate = wallDate(y, m, selected, sh, sm, ss, loc)
}

func (it *RRuleIterator) nextYearly() {
	sh, sm, ss := it.startDate.Clock()
	loc := it.currentDate.Location()
	curY, curM, curD := it.currentDate.Date()

	if len(it.byMonth) == 0 {
		// Leap day Feb 29 special case.
		if curM == time.February && curD == 29 {
			for inc := 1; ; inc++ {
				if !it.checkScanBudget() {
					return
				}
				if int64(it.interval)*int64(inc) > int64(9999-curY) {
					it.hasCurrent = false
					return
				}
				cand := wallDate(curY+it.interval*inc, time.February, 29, sh, sm, ss, loc)
				if cand.Unix() > DateUpperLimit {
					it.hasCurrent = false
					return
				}
				if cand.Month() == time.February {
					it.currentDate = cand
					return
				}
			}
		}

		if len(it.byWeekNo) > 0 {
			var dayOffsets []int
			if len(it.byDay) > 0 {
				seenOff := make(map[int]struct{}, 7)
				for _, d := range it.byDay {
					off := dayMap[d[len(d)-2:]]
					if off == 0 {
						off = 7
					}
					if _, ok := seenOff[off]; !ok {
						seenOff[off] = struct{}{}
						dayOffsets = append(dayOffsets, off)
					}
				}
			} else {
				dayOffsets = []int{1}
			}
			year := curY
			for {
				if !it.checkScanBudget() {
					return
				}
				var best time.Time
				hasBest := false
				for _, wn := range it.byWeekNo {
					for _, off := range dayOffsets {
						if !it.checkScanBudget() {
							return
						}
						cand := isoWeekDate(year, wn, off, sh, sm, ss, loc)
						if cand.After(it.currentDate) && (!hasBest || cand.Before(best)) {
							best = cand
							hasBest = true
						}
					}
				}
				if hasBest {
					it.currentDate = best
					if it.currentDate.Unix() > DateUpperLimit {
						it.hasCurrent = false
					}
					return
				}
				if year > 9999-it.interval {
					it.hasCurrent = false
					return
				}
				year += it.interval
			}
		}

		if len(it.byYearDay) > 0 {
			var allowedDay [8]bool
			if len(it.byDay) > 0 {
				for _, d := range it.byDay {
					off := dayMap[d[len(d)-2:]]
					if off == 0 {
						off = 7
					}
					allowedDay[off] = true
				}
			} else {
				for i := 1; i <= 7; i++ {
					allowedDay[i] = true
				}
			}
			year := curY
			for {
				if !it.checkScanBudget() {
					return
				}
				var best time.Time
				hasBest := false
				for _, yd := range it.byYearDay {
					if !it.checkScanBudget() {
						return
					}
					var cand time.Time
					if yd > 0 {
						cand = wallDate(year, time.January, 1+(yd-1), sh, sm, ss, loc)
					} else {
						cand = wallDate(year, time.December, 31+(yd+1), sh, sm, ss, loc)
					}
					isoWD := int(cand.Weekday())
					if isoWD == 0 {
						isoWD = 7
					}
					if cand.After(it.currentDate) && allowedDay[isoWD] && (!hasBest || cand.Before(best)) {
						best = cand
						hasBest = true
					}
				}
				if hasBest {
					it.currentDate = best
					if it.currentDate.Unix() > DateUpperLimit {
						it.hasCurrent = false
					}
					return
				}
				if year > 9999-it.interval {
					it.hasCurrent = false
					return
				}
				year += it.interval
			}
		}

		it.advanceWallDate(it.interval, 0, 0)
		if it.currentDate.Unix() > DateUpperLimit {
			it.hasCurrent = false
		}
		return
	}

	// BYMONTH is set.
	monthNum := int(curM)
	year := curY
	day := curD
	advancedToNewMonth := false

	if len(it.byDay) > 0 || len(it.byMonthDay) > 0 {
		selected := -1
		for {
			if !it.checkScanBudget() {
				return
			}
			occs := it.getMonthlyOccurrences()
			found := false
			for _, occ := range occs {
				if occ > day || advancedToNewMonth {
					if containsStr(it.byMonth, strconv.Itoa(monthNum)) {
						selected = occ
						found = true
						break
					}
				}
			}
			if found {
				break
			}
			day = 1
			advancedToNewMonth = true
			for {
				if !it.checkScanBudget() {
					return
				}
				monthNum++
				if monthNum > 12 {
					if year > 9999-it.interval {
						it.hasCurrent = false
						return
					}
					year += it.interval
					monthNum = 1
				}
				if containsStr(it.byMonth, strconv.Itoa(monthNum)) {
					break
				}
			}
			it.currentDate = wallDate(year, time.Month(monthNum), day, sh, sm, ss, loc)
			if it.currentDate.Unix() > DateUpperLimit {
				it.hasCurrent = false
				return
			}
		}
		it.currentDate = wallDate(year, time.Month(monthNum), selected, sh, sm, ss, loc)
		return
	}

	// Only BYMONTH (no BYDAY / BYMONTHDAY).
	for {
		if !it.checkScanBudget() {
			return
		}
		monthNum++
		if monthNum > 12 {
			if year > 9999-it.interval {
				it.hasCurrent = false
				return
			}
			year += it.interval
			monthNum = 1
		}
		if containsStr(it.byMonth, strconv.Itoa(monthNum)) {
			break
		}
	}
	it.currentDate = wallDate(year, time.Month(monthNum), day, sh, sm, ss, loc)
	if it.currentDate.Unix() > DateUpperLimit {
		it.hasCurrent = false
	}
}

// isoWeekDate matches PHP's DateTimeImmutable::setISODate(year, week, dayOfWeek).
func isoWeekDate(year, week, dayOffset, hour, minute, sec int, loc *time.Location) time.Time {
	// Jan 4 is always in ISO week 1.
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
	wd := int(jan4.Weekday())
	if wd == 0 {
		wd = 7
	}
	// Monday of ISO week 1
	week1Mon := jan4.AddDate(0, 0, -(wd - 1))
	target := week1Mon.AddDate(0, 0, (week-1)*7+(dayOffset-1))
	return wallDate(target.Year(), target.Month(), target.Day(), hour, minute, sec, loc)
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func (it *RRuleIterator) getMonthlyOccurrences() []int {
	y, m, _ := it.currentDate.Date()
	dim := daysInMonth(y, m)

	var byDayMask [32]bool
	if len(it.byDay) > 0 {
		for _, daySpec := range it.byDay {
			wd := dayMap[daySpec[len(daySpec)-2:]]
			var hits [6]int
			hitCount := 0
			for d := 1; d <= dim; d++ {
				if int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Weekday()) == wd {
					hits[hitCount] = d
					hitCount++
				}
			}
			if len(daySpec) > 2 {
				off, _ := strconv.Atoi(daySpec[:len(daySpec)-2])
				if off > 0 {
					if off-1 < hitCount {
						byDayMask[hits[off-1]] = true
					}
				} else if off < 0 {
					idx := hitCount + off
					if idx >= 0 && idx < hitCount {
						byDayMask[hits[idx]] = true
					}
				}
			} else {
				for i := 0; i < hitCount; i++ {
					byDayMask[hits[i]] = true
				}
			}
		}
	}

	var byMonthDayMask [32]bool
	if len(it.byMonthDay) > 0 {
		for _, md := range it.byMonthDay {
			if md > dim || md < -dim {
				continue
			}
			if md > 0 {
				byMonthDayMask[md] = true
			} else {
				byMonthDayMask[dim+1+md] = true
			}
		}
	}

	result := make([]int, 0, dim)
	switch {
	case len(it.byMonthDay) > 0 && len(it.byDay) > 0:
		for d := 1; d <= dim; d++ {
			if byDayMask[d] && byMonthDayMask[d] {
				result = append(result, d)
			}
		}
	case len(it.byMonthDay) > 0:
		for d := 1; d <= dim; d++ {
			if byMonthDayMask[d] {
				result = append(result, d)
			}
		}
	default:
		for d := 1; d <= dim; d++ {
			if byDayMask[d] {
				result = append(result, d)
			}
		}
	}

	if len(it.bySetPos) == 0 {
		return result
	}

	var filtered []int
	for _, sp := range it.bySetPos {
		pos := sp
		if pos < 0 {
			pos = len(result) + (pos + 1)
		}
		if pos >= 1 && pos <= len(result) {
			filtered = append(filtered, result[pos-1])
		}
	}
	sort.Ints(filtered)
	return filtered
}

func (it *RRuleIterator) byDayNumbers() []int {
	out := make([]int, 0, len(it.byDay))
	for _, d := range it.byDay {
		out = append(out, dayMap[d[len(d)-2:]])
	}
	return out
}

func containsInt(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func containsStr(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

// --- RDateIterator ---

type recurSource interface {
	Valid() bool
	Current() time.Time
	Next()
	Rewind()
	IsInfinite() bool
	Err() error
}

// RDateIterator iterates startDate followed by explicit RDATE values.
//
// PHP equivalent: Sabre\VObject\Recur\RDateIterator.
type RDateIterator struct {
	startDate   time.Time
	dates       []string
	currentDate time.Time
	counter     int
	err         error
}

// NewRDateIterator creates an RDateIterator from RDATE values and startDate.
func NewRDateIterator(dates []string, startDate time.Time) *RDateIterator {
	return &RDateIterator{
		startDate:   startDate,
		dates:       append([]string(nil), dates...),
		currentDate: startDate,
	}
}

// Valid reports whether the iterator points to a valid date.
func (it *RDateIterator) Valid() bool {
	return it != nil && it.err == nil && it.counter <= len(it.dates)
}

// Current returns the current occurrence.
func (it *RDateIterator) Current() time.Time {
	if !it.Valid() {
		return time.Time{}
	}
	return it.currentDate
}

// Key returns the 0-based index.
func (it *RDateIterator) Key() int {
	return it.counter
}

// Err returns any parse error encountered while advancing.
func (it *RDateIterator) Err() error {
	return it.err
}

// IsInfinite always returns false for RDateIterator.
func (it *RDateIterator) IsInfinite() bool {
	return false
}

// Rewind resets the iterator to startDate.
func (it *RDateIterator) Rewind() {
	it.currentDate = it.startDate
	it.counter = 0
	it.err = nil
}

// Next advances to the next RDATE value.
func (it *RDateIterator) Next() {
	it.counter++
	if !it.Valid() {
		return
	}
	t, _, isDur, err := ParseICalDateOrDuration(it.dates[it.counter-1], it.startDate.Location())
	if err != nil || isDur {
		it.err = fmt.Errorf("%w: invalid RDATE value: %s", ErrInvalidData, it.dates[it.counter-1])
		return
	}
	it.currentDate = t
}

// FastForward advances until Current() >= dt or !Valid().
func (it *RDateIterator) FastForward(dt time.Time) {
	for it.Valid() && it.currentDate.Before(dt) {
		it.Next()
	}
}

// --- EventIterator ---

// EventIterator expands a recurring VEVENT (with optional RRULE, RDATE, EXDATE,
// and RECURRENCE-ID override components) into concrete event occurrences.
//
// PHP equivalent: Sabre\VObject\Recur\EventIterator.
type EventIterator struct {
	timeZone      *time.Location
	sourceCal     *Component
	masterEvent   *Component
	overrides     []*Component
	exceptions    map[int64]bool
	startDate     time.Time
	allDay        bool
	eventDuration time.Duration
	recurIter     recurSource

	overrideIndex  []overrideSlot
	currentDate    time.Time
	hasCurrent     bool
	nextDate       time.Time
	hasNextDate    bool
	currentOveride *Component
	counter        int
	scanSteps      int
	limits         Limits
	err            error
}

type overrideSlot struct {
	ts  int64
	idx int
}

// NewEventIterator constructs an EventIterator for the event with uid in cal.
//
// PHP equivalent: new Sabre\VObject\Recur\EventIterator($vcalendar, $uid, $timeZone).
func NewEventIterator(cal *VCalendar, uid string, loc *time.Location, opts ...Option) (*EventIterator, error) {
	if cal == nil || cal.Component == nil {
		return nil, fmt.Errorf("%w: nil calendar", ErrInvalidArgument)
	}
	if uid == "" {
		return nil, fmt.Errorf("%w: The UID argument is required when passing a VCalendar", ErrInvalidArgument)
	}
	if len(cal.SelectComponents("VEVENT")) == 0 {
		return nil, fmt.Errorf("%w: Could not find events in calendar", ErrInvalidArgument)
	}
	var events []*Component
	for _, comp := range cal.GetByUID(uid) {
		if comp.Name == "VEVENT" {
			events = append(events, comp)
		}
	}
	if len(events) == 0 {
		return nil, fmt.Errorf("%w: Could not find event with UID %s", ErrInvalidArgument, uid)
	}
	return newEventIteratorFromEvents(cal.Component, events, loc, opts...)
}

// NewEventIteratorFromEvents constructs an EventIterator from one or more
// VEVENT components sharing a UID (master and/or RECURRENCE-ID overrides).
func NewEventIteratorFromEvents(events []*Component, loc *time.Location, opts ...Option) (*EventIterator, error) {
	var srcCal *Component
	for _, ev := range events {
		if ev != nil && ev.root != nil {
			srcCal = ev.root
			break
		}
	}
	return newEventIteratorFromEvents(srcCal, events, loc, opts...)
}

func newEventIteratorFromEvents(sourceCal *Component, events []*Component, loc *time.Location, opts ...Option) (*EventIterator, error) {
	it, _, err := newEventIteratorWithSteps(sourceCal, events, loc, opts...)
	return it, err
}

func newEventIteratorWithSteps(sourceCal *Component, events []*Component, loc *time.Location, opts ...Option) (*EventIterator, int, error) {
	if len(events) == 0 {
		return nil, 0, fmt.Errorf("%w: no VEVENT components provided", ErrInvalidArgument)
	}
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, 0, err
	}
	if !cfg.limitsSet && sourceCal != nil && sourceCal.limits.MaxRecurrences > 0 {
		cfg.limits = sourceCal.limits
	}
	if loc == nil {
		if cfg.defaultLocationSet && cfg.defaultLocation != nil {
			loc = cfg.defaultLocation
		} else if sourceCal != nil && sourceCal.defaultLoc != nil {
			loc = sourceCal.defaultLoc
		} else {
			loc = time.UTC
		}
	}

	it := &EventIterator{
		timeZone:   loc,
		sourceCal:  sourceCal,
		exceptions: make(map[int64]bool),
		limits:     cfg.limits,
	}

	for _, ev := range events {
		if ev == nil {
			continue
		}
		if recID := ev.GetProperty("RECURRENCE-ID"); recID != nil {
			dt, err := recID.dateTimeWithCalendar(loc, sourceCal)
			if err != nil {
				return nil, 0, err
			}
			it.exceptions[dt.Unix()] = true
			it.overrides = append(it.overrides, ev)
		} else {
			it.masterEvent = ev
		}
	}

	if it.masterEvent == nil {
		if len(it.overrides) == 0 {
			return nil, 0, fmt.Errorf("%w: no master or overridden event found", ErrInvalidArgument)
		}
		it.masterEvent = it.overrides[0]
		it.overrides = it.overrides[1:]
	}

	dtStartProp := it.masterEvent.GetProperty("DTSTART")
	if dtStartProp == nil {
		return nil, 0, fmt.Errorf("%w: VEVENT is missing DTSTART", ErrInvalidData)
	}
	startDate, err := dtStartProp.dateTimeWithCalendar(loc, sourceCal)
	if err != nil {
		return nil, 0, err
	}
	it.startDate = startDate
	it.allDay = !dtStartProp.HasTime()

	for _, exProp := range it.masterEvent.SelectProperties("EXDATE") {
		dts, err := exProp.dateTimesWithCalendar(loc, sourceCal)
		if err != nil {
			return nil, 0, err
		}
		for _, dt := range dts {
			it.exceptions[dt.Unix()] = true
		}
	}

	// Compute fixed event duration in seconds (matching sabre/vobject),
	// guarding against time.Duration int64 overflow.
	if dtEndProp := it.masterEvent.GetProperty("DTEND"); dtEndProp != nil {
		endDate, err := dtEndProp.dateTimeWithCalendar(loc, sourceCal)
		if err != nil {
			return nil, 0, err
		}
		diffSec := endDate.Unix() - startDate.Unix()
		if diffSec > maxDurationSeconds || diffSec < -maxDurationSeconds {
			return nil, 0, fmt.Errorf("%w: event duration exceeds representable range", ErrInvalidData)
		}
		it.eventDuration = time.Duration(diffSec) * time.Second
	} else if durProp := it.masterEvent.GetProperty("DURATION"); durProp != nil {
		d, err := durProp.Duration()
		if err != nil {
			return nil, 0, err
		}
		endDate := d.AddTo(startDate)
		diffSec := endDate.Unix() - startDate.Unix()
		if diffSec > maxDurationSeconds || diffSec < -maxDurationSeconds {
			return nil, 0, fmt.Errorf("%w: event duration exceeds representable range", ErrInvalidData)
		}
		it.eventDuration = time.Duration(diffSec) * time.Second
	} else if it.allDay {
		it.eventDuration = 24 * time.Hour
	} else {
		it.eventDuration = 0
	}

	// RDATE takes precedence over RRULE (matching sabre/vobject).
	if rdateProps := it.masterEvent.SelectProperties("RDATE"); len(rdateProps) > 0 {
		var rdates []string
		for _, rp := range rdateProps {
			rdates = append(rdates, rp.Parts()...)
		}
		it.recurIter = NewRDateIterator(rdates, startDate)
	} else if rruleProp := it.masterEvent.GetProperty("RRULE"); rruleProp != nil {
		rr, err := NewRRuleIteratorFromMap(rruleProp.RecurParts(), startDate, WithLimits(cfg.limits))
		if err != nil {
			return nil, 0, err
		}
		it.recurIter = rr
	} else {
		rr, err := NewRRuleIterator("FREQ=DAILY;COUNT=1", startDate, WithLimits(cfg.limits))
		if err != nil {
			return nil, 0, err
		}
		it.recurIter = rr
	}

	it.Rewind()
	used := it.usedScanSteps()
	if it.err != nil {
		return nil, used, it.err
	}
	if !it.Valid() {
		return nil, used, ErrNoInstances
	}
	return it, used, nil
}

func (it *EventIterator) usedScanSteps() int {
	used := it.scanSteps
	if rr, ok := it.recurIter.(*RRuleIterator); ok && rr.scanSteps > used {
		used = rr.scanSteps
	}
	return used
}

// Rewind resets the EventIterator to the first occurrence.
func (it *EventIterator) Rewind() {
	it.recurIter.Rewind()
	it.overrideIndex = it.overrideIndex[:0]
	for idx, ov := range it.overrides {
		dtProp := ov.GetProperty("DTSTART")
		if dtProp == nil {
			continue
		}
		dt, err := dtProp.dateTimeWithCalendar(it.timeZone, it.sourceCal)
		if err != nil {
			continue
		}
		it.overrideIndex = append(it.overrideIndex, overrideSlot{ts: dt.Unix(), idx: idx})
	}
	// Sort ascending so index 0 is always the earliest override.
	sort.SliceStable(it.overrideIndex, func(i, j int) bool {
		return it.overrideIndex[i].ts < it.overrideIndex[j].ts
	})

	it.counter = 0
	it.scanSteps = 0
	it.hasNextDate = false
	it.currentOveride = nil
	it.currentDate = it.startDate
	it.hasCurrent = true
	it.err = nil
	it.Next()
}

// Next advances the EventIterator to the next occurrence.
func (it *EventIterator) Next() {
	if it.err != nil {
		return
	}
	it.currentOveride = nil
	it.counter++

	if it.counter > it.limits.MaxRecurrences {
		it.hasCurrent = false
		it.err = ErrMaxInstancesExceeded
		return
	}

	var cand time.Time
	hasCand := false
	if it.hasNextDate {
		cand = it.nextDate
		hasCand = true
		it.hasNextDate = false
	} else {
		for it.recurIter.Valid() {
			it.scanSteps++
			if it.scanSteps > it.limits.MaxRecurrenceScanSteps {
				it.hasCurrent = false
				it.err = fmt.Errorf("%w: event recurrence scan exceeded MaxRecurrenceScanSteps (%d)", ErrLimitExceeded, it.limits.MaxRecurrenceScanSteps)
				return
			}
			cur := it.recurIter.Current()
			it.recurIter.Next()
			if err := it.recurIter.Err(); err != nil {
				it.hasCurrent = false
				it.err = err
				return
			}
			if !it.exceptions[cur.Unix()] {
				cand = cur
				hasCand = true
				break
			}
		}
		if err := it.recurIter.Err(); err != nil {
			it.hasCurrent = false
			it.err = err
			return
		}
	}

	if len(it.overrideIndex) > 0 {
		earliest := it.overrideIndex[0]
		if !hasCand || earliest.ts < cand.Unix() {
			it.overrideIndex = it.overrideIndex[1:]
			ov := it.overrides[earliest.idx]
			it.currentOveride = ov
			if hasCand {
				it.nextDate = cand
				it.hasNextDate = true
			}
			dt, err := ov.GetProperty("DTSTART").dateTimeWithCalendar(it.timeZone, it.sourceCal)
			if err != nil {
				it.hasCurrent = false
				it.err = err
				return
			}
			it.currentDate = dt
			it.hasCurrent = true
			return
		}
	}

	if hasCand {
		it.currentDate = cand
		it.hasCurrent = true
	} else {
		it.hasCurrent = false
	}
}

// Valid reports whether the EventIterator points to a valid occurrence.
func (it *EventIterator) Valid() bool {
	if it == nil || it.err != nil {
		return false
	}
	if it.counter > it.limits.MaxRecurrences {
		it.err = ErrMaxInstancesExceeded
		return false
	}
	return it.hasCurrent
}

// Err returns ErrMaxInstancesExceeded or any scan/parse error encountered.
func (it *EventIterator) Err() error {
	return it.err
}

// Key returns the 0-based index of the current occurrence.
func (it *EventIterator) Key() int {
	return it.counter - 1
}

// Current returns the start time of the current occurrence.
func (it *EventIterator) Current() time.Time {
	return it.DTStart()
}

// DTStart returns the start time of the current occurrence.
//
// PHP equivalent: Sabre\VObject\Recur\EventIterator::getDtStart.
func (it *EventIterator) DTStart() time.Time {
	if !it.Valid() {
		return time.Time{}
	}
	return it.currentDate
}

// DTEnd returns the end time of the current occurrence.
//
// PHP equivalent: Sabre\VObject\Recur\EventIterator::getDtEnd.
func (it *EventIterator) DTEnd() time.Time {
	if !it.Valid() {
		return time.Time{}
	}
	if it.currentOveride != nil {
		if endProp := it.currentOveride.GetProperty("DTEND"); endProp != nil {
			if dt, err := endProp.dateTimeWithCalendar(it.timeZone, it.sourceCal); err == nil {
				return dt
			}
		}
	}
	return it.currentDate.Add(it.eventDuration)
}

// EventObject returns a concrete VEVENT *Component for the current occurrence
// (with RRULE/EXDATE/RDATE/EXRULE stripped and RECURRENCE-ID set on generated
// instances).
//
// PHP equivalent: Sabre\VObject\Recur\EventIterator::getEventObject.
func (it *EventIterator) EventObject() *Component {
	if !it.Valid() {
		return nil
	}
	if it.currentOveride != nil {
		return it.currentOveride.Clone()
	}
	ev := it.masterEvent.Clone()
	ev.Remove("RRULE")
	ev.Remove("EXDATE")
	ev.Remove("RDATE")
	ev.Remove("EXRULE")
	ev.Remove("RECURRENCE-ID")

	dtStart := ev.GetProperty("DTSTART")
	if dtStart != nil {
		dtStart.SetDateTime(it.DTStart(), dtStart.IsFloating())
	}
	if dtEnd := ev.GetProperty("DTEND"); dtEnd != nil {
		dtEnd.SetDateTime(it.DTEnd(), dtEnd.IsFloating())
	}
	if dtStart != nil {
		recID := dtStart.Clone()
		recID.Name = "RECURRENCE-ID"
		ev.Add(recID)
	}
	return ev
}

// FastForward advances until DTEnd() > dt or !Valid().
//
// PHP equivalent: Sabre\VObject\Recur\EventIterator::fastForward.
func (it *EventIterator) FastForward(dt time.Time) {
	for it.Valid() && !it.DTEnd().After(dt) {
		it.Next()
	}
}

// IsInfinite reports whether the underlying recurrence rule never ends.
func (it *EventIterator) IsInfinite() bool {
	return it.recurIter.IsInfinite()
}

// --- VCalendar::expand ---

// Expand expands all VEVENTs in cal overlapping [start, end), normalizes all
// DATE-TIME properties with time to UTC, strips VTIMEZONE components and
// recurrence rules, and returns a new *VCalendar.
//
// PHP equivalent: Sabre\VObject\Component\VCalendar::expand.
func (cal *VCalendar) Expand(start, end time.Time, loc *time.Location, opts ...Option) (*VCalendar, error) {
	if cal == nil || cal.Component == nil {
		return nil, fmt.Errorf("%w: nil calendar", ErrInvalidArgument)
	}
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	// Inherit the calendar's configured limits/clock/uuid/defaultLoc unless
	// explicitly overridden by the caller in opts.
	if !cfg.limitsSet && cal.limits.MaxRecurrences > 0 {
		cfg.limits = cal.limits
	}
	if !cfg.clockSet && cal.clock != nil {
		cfg.clock = cal.clock
	}
	if !cfg.uuidGenSet && cal.uuidGen != nil {
		cfg.uuidGen = cal.uuidGen
	}
	refLoc := loc
	if refLoc == nil {
		if cfg.defaultLocationSet && cfg.defaultLocation != nil {
			refLoc = cfg.defaultLocation
		} else if cal.defaultLoc != nil {
			refLoc = cal.defaultLoc
		} else {
			refLoc = time.UTC
		}
	}
	if cfg.limits.MaxExpandRange > 0 && end.Sub(start) > cfg.limits.MaxExpandRange {
		return nil, fmt.Errorf("%w: expand time range exceeds MaxExpandRange", ErrLimitExceeded)
	}

	var stripTimezones func(comp *Component)
	stripTimezones = func(comp *Component) {
		for _, prop := range comp.Properties() {
			if (prop.kind == kindICalDateTime || prop.kind == kindICalDate) && prop.HasTime() {
				dts, err := prop.dateTimesWithCalendar(refLoc, cal.Component)
				if err == nil && len(dts) > 0 {
					for i := range dts {
						dts[i] = dts[i].UTC()
					}
					prop.SetDateTimes(dts, false)
				}
			}
		}
		for _, sub := range comp.Components() {
			stripTimezones(sub)
		}
	}

	out := NewVCalendar(
		WithLimits(cfg.limits),
		WithClock(cfg.clock),
		WithUUIDGenerator(cfg.uuidGen),
		WithDefaultLocation(refLoc),
	)

	maxClonedBytes := cfg.limits.MaxInputBytes * 4
	if maxClonedBytes < cfg.limits.MaxInputBytes {
		maxClonedBytes = cfg.limits.MaxInputBytes
	}
	totalOutComps := 1
	totalOutProps := 0
	totalClonedBytes := 0
	accountOutput := func(c *Component) error {
		comps, props, estBytes := estimateComponentStats(c)
		totalOutComps += comps
		totalOutProps += props
		totalClonedBytes += estBytes
		if totalOutComps > cfg.limits.MaxComponents {
			return fmt.Errorf("%w: expanded calendar exceeds MaxComponents (%d)", ErrLimitExceeded, cfg.limits.MaxComponents)
		}
		if totalOutProps > cfg.limits.MaxProperties {
			return fmt.Errorf("%w: expanded calendar exceeds MaxProperties (%d)", ErrLimitExceeded, cfg.limits.MaxProperties)
		}
		if totalClonedBytes > maxClonedBytes {
			return fmt.Errorf("%w: expanded calendar exceeds clone byte budget (%d)", ErrLimitExceeded, maxClonedBytes)
		}
		return nil
	}

	var recurringOrder []string
	recurringEvents := make(map[string][]*Component)

	// Copy top-level properties (except PRODID, which gets default Sabre PRODID),
	// charging them against the operation-wide property and byte budgets.
	for _, prop := range cal.Properties() {
		if prop.Name == "PRODID" {
			continue
		}
		out.Remove(prop.Name)
		cl := prop.Clone()
		totalOutProps++
		totalClonedBytes += estimatePropertyBytes(cl)
		if totalOutProps > cfg.limits.MaxProperties {
			return nil, fmt.Errorf("%w: expanded calendar exceeds MaxProperties (%d)", ErrLimitExceeded, cfg.limits.MaxProperties)
		}
		if totalClonedBytes > maxClonedBytes {
			return nil, fmt.Errorf("%w: expanded calendar exceeds clone byte budget (%d)", ErrLimitExceeded, maxClonedBytes)
		}
		out.Add(cl)
	}

	for _, child := range cal.Components() {
		if child.Name == "VTIMEZONE" || child.Name != "VEVENT" {
			continue
		}
		if child.Has("RECURRENCE-ID") || child.Has("RRULE") || child.Has("RDATE") {
			uid := child.GetString("UID")
			if uid == "" {
				return nil, fmt.Errorf("%w: Every VEVENT object must have a UID property", ErrInvalidData)
			}
			if _, exists := recurringEvents[uid]; !exists {
				recurringOrder = append(recurringOrder, uid)
			}
			// Keep source component reference attached to cal so VTIMEZONE lookups stay intact.
			recurringEvents[uid] = append(recurringEvents[uid], child)
		} else {
			inRange, err := child.veventInTimeRangeWithLoc(start, end, refLoc)
			if err != nil {
				return nil, err
			}
			if inRange {
				cl := child.Clone()
				stripTimezones(cl)
				if err := accountOutput(cl); err != nil {
					return nil, err
				}
				out.Add(cl)
			}
		}
	}

	totalRecurringInstances := 0
	remainingScanSteps := cfg.limits.MaxRecurrenceScanSteps
	for _, uid := range recurringOrder {
		events := recurringEvents[uid]
		iterLimits := cfg.limits
		if remainingScanSteps < 1 {
			return nil, fmt.Errorf("%w: calendar expansion exceeded MaxRecurrenceScanSteps (%d)", ErrLimitExceeded, cfg.limits.MaxRecurrenceScanSteps)
		}
		iterLimits.MaxRecurrenceScanSteps = remainingScanSteps
		it, initUsed, err := newEventIteratorWithSteps(cal.Component, events, refLoc, WithLimits(iterLimits))
		if err != nil {
			remainingScanSteps -= initUsed
			if err == ErrNoInstances {
				continue
			}
			return nil, err
		}
		it.FastForward(start)
		if err := it.Err(); err != nil {
			return nil, err
		}
		_, isRDate := it.recurIter.(*RDateIterator)
		for it.Valid() {
			if !isRDate && !it.DTStart().Before(end) {
				break
			}
			if it.DTStart().Before(end) && it.DTEnd().After(start) {
				totalRecurringInstances++
				if totalRecurringInstances > cfg.limits.MaxRecurrences {
					return nil, ErrMaxInstancesExceeded
				}
				ev := it.EventObject()
				stripTimezones(ev)
				if err := accountOutput(ev); err != nil {
					return nil, err
				}
				out.Add(ev)
			}
			it.Next()
		}
		if err := it.Err(); err != nil {
			return nil, err
		}
		remainingScanSteps -= it.usedScanSteps()
	}

	return out, nil
}

func estimatePropertyBytes(ch *Property) int {
	if ch == nil {
		return 0
	}
	estBytes := len(ch.Name) + len(ch.Group) + len(ch.rawBinary) + 32
	for _, part := range ch.parts {
		estBytes += len(part)
	}
	for _, subs := range ch.subParts {
		for _, sub := range subs {
			estBytes += len(sub)
		}
	}
	for k, vals := range ch.recurParts {
		estBytes += len(k) + 8
		for _, v := range vals {
			estBytes += len(v)
		}
	}
	for _, p := range ch.rawParameters() {
		estBytes += len(p.Name) + 16
		for _, v := range p.values {
			estBytes += len(v)
		}
	}
	return estBytes
}

func estimateComponentStats(c *Component) (comps, props, estBytes int) {
	if c == nil {
		return 0, 0, 0
	}
	comps = 1
	estBytes = len(c.Name) + 64
	for _, child := range c.Children() {
		switch ch := child.(type) {
		case *Property:
			props++
			estBytes += estimatePropertyBytes(ch)
		case *Component:
			sc, sp, sb := estimateComponentStats(ch)
			comps += sc
			props += sp
			estBytes += sb
		}
	}
	return comps, props, estBytes
}

// --- Component Time-Range & Trigger Helpers ---

// IsInTimeRange reports whether this component overlaps [start, end) using
// CalDAV RFC 4791 / sabre/vobject semantics (supports VEVENT, VTODO, VJOURNAL,
// VALARM, and VAVAILABILITY).
//
// PHP equivalent: VEvent/VTodo/VJournal/VAlarm/VAvailability::isInTimeRange.
func (c *Component) IsInTimeRange(start, end time.Time) (bool, error) {
	if c == nil {
		return false, nil
	}
	switch c.Name {
	case "VEVENT":
		return c.veventInTimeRange(start, end)
	case "VTODO":
		return c.vtodoInTimeRange(start, end)
	case "VJOURNAL":
		return c.vjournalInTimeRange(start, end)
	case "VALARM":
		return c.valarmInTimeRange(start, end)
	case "VAVAILABILITY":
		return c.vavailabilityInTimeRange(start, end)
	default:
		return false, fmt.Errorf("%w: IsInTimeRange not supported for component %s", ErrInvalidArgument, c.Name)
	}
}

func (c *Component) veventInTimeRange(start, end time.Time) (bool, error) {
	return c.veventInTimeRangeWithLoc(start, end, start.Location())
}

func (c *Component) veventInTimeRangeWithLoc(start, end time.Time, loc *time.Location) (bool, error) {
	if loc == nil {
		if c.root != nil && c.root.defaultLoc != nil {
			loc = c.root.defaultLoc
		} else {
			loc = time.UTC
		}
	}
	if c.Has("RRULE") || c.Has("RDATE") {
		it, err := newEventIteratorFromEvents(c.root, []*Component{c}, loc, WithLimits(c.limits))
		if err != nil {
			if err == ErrNoInstances {
				return false, nil
			}
			return false, err
		}
		it.FastForward(start)
		if err := it.Err(); err != nil {
			return false, err
		}
		if !it.Valid() {
			return false, nil
		}
		return it.DTStart().Before(end) && it.DTEnd().After(start), nil
	}
	dtStartProp := c.GetProperty("DTSTART")
	if dtStartProp == nil {
		return false, fmt.Errorf("%w: VEVENT missing DTSTART", ErrInvalidData)
	}
	effStart, err := dtStartProp.DateTime(loc)
	if err != nil {
		return false, err
	}
	var effEnd time.Time
	if dtEndProp := c.GetProperty("DTEND"); dtEndProp != nil {
		effEnd, err = dtEndProp.DateTime(loc)
		if err != nil {
			return false, err
		}
	} else if durProp := c.GetProperty("DURATION"); durProp != nil {
		d, err := durProp.Duration()
		if err != nil {
			return false, err
		}
		effEnd = d.AddTo(effStart)
	} else if !dtStartProp.HasTime() {
		effEnd = effStart.AddDate(0, 0, 1)
	} else {
		effEnd = effStart
	}
	return start.Before(effEnd) && end.After(effStart), nil
}

func (c *Component) vtodoInTimeRange(start, end time.Time) (bool, error) {
	var dtStart, due, completed, created *time.Time
	var dur *Duration

	if p := c.GetProperty("DTSTART"); p != nil {
		t, err := p.DateTime(nil)
		if err != nil {
			return false, err
		}
		dtStart = &t
	}
	if p := c.GetProperty("DURATION"); p != nil {
		d, err := p.Duration()
		if err != nil {
			return false, err
		}
		dur = &d
	}
	if p := c.GetProperty("DUE"); p != nil {
		t, err := p.DateTime(nil)
		if err != nil {
			return false, err
		}
		due = &t
	}
	if p := c.GetProperty("COMPLETED"); p != nil {
		t, err := p.DateTime(nil)
		if err != nil {
			return false, err
		}
		completed = &t
	}
	if p := c.GetProperty("CREATED"); p != nil {
		t, err := p.DateTime(nil)
		if err != nil {
			return false, err
		}
		created = &t
	}

	if dtStart != nil {
		if dur != nil {
			effEnd := dur.AddTo(*dtStart)
			return !start.After(effEnd) && end.After(*dtStart), nil
		}
		if due != nil {
			return (start.Before(*due) || !start.After(*dtStart)) && (end.After(*dtStart) || !end.Before(*due)), nil
		}
		return !start.After(*dtStart) && end.After(*dtStart), nil
	}
	if due != nil {
		return start.Before(*due) && !end.Before(*due), nil
	}
	if completed != nil && created != nil {
		return (!start.After(*created) || !start.After(*completed)) && (!end.Before(*created) || !end.Before(*completed)), nil
	}
	if completed != nil {
		return !start.After(*completed) && !end.Before(*completed), nil
	}
	if created != nil {
		return end.After(*created), nil
	}
	return true, nil
}

func (c *Component) vjournalInTimeRange(start, end time.Time) (bool, error) {
	p := c.GetProperty("DTSTART")
	if p == nil {
		return false, nil
	}
	dtStart, err := p.DateTime(nil)
	if err != nil {
		return false, err
	}
	effEnd := dtStart
	if !p.HasTime() {
		effEnd = effEnd.AddDate(0, 0, 1)
	}
	return !start.After(effEnd) && end.After(dtStart), nil
}

// EffectiveTriggerTime computes when a VALARM component fires.
//
// PHP equivalent: Sabre\VObject\Component\VAlarm::getEffectiveTriggerTime.
func (c *Component) EffectiveTriggerTime() (time.Time, error) {
	if c == nil || c.Name != "VALARM" {
		return time.Time{}, fmt.Errorf("%w: EffectiveTriggerTime requires a VALARM component", ErrInvalidArgument)
	}
	trigger := c.GetProperty("TRIGGER")
	if trigger == nil {
		return time.Time{}, fmt.Errorf("%w: VALARM missing TRIGGER", ErrInvalidData)
	}
	vp := trigger.Param("VALUE")
	if vp == nil || strings.EqualFold(vp.Value(), "DURATION") {
		trigDur, err := ParseDuration(trigger.Value())
		if err != nil {
			return time.Time{}, err
		}
		related := "START"
		if rp := trigger.Param("RELATED"); rp != nil && strings.EqualFold(rp.Value(), "END") {
			related = "END"
		}
		parent := c.parent
		if parent == nil {
			return time.Time{}, fmt.Errorf("%w: VALARM has no parent component", ErrInvalidData)
		}
		var base time.Time
		if related == "START" {
			dtStart := parent.GetProperty("DTSTART")
			if dtStart == nil {
				return time.Time{}, fmt.Errorf("%w: parent component missing DTSTART", ErrInvalidData)
			}
			base, err = dtStart.DateTime(nil)
			if err != nil {
				return time.Time{}, err
			}
		} else {
			var endPropName string
			switch parent.Name {
			case "VTODO":
				endPropName = "DUE"
			case "VEVENT":
				endPropName = "DTEND"
			default:
				return time.Time{}, fmt.Errorf("%w: time-range filters on VALARM components are only supported when they are a child of VTODO or VEVENT", ErrInvalidData)
			}
			if ep := parent.GetProperty(endPropName); ep != nil {
				base, err = ep.DateTime(nil)
				if err != nil {
					return time.Time{}, err
				}
			} else if durP := parent.GetProperty("DURATION"); durP != nil {
				dtStart := parent.GetProperty("DTSTART")
				if dtStart == nil {
					return time.Time{}, fmt.Errorf("%w: parent component missing DTSTART", ErrInvalidData)
				}
				base, err = dtStart.DateTime(nil)
				if err != nil {
					return time.Time{}, err
				}
				d, err := durP.Duration()
				if err != nil {
					return time.Time{}, err
				}
				base = d.AddTo(base)
			} else {
				dtStart := parent.GetProperty("DTSTART")
				if dtStart == nil {
					return time.Time{}, fmt.Errorf("%w: parent component missing DTSTART", ErrInvalidData)
				}
				base, err = dtStart.DateTime(nil)
				if err != nil {
					return time.Time{}, err
				}
			}
		}
		return trigDur.AddTo(base), nil
	}
	return trigger.DateTime(nil)
}

func (c *Component) valarmInTimeRange(start, end time.Time) (bool, error) {
	eff, err := c.EffectiveTriggerTime()
	if err != nil {
		return false, err
	}
	if durProp := c.GetProperty("DURATION"); durProp != nil {
		d, err := durProp.Duration()
		if err != nil {
			return false, err
		}
		repeat := 1
		if rp := c.GetProperty("REPEAT"); rp != nil && rp.Value() != "" {
			if n, err := strconv.Atoi(rp.Value()); err == nil && n > 0 {
				repeat = n
			}
		}
		if repeat > c.limits.MaxRecurrences {
			return false, ErrMaxInstancesExceeded
		}
		cur := eff
		for i := 0; i <= repeat; i++ {
			if !start.After(cur) && end.After(cur) {
				return true, nil
			}
			cur = d.AddTo(cur)
		}
		return false, nil
	}
	return !start.After(eff) && end.After(eff), nil
}

// EffectiveStartEnd returns the effective start and end times of a
// VAVAILABILITY or AVAILABLE component (nil pointer means unbounded).
//
// PHP equivalent: VAvailability::getEffectiveStartEnd / Available::getEffectiveStartEnd.
func (c *Component) EffectiveStartEnd() (*time.Time, *time.Time, error) {
	if c == nil {
		return nil, nil, nil
	}
	var effStart, effEnd *time.Time
	if p := c.GetProperty("DTSTART"); p != nil {
		t, err := p.DateTime(nil)
		if err != nil {
			return nil, nil, err
		}
		effStart = &t
	}
	if p := c.GetProperty("DTEND"); p != nil {
		t, err := p.DateTime(nil)
		if err != nil {
			return nil, nil, err
		}
		effEnd = &t
	} else if effStart != nil {
		if durP := c.GetProperty("DURATION"); durP != nil {
			d, err := durP.Duration()
			if err != nil {
				return nil, nil, err
			}
			e := d.AddTo(*effStart)
			effEnd = &e
		}
	}
	return effStart, effEnd, nil
}

func (c *Component) vavailabilityInTimeRange(start, end time.Time) (bool, error) {
	effStart, effEnd, err := c.EffectiveStartEnd()
	if err != nil {
		return false, err
	}
	cond1 := effStart == nil || (effEnd != nil && start.Before(*effEnd))
	cond2 := effEnd == nil || (effStart != nil && end.After(*effStart))
	return cond1 && cond2, nil
}

// IsFree reports whether the time slot [start, end) is free according to this
// VFREEBUSY component's FREEBUSY properties.
//
// PHP equivalent: Sabre\VObject\Component\VFreeBusy::isFree.
func (c *Component) IsFree(start, end time.Time) (bool, error) {
	if c == nil || c.Name != "VFREEBUSY" {
		return false, fmt.Errorf("%w: IsFree requires a VFREEBUSY component", ErrInvalidArgument)
	}
	for _, fb := range c.SelectProperties("FREEBUSY") {
		if ft := fb.Param("FBTYPE"); ft != nil {
			v := strings.ToUpper(ft.Value())
			if !strings.HasPrefix(v, "BUSY") {
				continue
			}
		}
		for _, period := range fb.Parts() {
			sStr, eStr, ok := strings.Cut(period, "/")
			if !ok {
				return false, fmt.Errorf("%w: invalid FREEBUSY period: %s", ErrInvalidData, period)
			}
			busyStart, _, isDur, err := ParseICalDateOrDuration(sStr, nil)
			if err != nil || isDur {
				return false, fmt.Errorf("%w: invalid FREEBUSY start: %s", ErrInvalidData, sStr)
			}
			eTime, eDur, eIsDur, err := ParseICalDateOrDuration(eStr, nil)
			if err != nil {
				return false, fmt.Errorf("%w: invalid FREEBUSY end: %s", ErrInvalidData, eStr)
			}
			busyEnd := eTime
			if eIsDur {
				busyEnd = eDur.AddTo(busyStart)
			}
			if start.Before(busyEnd) && end.After(busyStart) {
				return false, nil
			}
		}
	}
	return true, nil
}
