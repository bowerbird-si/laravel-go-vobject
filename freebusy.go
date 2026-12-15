// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// FreeBusyInterval represents one contiguous free/busy segment in FreeBusyData.
type FreeBusyInterval struct {
	Start int64
	End   int64
	Type  string
}

// FreeBusyData tracks contiguous, non-overlapping free/busy intervals over a
// [Start, End] Unix timestamp range.
//
// PHP equivalent: Sabre\VObject\FreeBusyData.
type FreeBusyData struct {
	start int64
	end   int64
	data  []FreeBusyInterval
}

// NewFreeBusyData creates a FreeBusyData initialized to a single FREE interval
// spanning [start, end].
func NewFreeBusyData(start, end int64) *FreeBusyData {
	return &FreeBusyData{
		start: start,
		end:   end,
		data: []FreeBusyInterval{
			{Start: start, End: end, Type: "FREE"},
		},
	}
}

// Data returns a copy of the intervals.
func (f *FreeBusyData) Data() []FreeBusyInterval {
	out := make([]FreeBusyInterval, len(f.data))
	copy(out, f.data)
	return out
}

// Add inserts an interval [start, end] of typ ("FREE", "BUSY",
// "BUSY-TENTATIVE", "BUSY-UNAVAILABLE"), clamping to bounds, splitting/overwriting
// overlapping intervals, and merging adjacent identical types.
//
// PHP equivalent: Sabre\VObject\FreeBusyData::add.
func (f *FreeBusyData) Add(start, end int64, typ string) {
	if start > f.end || end < f.start || end <= start {
		return
	}
	if start < f.start {
		start = f.start
	}
	if end > f.end {
		end = f.end
	}

	// Binary search for the first interval whose End > start and the first
	// interval whose Start >= end so we only touch the overlapping window.
	n := len(f.data)
	lo := sort.Search(n, func(i int) bool { return f.data[i].End > start })
	hi := sort.Search(n, func(i int) bool { return f.data[i].Start >= end })

	// Include immediately adjacent intervals of identical type for merging.
	mergeLo := lo
	if mergeLo > 0 && f.data[mergeLo-1].Type == typ && f.data[mergeLo-1].End == start {
		start = f.data[mergeLo-1].Start
		mergeLo--
	}
	mergeHi := hi
	if mergeHi < n && f.data[mergeHi].Type == typ && f.data[mergeHi].Start == end {
		end = f.data[mergeHi].End
		mergeHi++
	}

	// Build at most 3 replacement intervals for f.data[mergeLo:mergeHi].
	var repl [3]FreeBusyInterval
	rc := 0
	if lo < hi && f.data[lo].Start < start {
		repl[rc] = FreeBusyInterval{Start: f.data[lo].Start, End: start, Type: f.data[lo].Type}
		rc++
	}
	repl[rc] = FreeBusyInterval{Start: start, End: end, Type: typ}
	rc++
	if lo < hi && f.data[hi-1].End > end {
		repl[rc] = FreeBusyInterval{Start: end, End: f.data[hi-1].End, Type: f.data[hi-1].Type}
		rc++
	}

	// Merge replacement edges if any edge matches an adjacent survivor.
	if mergeLo > 0 && rc > 0 && f.data[mergeLo-1].Type == repl[0].Type && f.data[mergeLo-1].End == repl[0].Start {
		repl[0].Start = f.data[mergeLo-1].Start
		mergeLo--
	}
	if mergeHi < n && rc > 0 && f.data[mergeHi].Type == repl[rc-1].Type && repl[rc-1].End == f.data[mergeHi].Start {
		repl[rc-1].End = f.data[mergeHi].End
		mergeHi++
	}

	removed := mergeHi - mergeLo
	delta := rc - removed
	if delta == 0 {
		copy(f.data[mergeLo:mergeHi], repl[:rc])
		return
	}
	if delta > 0 {
		f.data = append(f.data, make([]FreeBusyInterval, delta)...)
		copy(f.data[mergeHi+delta:], f.data[mergeHi:n])
		copy(f.data[mergeLo:mergeLo+rc], repl[:rc])
		return
	}
	copy(f.data[mergeLo:mergeLo+rc], repl[:rc])
	copy(f.data[mergeLo+rc:], f.data[mergeHi:n])
	f.data = f.data[:n+delta]
}

// FreeBusyGenerator builds an RFC 5545 VCALENDAR/VFREEBUSY report from
// VCALENDAR objects and an optional VAVAILABILITY calendar.
//
// PHP equivalent: Sabre\VObject\FreeBusyGenerator.
type FreeBusyGenerator struct {
	start         time.Time
	end           time.Time
	timeZone      *time.Location
	objects       []*VCalendar
	baseObject    *VCalendar
	vavailability *VCalendar
	cfg           options
}

// NewFreeBusyGenerator constructs a FreeBusyGenerator for [start, end].
// Zero start/end values default to DefaultMinDate() / DefaultMaxDate(); nil loc
// defaults to UTC.
//
// PHP equivalent: new Sabre\VObject\FreeBusyGenerator($start, $end, $objects, $timeZone).
func NewFreeBusyGenerator(start, end time.Time, loc *time.Location, opts ...Option) (*FreeBusyGenerator, error) {
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	if start.IsZero() {
		start = DefaultMinDate()
	}
	if end.IsZero() {
		end = DefaultMaxDate()
	}
	if loc == nil {
		if cfg.defaultLocationSet && cfg.defaultLocation != nil {
			loc = cfg.defaultLocation
		} else {
			loc = time.UTC
		}
	}
	return &FreeBusyGenerator{
		start:    start,
		end:      end,
		timeZone: loc,
		cfg:      cfg,
	}, nil
}

// SetTimeRange sets the report window.
func (g *FreeBusyGenerator) SetTimeRange(start, end time.Time) {
	if !start.IsZero() {
		g.start = start
	}
	if !end.IsZero() {
		g.end = end
	}
}

// SetTimeZone sets the reference timezone for floating dates.
func (g *FreeBusyGenerator) SetTimeZone(loc *time.Location) {
	if loc != nil {
		g.timeZone = loc
	}
}

// SetBaseObject sets the base VCalendar into which the VFREEBUSY component is inserted.
func (g *FreeBusyGenerator) SetBaseObject(cal *VCalendar) {
	g.baseObject = cal
}

// SetVAvailability sets a VCALENDAR containing VAVAILABILITY components.
func (g *FreeBusyGenerator) SetVAvailability(cal *VCalendar) {
	g.vavailability = cal
}

// SetObjects replaces the calendar objects analyzed for busy time.
func (g *FreeBusyGenerator) SetObjects(objects ...*VCalendar) {
	g.objects = append([]*VCalendar(nil), objects...)
}

// AddObjectStrings parses raw iCalendar strings and appends them to the generator.
func (g *FreeBusyGenerator) AddObjectStrings(inputs ...string) error {
	for _, s := range inputs {
		cal, err := ReadVCalendar(strings.NewReader(s), WithLimits(g.cfg.limits), WithDefaultLocation(g.timeZone))
		if err != nil {
			return err
		}
		g.objects = append(g.objects, cal)
	}
	return nil
}

// Result computes the free-busy report and returns a *VCalendar containing a
// VFREEBUSY component.
//
// PHP equivalent: Sabre\VObject\FreeBusyGenerator::getResult.
func (g *FreeBusyGenerator) Result() (*VCalendar, error) {
	if g.cfg.limits.MaxExpandRange > 0 && g.end.Sub(g.start) > g.cfg.limits.MaxExpandRange {
		return nil, fmt.Errorf("%w: free-busy range exceeds MaxExpandRange", ErrLimitExceeded)
	}
	fbData := NewFreeBusyData(g.start.Unix(), g.end.Unix())
	maxIntervals := g.cfg.limits.MaxProperties
	if maxIntervals < g.cfg.limits.MaxRecurrences {
		maxIntervals = g.cfg.limits.MaxRecurrences
	}
	totalAdded := 0
	addInterval := func(start, end int64, typ string) error {
		totalAdded++
		if totalAdded > maxIntervals {
			return fmt.Errorf("%w: free-busy interval count exceeds limit (%d)", ErrLimitExceeded, maxIntervals)
		}
		fbData.Add(start, end, typ)
		if len(fbData.data) > maxIntervals {
			return fmt.Errorf("%w: free-busy interval count exceeds limit (%d)", ErrLimitExceeded, maxIntervals)
		}
		return nil
	}
	remainingScanSteps := g.cfg.limits.MaxRecurrenceScanSteps
	if g.vavailability != nil {
		if err := g.calculateAvailability(fbData, g.vavailability, addInterval, &remainingScanSteps); err != nil {
			return nil, err
		}
	}
	if err := g.calculateBusy(fbData, addInterval, &remainingScanSteps); err != nil {
		return nil, err
	}
	return g.generateCalendar(fbData), nil
}

func (g *FreeBusyGenerator) calculateAvailability(fbData *FreeBusyData, vavailCal *VCalendar, addInterval func(int64, int64, string) error, remainingScanSteps *int) error {
	comps := vavailCal.SelectComponents("VAVAILABILITY")
	if len(comps) == 0 {
		return nil
	}
	type availItem struct {
		comp     *Component
		priority int
		start    *time.Time
		end      *time.Time
	}
	items := make([]availItem, 0, len(comps))
	for _, c := range comps {
		prio := 10
		if pp := c.GetProperty("PRIORITY"); pp != nil {
			if n, err := strconv.Atoi(strings.TrimSpace(pp.Value())); err == nil && n >= 1 && n <= 9 {
				prio = n
			}
		}
		st, en, err := c.EffectiveStartEnd()
		if err != nil {
			return err
		}
		items = append(items, availItem{comp: c, priority: prio, start: st, end: en})
	}
	// Sort ascending by priority (1 highest .. 9, then 10).
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].priority < items[j].priority
	})

	var kept []availItem
	for _, it := range items {
		compStart := g.start
		if it.start != nil && it.start.After(g.start) {
			compStart = *it.start
		}
		compEnd := g.end
		if it.end != nil && it.end.Before(g.end) {
			compEnd = *it.end
		}
		if compStart.After(g.end) || compEnd.Before(g.start) {
			continue
		}
		shadowed := false
		for _, higher := range kept {
			hStartOK := higher.start == nil || higher.start.Before(compStart)
			hEndOK := higher.end == nil || higher.end.After(compEnd)
			if hStartOK && hEndOK {
				shadowed = true
				break
			}
		}
		if shadowed {
			continue
		}
		kept = append(kept, it)
	}

	// Apply in reverse (lowest priority first so higher priority overwrites).
	for i := len(kept) - 1; i >= 0; i-- {
		it := kept[i]
		busyType := "BUSY-UNAVAILABLE"
		if bt := it.comp.GetProperty("BUSYTYPE"); bt != nil && bt.Value() != "" {
			busyType = strings.ToUpper(bt.Value())
		}
		vStart := g.start
		if it.start != nil && it.start.After(g.start) {
			vStart = *it.start
		}
		vEnd := g.end
		if it.end != nil && it.end.Before(g.end) {
			vEnd = *it.end
		}
		if err := addInterval(vStart.Unix(), vEnd.Unix(), busyType); err != nil {
			return err
		}

		for _, avail := range it.comp.SelectComponents("AVAILABLE") {
			aStart, aEnd, err := avail.EffectiveStartEnd()
			if err != nil {
				return err
			}
			if aStart == nil || aEnd == nil {
				continue
			}
			if err := addInterval(aStart.Unix(), aEnd.Unix(), "FREE"); err != nil {
				return err
			}

			if rruleProp := avail.GetProperty("RRULE"); rruleProp != nil {
				if *remainingScanSteps < 1 {
					return fmt.Errorf("%w: availability recurrence scan exceeded MaxRecurrenceScanSteps (%d)", ErrLimitExceeded, g.cfg.limits.MaxRecurrenceScanSteps)
				}
				iterLimits := g.cfg.limits
				iterLimits.MaxRecurrenceScanSteps = *remainingScanSteps
				rr, err := NewRRuleIteratorFromMap(rruleProp.RecurParts(), *aStart, WithLimits(iterLimits))
				if err != nil {
					return err
				}
				rr.FastForward(vStart)
				if err := rr.Err(); err != nil {
					return err
				}
				dur := aEnd.Sub(*aStart)
				count := 0
				for rr.Valid() {
					count++
					if count > g.cfg.limits.MaxRecurrences {
						return ErrMaxInstancesExceeded
					}
					rStart := rr.Current()
					if rStart.After(vEnd) {
						break
					}
					rEnd := rStart.Add(dur)
					if rEnd.After(vEnd) {
						rEnd = vEnd
					}
					if err := addInterval(rStart.Unix(), rEnd.Unix(), "FREE"); err != nil {
						return err
					}
					rr.Next()
				}
				if err := rr.Err(); err != nil {
					return err
				}
				*remainingScanSteps -= rr.scanSteps
			}
		}
	}
	return nil
}

func freeBusyTypeForEvent(ev *Component) (string, bool) {
	if transp := ev.GetProperty("TRANSP"); transp != nil && strings.EqualFold(transp.Value(), "TRANSPARENT") {
		return "", false
	}
	fbType := "BUSY"
	if status := ev.GetProperty("STATUS"); status != nil {
		switch strings.ToUpper(status.Value()) {
		case "CANCELLED":
			return "", false
		case "TENTATIVE":
			fbType = "BUSY-TENTATIVE"
		}
	}
	return fbType, true
}

func (g *FreeBusyGenerator) calculateBusy(fbData *FreeBusyData, addInterval func(int64, int64, string) error, remainingScanSteps *int) error {
	totalRecurOccurrences := 0

	for _, obj := range g.objects {
		if obj == nil || obj.Component == nil {
			continue
		}
		// Pre-index VEVENTs by UID once per calendar object (O(N) instead of O(N^2)).
		eventsByUID := make(map[string][]*Component)
		hasOverrideUID := make(map[string]bool)
		for _, ev := range obj.SelectComponents("VEVENT") {
			uid := ev.GetString("UID")
			if uid != "" {
				eventsByUID[uid] = append(eventsByUID[uid], ev)
				if ev.Has("RECURRENCE-ID") {
					hasOverrideUID[uid] = true
				}
			}
		}

		for _, comp := range obj.GetBaseComponents("") {
			switch comp.Name {
			case "VEVENT":
				masterType, masterBusy := freeBusyTypeForEvent(comp)
				uid := comp.GetString("UID")
				hasOverrides := uid != "" && hasOverrideUID[uid]
				if !masterBusy && !hasOverrides {
					continue
				}

				if comp.Has("RRULE") || comp.Has("RDATE") || hasOverrides {
					iterLimits := g.cfg.limits
					if *remainingScanSteps < 1 {
						return fmt.Errorf("%w: free-busy recurrence scan exceeded MaxRecurrenceScanSteps (%d)", ErrLimitExceeded, g.cfg.limits.MaxRecurrenceScanSteps)
					}
					iterLimits.MaxRecurrenceScanSteps = *remainingScanSteps
					evGroup := []*Component{comp}
					if uid != "" && len(eventsByUID[uid]) > 0 {
						evGroup = eventsByUID[uid]
					}
					it, initUsed, err := newEventIteratorWithSteps(obj.Component, evGroup, g.timeZone, WithLimits(iterLimits))
					if err != nil {
						*remainingScanSteps -= initUsed
						if err == ErrNoInstances {
							continue
						}
						return err
					}
					_, isRDate := it.recurIter.(*RDateIterator)
					if !isRDate {
						it.FastForward(g.start)
						if err := it.Err(); err != nil {
							return err
						}
					}
					for it.Valid() {
						totalRecurOccurrences++
						if totalRecurOccurrences > g.cfg.limits.MaxRecurrences {
							return ErrMaxInstancesExceeded
						}
						st := it.DTStart()
						if st.After(g.end) {
							if isRDate {
								it.Next()
								continue
							}
							break
						}
						en := it.DTEnd()
						if !en.Before(g.start) {
							occType, occBusy := masterType, masterBusy
							if it.currentOveride != nil {
								occType, occBusy = freeBusyTypeForEvent(it.currentOveride)
							}
							if occBusy {
								if err := addInterval(st.Unix(), en.Unix(), occType); err != nil {
									return err
								}
							}
						}
						it.Next()
					}
					if err := it.Err(); err != nil {
						return err
					}
					*remainingScanSteps -= it.usedScanSteps()
				} else {
					dtStartProp := comp.GetProperty("DTSTART")
					if dtStartProp == nil {
						continue
					}
					st, err := dtStartProp.DateTime(g.timeZone)
					if err != nil {
						return err
					}
					if st.After(g.end) {
						continue
					}
					var en time.Time
					if dtEndProp := comp.GetProperty("DTEND"); dtEndProp != nil {
						en, err = dtEndProp.DateTime(g.timeZone)
						if err != nil {
							return err
						}
					} else if durProp := comp.GetProperty("DURATION"); durProp != nil {
						d, err := durProp.Duration()
						if err != nil {
							return err
						}
						en = d.AddTo(st)
					} else if !dtStartProp.HasTime() {
						en = st.AddDate(0, 0, 1)
					} else {
						// Zero-duration event skipped, matching sabre/vobject.
						continue
					}
					if !st.After(g.end) && !en.Before(g.start) {
						if err := addInterval(st.Unix(), en.Unix(), masterType); err != nil {
							return err
						}
					}
				}

			case "VFREEBUSY":
				for _, fb := range comp.SelectProperties("FREEBUSY") {
					fbType := "BUSY"
					if ft := fb.Param("FBTYPE"); ft != nil && ft.Value() != "" {
						fbType = strings.ToUpper(ft.Value())
					}
					if fbType == "FREE" {
						continue
					}
					for _, period := range fb.Parts() {
						sStr, eStr, ok := strings.Cut(period, "/")
						if !ok {
							continue
						}
						st, err := ParseDateTime(sStr, g.timeZone)
						if err != nil {
							return err
						}
						var en time.Time
						if len(eStr) > 0 && (eStr[0] == 'P' || (len(eStr) > 1 && eStr[0] == '-' && eStr[1] == 'P')) {
							d, err := ParseDuration(eStr)
							if err != nil {
								return err
							}
							en = d.AddTo(st)
						} else {
							en, err = ParseDateTime(eStr, g.timeZone)
							if err != nil {
								return err
							}
						}
						if g.start.After(en) || g.end.Before(st) {
							continue
						}
						if err := addInterval(st.Unix(), en.Unix(), fbType); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	return nil
}

func (g *FreeBusyGenerator) generateCalendar(fbData *FreeBusyData) *VCalendar {
	cal := g.baseObject
	if cal == nil {
		cal = NewVCalendar(
			WithLimits(g.cfg.limits),
			WithClock(g.cfg.clock),
			WithUUIDGenerator(g.cfg.uuidGen),
			WithDefaultLocation(g.timeZone),
		)
	}
	vfb := cal.AddComponent("VFREEBUSY", WithoutDefaults())
	dtStart := vfb.AddProperty("DTSTART", "")
	dtStart.SetDateTime(g.start.UTC(), false)
	dtEnd := vfb.AddProperty("DTEND", "")
	dtEnd.SetDateTime(g.end.UTC(), false)
	dtStamp := vfb.AddProperty("DTSTAMP", "")
	dtStamp.SetDateTime(cal.nowUTC(), false)

	for _, iv := range fbData.Data() {
		if iv.Type == "FREE" {
			continue
		}
		s := time.Unix(iv.Start, 0).UTC().Format("20060102T150405Z")
		e := time.Unix(iv.End, 0).UTC().Format("20060102T150405Z")
		var params map[string][]string
		if iv.Type != "BUSY" {
			params = map[string][]string{"FBTYPE": {iv.Type}}
		}
		vfb.AddProperty("FREEBUSY", s+"/"+e, params)
	}
	return cal
}
