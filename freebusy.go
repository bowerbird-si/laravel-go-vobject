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
	if start > f.end || end < f.start {
		return
	}
	if start < f.start {
		start = f.start
	}
	if end > f.end {
		end = f.end
	}

	// Build replacement slice by splitting existing intervals cleanly.
	var next []FreeBusyInterval
	inserted := false
	for _, iv := range f.data {
		// Completely before new interval
		if iv.End <= start {
			next = append(next, iv)
			continue
		}
		// Completely after new interval
		if iv.Start >= end {
			if !inserted {
				next = append(next, FreeBusyInterval{Start: start, End: end, Type: typ})
				inserted = true
			}
			next = append(next, iv)
			continue
		}
		// Overlaps [start, end]
		if iv.Start < start {
			next = append(next, FreeBusyInterval{Start: iv.Start, End: start, Type: iv.Type})
		}
		if !inserted {
			next = append(next, FreeBusyInterval{Start: start, End: end, Type: typ})
			inserted = true
		}
		if iv.End > end {
			next = append(next, FreeBusyInterval{Start: end, End: iv.End, Type: iv.Type})
		}
	}
	if !inserted {
		next = append(next, FreeBusyInterval{Start: start, End: end, Type: typ})
	}

	// Merge adjacent intervals of the same type.
	merged := next[:0]
	for _, iv := range next {
		if len(merged) > 0 && merged[len(merged)-1].Type == iv.Type && merged[len(merged)-1].End == iv.Start {
			merged[len(merged)-1].End = iv.End
		} else {
			merged = append(merged, iv)
		}
	}
	f.data = merged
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
// Zero start/end values default to DefaultMinDate / DefaultMaxDate; nil loc
// defaults to UTC.
//
// PHP equivalent: new Sabre\VObject\FreeBusyGenerator($start, $end, $objects, $timeZone).
func NewFreeBusyGenerator(start, end time.Time, loc *time.Location, opts ...Option) (*FreeBusyGenerator, error) {
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	if start.IsZero() {
		start = DefaultMinDate
	}
	if end.IsZero() {
		end = DefaultMaxDate
	}
	if loc == nil {
		loc = time.UTC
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
	if g.vavailability != nil {
		if err := g.calculateAvailability(fbData, g.vavailability); err != nil {
			return nil, err
		}
	}
	if err := g.calculateBusy(fbData); err != nil {
		return nil, err
	}
	return g.generateCalendar(fbData), nil
}

func (g *FreeBusyGenerator) calculateAvailability(fbData *FreeBusyData, vavailCal *VCalendar) error {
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
		fbData.Add(vStart.Unix(), vEnd.Unix(), busyType)

		for _, avail := range it.comp.SelectComponents("AVAILABLE") {
			aStart, aEnd, err := avail.EffectiveStartEnd()
			if err != nil {
				return err
			}
			if aStart == nil || aEnd == nil {
				continue
			}
			fbData.Add(aStart.Unix(), aEnd.Unix(), "FREE")

			if rruleProp := avail.GetProperty("RRULE"); rruleProp != nil {
				rr, err := NewRRuleIteratorFromMap(rruleProp.RecurParts(), *aStart, WithLimits(g.cfg.limits))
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
					fbData.Add(rStart.Unix(), rEnd.Unix(), "FREE")
					rr.Next()
				}
				if err := rr.Err(); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (g *FreeBusyGenerator) calculateBusy(fbData *FreeBusyData) error {
	for _, obj := range g.objects {
		if obj == nil || obj.Component == nil {
			continue
		}
		for _, comp := range obj.GetBaseComponents("") {
			switch comp.Name {
			case "VEVENT":
				if transp := comp.GetProperty("TRANSP"); transp != nil && strings.EqualFold(transp.Value(), "TRANSPARENT") {
					continue
				}
				fbType := "BUSY"
				if status := comp.GetProperty("STATUS"); status != nil {
					switch strings.ToUpper(status.Value()) {
					case "CANCELLED":
						continue
					case "TENTATIVE":
						fbType = "BUSY-TENTATIVE"
					}
				}

				type span struct{ start, end time.Time }
				var times []span

				if comp.Has("RRULE") {
					uid := comp.GetString("UID")
					it, err := NewEventIterator(obj, uid, g.timeZone, WithLimits(g.cfg.limits))
					if err != nil {
						if err == ErrNoInstances {
							continue
						}
						return err
					}
					it.FastForward(g.start)
					if err := it.Err(); err != nil {
						return err
					}
					remaining := g.cfg.limits.MaxRecurrences
					for it.Valid() && remaining > 0 {
						remaining--
						st := it.DTStart()
						if st.After(g.end) {
							break
						}
						times = append(times, span{start: st, end: it.DTEnd()})
						it.Next()
					}
					if err := it.Err(); err != nil {
						return err
					}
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
					times = append(times, span{start: st, end: en})
				}

				for _, sp := range times {
					if sp.start.After(g.end) || sp.end.Before(g.start) {
						break
					}
					fbData.Add(sp.start.Unix(), sp.end.Unix(), fbType)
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
						fbData.Add(st.Unix(), en.Unix(), fbType)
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
