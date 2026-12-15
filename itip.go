// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ITipMessage represents an RFC 5546 / RFC 6638 iTIP scheduling message
// produced or consumed by ITipBroker.
//
// PHP equivalent: Sabre\VObject\ITip\Message.
type ITipMessage struct {
	UID               string
	Component         string
	Method            string
	Sequence          int
	HasSequence       bool
	Sender            string
	SenderName        string
	Recipient         string
	RecipientName     string
	ScheduleStatus    string
	Message           *VCalendar
	SignificantChange bool
}

// GetScheduleStatus returns the numeric code portion of ScheduleStatus (before
// the first ';'), or "" if ScheduleStatus is unset.
//
// PHP equivalent: Sabre\VObject\ITip\Message::getScheduleStatus.
func (m *ITipMessage) GetScheduleStatus() string {
	if m == nil || m.ScheduleStatus == "" {
		return ""
	}
	code, _, _ := strings.Cut(m.ScheduleStatus, ";")
	return code
}

// ITipBroker generates and processes RFC 5546 iTIP scheduling messages
// (REQUEST, REPLY, CANCEL) for VEVENT calendars.
//
// PHP equivalent: Sabre\VObject\ITip\Broker.
type ITipBroker struct {
	// ScheduleAgentServerRules enables RFC 6638 SCHEDULE-AGENT=CLIENT filtering.
	// Defaults to true.
	ScheduleAgentServerRules bool
	// SignificantChangeProperties lists property names whose changes set
	// ITipMessage.SignificantChange to true.
	SignificantChangeProperties []string
	cfg                         options
	initErr                     error
}

// NewITipBroker creates an ITipBroker with sabre/vobject's default settings.
func NewITipBroker(opts ...Option) *ITipBroker {
	cfg, err := resolveOptions(opts)
	return &ITipBroker{
		ScheduleAgentServerRules: true,
		SignificantChangeProperties: []string{
			"DTSTART", "DTEND", "DURATION", "DUE", "RRULE", "RDATE", "EXDATE", "STATUS",
		},
		cfg:     cfg,
		initErr: err,
	}
}

// ProcessMessage applies an incoming iTIP message (REQUEST, CANCEL, or REPLY)
// to existing (a single-UID VCalendar resource, which may be nil for REQUEST)
// and returns the updated *VCalendar, or nil if no update applies.
// Callers must authenticate the scheduling sender and select the target
// calendar resource matching msg.UID before invoking ProcessMessage.
//
// PHP equivalent: Sabre\VObject\ITip\Broker::processMessage.
func (b *ITipBroker) ProcessMessage(msg *ITipMessage, existing *VCalendar) (*VCalendar, error) {
	if b.initErr != nil {
		return nil, b.initErr
	}
	if msg == nil || msg.Component != "VEVENT" {
		return nil, nil
	}
	switch msg.Method {
	case "REQUEST":
		if msg.Message == nil {
			return nil, nil
		}
		incomingEvents := msg.Message.SelectComponents("VEVENT")
		if len(incomingEvents) == 0 {
			return nil, fmt.Errorf("%w: incoming iTIP REQUEST contains no VEVENT", ErrITip)
		}
		if msg.UID != "" {
			for _, ev := range incomingEvents {
				if uid := ev.GetString("UID"); uid != "" && uid != msg.UID {
					return nil, fmt.Errorf("%w: incoming REQUEST VEVENT UID %q does not match message UID %q", ErrITip, uid, msg.UID)
				}
			}
		}
		if existing != nil && msg.UID != "" {
			for _, ev := range existing.SelectComponents("VEVENT") {
				if uid := ev.GetString("UID"); uid != "" && uid != msg.UID {
					return nil, fmt.Errorf("%w: existing calendar contains VEVENT with mismatched UID %q (expected %q)", ErrITip, uid, msg.UID)
				}
			}
		}
		return b.ProcessMessageRequest(msg, existing), nil
	case "CANCEL":
		return b.ProcessMessageCancel(msg, existing), nil
	case "REPLY":
		return b.ProcessMessageReply(msg, existing)
	default:
		return nil, nil
	}
}

// ProcessMessageRequest applies an iTIP REQUEST to existing (creating a new
// VCalendar when existing is nil). Requires msg.Message to be non-nil and
// existing (when non-nil) to be the single-UID resource for msg.UID.
//
// PHP equivalent: Sabre\VObject\ITip\Broker::processMessageRequest.
func (b *ITipBroker) ProcessMessageRequest(msg *ITipMessage, existing *VCalendar) *VCalendar {
	if msg == nil || msg.Message == nil {
		return existing
	}
	// Validate incoming event set and UIDs before staging or mutating existing.
	incomingEvents := msg.Message.SelectComponents("VEVENT")
	if len(incomingEvents) == 0 {
		return existing
	}
	if msg.UID != "" {
		for _, ev := range incomingEvents {
			if uid := ev.GetString("UID"); uid != "" && uid != msg.UID {
				return existing
			}
		}
	}
	// Stage cloned components before mutating existing so an empty/invalid
	// message never strips existing components.
	incoming := msg.Message.Components()
	staged := make([]*Component, 0, len(incoming))
	for _, comp := range incoming {
		staged = append(staged, comp.Clone())
	}
	if existing == nil {
		existing = NewVCalendar(
			WithLimits(b.cfg.limits),
			WithClock(b.cfg.clock),
			WithUUIDGenerator(b.cfg.uuidGen),
			WithDefaultLocation(b.cfg.defaultLocation),
		)
	} else {
		for _, comp := range existing.Components() {
			if msg.UID != "" && comp.Name == "VEVENT" {
				if uid := comp.GetString("UID"); uid != "" && uid != msg.UID {
					continue
				}
			}
			existing.RemoveNode(comp)
		}
	}
	for _, comp := range staged {
		existing.Add(comp)
	}
	return existing
}

// ProcessMessageCancel marks matching VEVENTs in existing as CANCELLED with
// the message's SEQUENCE. When msg.UID is set, only VEVENTs with that UID are
// modified. Returns nil if existing is nil.
//
// PHP equivalent: Sabre\VObject\ITip\Broker::processMessageCancel.
func (b *ITipBroker) ProcessMessageCancel(msg *ITipMessage, existing *VCalendar) *VCalendar {
	if existing == nil || msg == nil {
		return nil
	}
	for _, ev := range existing.SelectComponents("VEVENT") {
		if msg.UID != "" {
			if uid := ev.GetString("UID"); uid != "" && uid != msg.UID {
				continue
			}
		}
		ev.SetProperty("STATUS", "CANCELLED")
		ev.SetProperty("SEQUENCE", strconv.Itoa(msg.Sequence))
	}
	return existing
}

// ProcessMessageReply updates attendee PARTSTAT and SCHEDULE-STATUS in existing
// from an incoming iTIP REPLY, materializing recurrence override instances if
// necessary.
//
// PHP equivalent: Sabre\VObject\ITip\Broker::processMessageReply.
func (b *ITipBroker) ProcessMessageReply(msg *ITipMessage, existing *VCalendar) (*VCalendar, error) {
	if b.initErr != nil {
		return nil, b.initErr
	}
	if existing == nil || msg == nil || msg.Message == nil {
		return nil, nil
	}

	instances := make(map[string]string) // "master" or unix timestamp string -> PARTSTAT
	requestStatus := "2.0"

	for _, ev := range msg.Message.SelectComponents("VEVENT") {
		recurID := "master"
		if rid := ev.GetProperty("RECURRENCE-ID"); rid != nil {
			if dt, err := rid.DateTime(nil); err == nil {
				recurID = strconv.FormatInt(dt.Unix(), 10)
			}
		}
		if rs := ev.GetProperty("REQUEST-STATUS"); rs != nil && rs.Value() != "" {
			code, _, _ := strings.Cut(rs.Value(), ";")
			if code != "" {
				requestStatus = code
			}
		}
		for _, att := range ev.SelectProperties("ATTENDEE") {
			if ps := att.Param("PARTSTAT"); ps != nil {
				instances[recurID] = ps.Value()
			}
		}
	}

	type stagedUpdate struct {
		ev       *Component
		partstat string
	}
	var updates []stagedUpdate
	var masterObj *Component
	for _, ev := range existing.SelectComponents("VEVENT") {
		recurID := "master"
		if rid := ev.GetProperty("RECURRENCE-ID"); rid != nil {
			if dt, err := rid.DateTime(nil); err == nil {
				recurID = strconv.FormatInt(dt.Unix(), 10)
			}
		} else {
			masterObj = ev
		}
		partstat, ok := instances[recurID]
		if !ok {
			continue
		}
		updates = append(updates, stagedUpdate{ev: ev, partstat: partstat})
		delete(instances, recurID)
	}

	if masterObj == nil {
		return nil, nil
	}

	// Materialize replies for recurrence instances not yet in existing in a
	// single EventIterator pass, staging all new overrides and checking
	// component/byte budgets before mutating existing.
	var stagedOverrides []*Component
	if len(instances) > 0 {
		pendingTS := make(map[int64]string, len(instances))
		for recurIDStr, partstat := range instances {
			if targetTS, err := strconv.ParseInt(recurIDStr, 10, 64); err == nil {
				pendingTS[targetTS] = partstat
			}
		}
		if len(pendingTS) > 0 {
			it, err := NewEventIterator(existing, msg.UID, nil, WithLimits(b.cfg.limits))
			if err != nil {
				if !errors.Is(err, ErrNoInstances) {
					return nil, err
				}
			} else {
				baseComps, baseProps, baseBytes := estimateComponentStats(existing.Component)
				maxBytes := b.cfg.limits.MaxInputBytes * 4
				if maxBytes < b.cfg.limits.MaxInputBytes {
					maxBytes = b.cfg.limits.MaxInputBytes
				}
				maxIter := 1000
				if b.cfg.limits.MaxRecurrences < maxIter {
					maxIter = b.cfg.limits.MaxRecurrences
				}
				for steps := 0; it.Valid() && steps < maxIter && len(pendingTS) > 0; steps++ {
					ts := it.DTStart().Unix()
					if partstat, matched := pendingTS[ts]; matched {
						// Reserve master clone cost before materializing.
						mc, mp, mb := estimateComponentStats(masterObj)
						baseComps += mc
						baseProps += mp
						baseBytes += mb
						if baseComps > b.cfg.limits.MaxComponents {
							return nil, fmt.Errorf("%w: reply override materialization exceeds MaxComponents (%d)", ErrLimitExceeded, b.cfg.limits.MaxComponents)
						}
						if baseProps > b.cfg.limits.MaxProperties {
							return nil, fmt.Errorf("%w: reply override materialization exceeds MaxProperties (%d)", ErrLimitExceeded, b.cfg.limits.MaxProperties)
						}
						if baseBytes > maxBytes {
							return nil, fmt.Errorf("%w: reply override materialization exceeds clone byte budget (%d)", ErrLimitExceeded, maxBytes)
						}
						matchedObj := it.EventObject()
						if matchedObj != nil {
							matchedObj.Remove("RRULE")
							matchedObj.Remove("EXDATE")
							matchedObj.Remove("RDATE")
							foundAttendee := false
							for _, att := range matchedObj.SelectProperties("ATTENDEE") {
								if att.Value() == msg.Sender {
									foundAttendee = true
									att.SetParam("PARTSTAT", partstat)
									break
								}
							}
							if !foundAttendee {
								att := matchedObj.AddProperty("ATTENDEE", msg.Sender)
								att.SetParam("PARTSTAT", partstat)
								if msg.SenderName != "" {
									att.SetParam("CN", msg.SenderName)
								}
							}
							stagedOverrides = append(stagedOverrides, matchedObj)
						}
						delete(pendingTS, ts)
					}
					it.Next()
				}
				if err := it.Err(); err != nil {
					return nil, err
				}
			}
		}
	}

	// Commit staged updates and materialized overrides only after all scans succeed.
	for _, u := range updates {
		foundAttendee := false
		for _, att := range u.ev.SelectProperties("ATTENDEE") {
			if att.Value() == msg.Sender {
				foundAttendee = true
				att.SetParam("PARTSTAT", u.partstat)
				att.SetParam("SCHEDULE-STATUS", requestStatus)
				att.DeleteParam("RSVP")
				break
			}
		}
		if !foundAttendee {
			att := u.ev.AddProperty("ATTENDEE", msg.Sender)
			att.SetParam("PARTSTAT", u.partstat)
			if msg.SenderName != "" {
				att.SetParam("CN", msg.SenderName)
			}
		}
	}
	for _, ov := range stagedOverrides {
		existing.Add(ov)
	}

	return existing, nil
}

type itipAttendeeInfo struct {
	href      string
	name      string
	forceSend string
	instances map[string]itipAttendeeInstance
}

type itipAttendeeInstance struct {
	id       string
	partstat string
}

type itipEventInfo struct {
	uid                    string
	organizer              string
	organizerName          string
	organizerForceSend     string
	organizerScheduleAgent string
	sequence               int
	hasSequence            bool
	status                 string
	exdates                []string
	timezone               *time.Location
	significantChangeHash  string
	instanceOrder          []string
	instances              map[string]*Component
	attendeeOrder          []string
	attendees              map[string]*itipAttendeeInfo
}

// ParseEvent compares calendar and oldCalendar for userHrefs and returns the
// outgoing iTIP messages (REQUEST, CANCEL, or REPLY) to deliver.
//
// PHP equivalent: Sabre\VObject\ITip\Broker::parseEvent.
func (b *ITipBroker) ParseEvent(calendar *VCalendar, userHrefs []string, oldCalendar *VCalendar) ([]*ITipMessage, error) {
	if b.initErr != nil {
		return nil, b.initErr
	}
	if oldCalendar != nil && len(oldCalendar.SelectComponents("VEVENT")) == 0 {
		return nil, nil
	}
	if calendar != nil && len(calendar.SelectComponents("VEVENT")) == 0 {
		return nil, nil
	}

	var oldInfo *itipEventInfo
	var err error
	if oldCalendar != nil {
		oldInfo, err = b.parseEventInfo(oldCalendar)
		if err != nil {
			return nil, err
		}
	} else {
		oldInfo = &itipEventInfo{
			instances: make(map[string]*Component),
			attendees: make(map[string]*itipAttendeeInfo),
		}
	}

	var info *itipEventInfo
	var baseCal *VCalendar
	if calendar != nil {
		info, err = b.parseEventInfo(calendar)
		if err != nil {
			return nil, err
		}
		if len(info.attendees) == 0 && len(oldInfo.attendees) == 0 {
			return nil, nil
		}
		if info.organizer == "" && oldInfo.organizer == "" {
			return nil, nil
		}
		if info.organizer == "" && oldInfo.organizer != "" {
			info.organizer = oldInfo.organizer
			info.organizerName = oldInfo.organizerName
		}
		baseCal = calendar
	} else {
		if oldCalendar == nil {
			return nil, nil
		}
		info = cloneEventInfo(oldInfo)
		baseCal = oldCalendar
		if containsExact(userHrefs, info.organizer) {
			info.attendeeOrder = nil
			info.attendees = make(map[string]*itipAttendeeInfo)
			info.sequence++
			info.hasSequence = true
		} else {
			for _, href := range info.attendeeOrder {
				if containsExact(userHrefs, href) {
					info.attendees[href].instances = map[string]itipAttendeeInstance{
						"master": {id: "master", partstat: "DECLINED"},
					}
					break
				}
			}
		}
	}

	if containsExact(userHrefs, info.organizer) {
		return b.parseEventForOrganizer(baseCal, info, oldInfo)
	}

	for _, href := range info.attendeeOrder {
		if containsExact(userHrefs, href) {
			if oldCalendar != nil {
				return b.parseEventForAttendee(baseCal, info, oldInfo, href), nil
			}
			// New event: only send REPLY if any instance has PARTSTAT != NEEDS-ACTION.
			att := info.attendees[href]
			shouldReply := false
			for _, inst := range att.instances {
				if inst.partstat != "" && inst.partstat != "NEEDS-ACTION" {
					shouldReply = true
					break
				}
			}
			if shouldReply {
				return b.parseEventForAttendee(baseCal, info, oldInfo, href), nil
			}
			return nil, nil
		}
	}
	return nil, nil
}

func (b *ITipBroker) parseEventForOrganizer(cal *VCalendar, info, oldInfo *itipEventInfo) ([]*ITipMessage, error) {
	type mergedAttendee struct {
		href         string
		name         string
		forceSend    string
		oldInstances map[string]itipAttendeeInstance
		newInstances map[string]itipAttendeeInstance
	}
	var order []string
	merged := make(map[string]*mergedAttendee)

	for _, href := range oldInfo.attendeeOrder {
		att := oldInfo.attendees[href]
		order = append(order, href)
		merged[href] = &mergedAttendee{
			href:         href,
			name:         att.name,
			oldInstances: att.instances,
			newInstances: make(map[string]itipAttendeeInstance),
		}
	}
	for _, href := range info.attendeeOrder {
		att := info.attendees[href]
		if m, ok := merged[href]; ok {
			m.name = att.name
			m.forceSend = att.forceSend
			m.newInstances = att.instances
		} else {
			order = append(order, href)
			merged[href] = &mergedAttendee{
				href:         href,
				name:         att.name,
				forceSend:    att.forceSend,
				oldInstances: make(map[string]itipAttendeeInstance),
				newInstances: att.instances,
			}
		}
	}

	maxClonedBytes := b.cfg.limits.MaxInputBytes * 16
	if maxClonedBytes < b.cfg.limits.MaxInputBytes {
		maxClonedBytes = b.cfg.limits.MaxInputBytes
	}
	totalClonedBytes := 0
	totalOutComps := 0
	maxOutComps := b.cfg.limits.MaxComponents * 4
	if maxOutComps < b.cfg.limits.MaxComponents {
		maxOutComps = b.cfg.limits.MaxComponents
	}
	accountMessage := func(c *Component) error {
		comps, _, estBytes := estimateComponentStats(c)
		totalOutComps += comps
		totalClonedBytes += estBytes
		if totalOutComps > maxOutComps {
			return fmt.Errorf("%w: iTIP messages exceed component budget (%d)", ErrLimitExceeded, maxOutComps)
		}
		if totalClonedBytes > maxClonedBytes {
			return fmt.Errorf("%w: iTIP messages exceed clone byte budget (%d)", ErrLimitExceeded, maxClonedBytes)
		}
		return nil
	}

	var messages []*ITipMessage
	for _, href := range order {
		att := merged[href]
		if att.href == info.organizer {
			continue
		}
		msg := &ITipMessage{
			UID:               info.uid,
			Component:         "VEVENT",
			Sequence:          info.sequence,
			HasSequence:       info.hasSequence,
			Sender:            info.organizer,
			SenderName:        info.organizerName,
			Recipient:         att.href,
			RecipientName:     att.name,
			SignificantChange: true,
		}
		icalMsg := NewVCalendar(
			WithLimits(b.cfg.limits),
			WithClock(b.cfg.clock),
			WithUUIDGenerator(b.cfg.uuidGen),
			WithDefaultLocation(b.cfg.defaultLocation),
		)
		for _, vt := range cal.SelectComponents("VTIMEZONE") {
			icalMsg.Add(vt.Clone())
		}

		if len(att.newInstances) == 0 || info.status == "CANCELLED" {
			msg.Method = "CANCEL"
			icalMsg.SetProperty("METHOD", "CANCEL")
			ev := icalMsg.AddComponent("VEVENT", WithoutDefaults())
			ev.AddProperty("UID", info.uid)
			ev.AddProperty("DTSTAMP", cal.nowUTC().Format("20060102T150405Z"))
			ev.AddProperty("SEQUENCE", strconv.Itoa(info.sequence))
			if first := cal.GetComponent("VEVENT"); first != nil {
				if sum := first.GetProperty("SUMMARY"); sum != nil {
					ev.Add(sum.Clone())
				}
				if dts := first.GetProperty("DTSTART"); dts != nil {
					ev.Add(dts.Clone())
				}
				if dte := first.GetProperty("DTEND"); dte != nil {
					ev.Add(dte.Clone())
				} else if dur := first.GetProperty("DURATION"); dur != nil {
					ev.Add(dur.Clone())
				}
			}
			orgParams := map[string][]string{}
			if info.organizerName != "" {
				orgParams["CN"] = []string{info.organizerName}
			}
			ev.AddProperty("ORGANIZER", info.organizer, orgParams)
			attParams := map[string][]string{}
			if att.name != "" {
				attParams["CN"] = []string{att.name}
			}
			ev.AddProperty("ATTENDEE", att.href, attParams)
			msg.Message = icalMsg
			if err := accountMessage(icalMsg.Component); err != nil {
				return nil, err
			}
			messages = append(messages, msg)
			continue
		}

		msg.Method = "REQUEST"
		icalMsg.SetProperty("METHOD", "REQUEST")

		sigChange := att.forceSend == "REQUEST" ||
			len(att.oldInstances) != len(att.newInstances) ||
			oldInfo.significantChangeHash != info.significantChangeHash
		if !sigChange {
			for k := range att.oldInstances {
				if _, ok := att.newInstances[k]; !ok {
					sigChange = true
					break
				}
			}
		}
		msg.SignificantChange = sigChange

		// Add instances in original calendar order.
		for _, instID := range info.instanceOrder {
			if _, included := att.newInstances[instID]; !included {
				continue
			}
			ev := info.instances[instID].Clone()
			if instID == "master" {
				var exceptions []string
				for _, otherID := range info.instanceOrder {
					if otherID == "master" {
						continue
					}
					if _, inc := att.newInstances[otherID]; !inc {
						exceptions = append(exceptions, otherID)
					}
				}
				if len(exceptions) > 0 {
					if exProp := ev.GetProperty("EXDATE"); exProp != nil {
						exProp.SetParts(append(exProp.Parts(), exceptions...))
					} else {
						var exParams map[string][]string
						if dts := ev.GetProperty("DTSTART"); dts != nil {
							if tzid := dts.Param("TZID"); tzid != nil {
								exParams = map[string][]string{"TZID": tzid.Parts()}
							}
						}
						ep := ev.AddProperty("EXDATE", "", exParams)
						ep.SetParts(exceptions)
					}
				}
				if org := ev.GetProperty("ORGANIZER"); org != nil {
					org.DeleteParam("SCHEDULE-FORCE-SEND")
					org.DeleteParam("SCHEDULE-STATUS")
				}
				for _, aProp := range ev.SelectProperties("ATTENDEE") {
					aProp.DeleteParam("SCHEDULE-FORCE-SEND")
					aProp.DeleteParam("SCHEDULE-STATUS")
					if !aProp.HasParam("PARTSTAT") {
						aProp.SetParam("PARTSTAT", "NEEDS-ACTION")
					}
				}
			}
			ev.SetProperty("DTSTAMP", cal.nowUTC().Format("20060102T150405Z"))
			icalMsg.Add(ev)
		}

		msg.Message = icalMsg
		if err := accountMessage(icalMsg.Component); err != nil {
			return nil, err
		}
		messages = append(messages, msg)
	}
	return messages, nil
}

func (b *ITipBroker) parseEventForAttendee(cal *VCalendar, info, oldInfo *itipEventInfo, attendeeHref string) []*ITipMessage {
	if (b.ScheduleAgentServerRules && info.organizerScheduleAgent == "CLIENT") || info.status == "CANCELLED" {
		return nil
	}

	type instStatus struct {
		id        string
		oldStatus string
		newStatus string
	}
	var instOrder []string
	instances := make(map[string]*instStatus)

	if oldAtt, ok := oldInfo.attendees[attendeeHref]; ok {
		for _, id := range oldInfo.instanceOrder {
			if inst, exists := oldAtt.instances[id]; exists {
				instOrder = append(instOrder, id)
				instances[id] = &instStatus{id: id, oldStatus: inst.partstat}
			}
		}
	}
	if newAtt, ok := info.attendees[attendeeHref]; ok {
		for _, id := range info.instanceOrder {
			if inst, exists := newAtt.instances[id]; exists {
				if st, exists2 := instances[id]; exists2 {
					st.newStatus = inst.partstat
				} else {
					instOrder = append(instOrder, id)
					instances[id] = &instStatus{id: id, newStatus: inst.partstat}
				}
			}
		}
		// Handle deletion case where master was synthesized even if not in instanceOrder.
		if inst, exists := newAtt.instances["master"]; exists {
			if st, exists2 := instances["master"]; exists2 {
				st.newStatus = inst.partstat
			} else {
				instOrder = append(instOrder, "master")
				instances["master"] = &instStatus{id: "master", newStatus: inst.partstat}
			}
		}
	}

	// Newly added EXDATEs on master -> DECLINED replies for those dates.
	if masterSt, ok := instances["master"]; ok && masterSt.newStatus != "DECLINED" {
		oldEx := make(map[string]bool, len(oldInfo.exdates))
		for _, e := range oldInfo.exdates {
			oldEx[e] = true
		}
		for _, ex := range info.exdates {
			if !oldEx[ex] {
				if st, exists := instances[ex]; exists {
					st.newStatus = "DECLINED"
				} else {
					instOrder = append(instOrder, ex)
					instances[ex] = &instStatus{id: ex, newStatus: "DECLINED"}
				}
			}
		}
	}

	attName := ""
	if a, ok := info.attendees[attendeeHref]; ok {
		attName = a.name
	}
	msg := &ITipMessage{
		UID:               info.uid,
		Component:         "VEVENT",
		Method:            "REPLY",
		Sequence:          info.sequence,
		HasSequence:       info.hasSequence,
		Sender:            attendeeHref,
		SenderName:        attName,
		Recipient:         info.organizer,
		RecipientName:     info.organizerName,
		SignificantChange: true,
	}
	icalMsg := NewVCalendar(
		WithLimits(b.cfg.limits),
		WithClock(b.cfg.clock),
		WithUUIDGenerator(b.cfg.uuidGen),
		WithDefaultLocation(b.cfg.defaultLocation),
	)
	icalMsg.SetProperty("METHOD", "REPLY")
	for _, vt := range cal.SelectComponents("VTIMEZONE") {
		icalMsg.Add(vt.Clone())
	}

	masterEv := cal.GetComponent("VEVENT")
	added := 0
	for _, id := range instOrder {
		st := instances[id]
		if st.oldStatus == st.newStatus && info.organizerForceSend != "REPLY" {
			continue
		}
		if st.newStatus == "" {
			continue
		}
		ev := icalMsg.AddComponent("VEVENT", WithoutDefaults())
		ev.AddProperty("UID", info.uid)
		ev.AddProperty("DTSTAMP", cal.nowUTC().Format("20060102T150405Z"))
		ev.AddProperty("SEQUENCE", strconv.Itoa(info.sequence))

		if srcEv, ok := info.instances[id]; ok {
			if p := srcEv.GetProperty("DTSTART"); p != nil {
				ev.Add(p.Clone())
			}
			if p := srcEv.GetProperty("DTEND"); p != nil {
				ev.Add(p.Clone())
			} else if p := srcEv.GetProperty("DURATION"); p != nil {
				ev.Add(p.Clone())
			}
			if p := srcEv.GetProperty("SUMMARY"); p != nil {
				ev.Add(p.Clone())
			} else if masterEv != nil {
				if mp := masterEv.GetProperty("SUMMARY"); mp != nil {
					ev.Add(mp.Clone())
				}
			}
		} else {
			// EXDATE-declined occurrence.
			dt, _, isDur, err := ParseICalDateOrDuration(id, info.timezone)
			if err == nil && !isDur {
				var params map[string][]string
				if len(id) <= 8 {
					params = map[string][]string{"VALUE": {"DATE"}}
				}
				p := ev.AddProperty("DTSTART", "", params)
				p.SetDateTime(dt, false)
			}
			if masterEv != nil {
				if mp := masterEv.GetProperty("SUMMARY"); mp != nil {
					ev.Add(mp.Clone())
				}
			}
		}

		if id != "master" {
			var params map[string][]string
			if len(id) <= 8 {
				params = map[string][]string{"VALUE": {"DATE"}}
			}
			ev.AddProperty("RECURRENCE-ID", id, params)
		}

		orgParams := map[string][]string{}
		if info.organizerName != "" {
			orgParams["CN"] = []string{info.organizerName}
		}
		ev.AddProperty("ORGANIZER", info.organizer, orgParams)

		attProp := ev.AddProperty("ATTENDEE", attendeeHref)
		attProp.SetParam("PARTSTAT", st.newStatus)
		if attName != "" {
			attProp.SetParam("CN", attName)
		}
		added++
	}

	if added == 0 {
		return nil
	}
	msg.Message = icalMsg
	return []*ITipMessage{msg}
}

func (b *ITipBroker) parseEventInfo(cal *VCalendar) (*itipEventInfo, error) {
	info := &itipEventInfo{
		organizerScheduleAgent: "SERVER",
		timezone:               time.UTC,
		instances:              make(map[string]*Component),
		attendees:              make(map[string]*itipAttendeeInfo),
	}

	var sigEventProps []string
	firstTZSet := false

	for _, ev := range cal.SelectComponents("VEVENT") {
		uid := ev.GetString("UID")
		if info.uid == "" {
			info.uid = uid
		} else if uid != info.uid {
			return nil, fmt.Errorf("%w: Every VEVENT in a calendar must have the same UID", ErrITip)
		}

		dtStart := ev.GetProperty("DTSTART")
		if dtStart == nil {
			return nil, fmt.Errorf("%w: VEVENT is missing DTSTART", ErrITip)
		}

		if org := ev.GetProperty("ORGANIZER"); org != nil {
			norm := org.NormalizedCalAddress()
			if info.organizer == "" {
				info.organizer = norm
			} else if !strings.EqualFold(info.organizer, norm) {
				return nil, fmt.Errorf("%w: %s vs %s", ErrSameOrganizer, info.organizer, norm)
			}
			if cn := org.Param("CN"); cn != nil {
				info.organizerName = cn.Value()
			}
			if fs := org.Param("SCHEDULE-FORCE-SEND"); fs != nil {
				info.organizerForceSend = strings.ToUpper(fs.Value())
			}
			if sa := org.Param("SCHEDULE-AGENT"); sa != nil {
				info.organizerScheduleAgent = strings.ToUpper(sa.Value())
			} else {
				info.organizerScheduleAgent = "SERVER"
			}
		}

		if !info.hasSequence {
			if seq := ev.GetProperty("SEQUENCE"); seq != nil {
				if n, err := strconv.Atoi(strings.TrimSpace(seq.Value())); err == nil {
					info.sequence = n
					info.hasSequence = true
				}
			}
		}

		var evExdates []string
		for _, ex := range ev.SelectProperties("EXDATE") {
			evExdates = append(evExdates, ex.Parts()...)
		}
		sort.Strings(evExdates)
		info.exdates = append(info.exdates, evExdates...)

		var evRRuleParts []string
		if rr := ev.GetProperty("RRULE"); rr != nil {
			for k, vals := range rr.RecurParts() {
				if k == "INTERVAL" && len(vals) == 1 && vals[0] == "1" {
					continue
				}
				evRRuleParts = append(evRRuleParts, k+"="+strings.Join(vals, ","))
			}
			sort.Strings(evRRuleParts)
		}

		if st := ev.GetProperty("STATUS"); st != nil {
			info.status = strings.ToUpper(st.Value())
		}

		recurID := "master"
		if rid := ev.GetProperty("RECURRENCE-ID"); rid != nil {
			recurID = rid.Value()
			if !firstTZSet {
				if dt, err := rid.DateTime(nil); err == nil {
					info.timezone = dt.Location()
					firstTZSet = true
				}
			}
		} else if !firstTZSet {
			if dt, err := dtStart.DateTime(nil); err == nil {
				info.timezone = dt.Location()
				firstTZSet = true
			}
		}

		if _, exists := info.instances[recurID]; !exists {
			info.instanceOrder = append(info.instanceOrder, recurID)
		}
		info.instances[recurID] = ev

		for _, att := range ev.SelectProperties("ATTENDEE") {
			if b.ScheduleAgentServerRules {
				if sa := att.Param("SCHEDULE-AGENT"); sa != nil && strings.EqualFold(sa.Value(), "CLIENT") {
					continue
				}
			}
			href := att.NormalizedCalAddress()
			partstat := "NEEDS-ACTION"
			if ps := att.Param("PARTSTAT"); ps != nil && ps.Value() != "" {
				partstat = strings.ToUpper(ps.Value())
			}
			ai, exists := info.attendees[href]
			if !exists {
				ai = &itipAttendeeInfo{
					href:      href,
					instances: make(map[string]itipAttendeeInstance),
				}
				info.attendeeOrder = append(info.attendeeOrder, href)
				info.attendees[href] = ai
			}
			if cn := att.Param("CN"); cn != nil {
				ai.name = cn.Value()
			}
			if fs := att.Param("SCHEDULE-FORCE-SEND"); fs != nil {
				ai.forceSend = strings.ToUpper(fs.Value())
			}
			ai.instances[recurID] = itipAttendeeInstance{id: recurID, partstat: partstat}
		}

		// Build significant change string for this VEVENT.
		var sb strings.Builder
		for _, propName := range b.SignificantChangeProperties {
			props := ev.SelectProperties(propName)
			if len(props) == 0 {
				continue
			}
			sb.WriteString(propName)
			sb.WriteByte(':')
			switch propName {
			case "EXDATE":
				sb.WriteString(strings.Join(evExdates, ","))
				sb.WriteByte(';')
			case "RRULE":
				sb.WriteString(strings.Join(evRRuleParts, ","))
				sb.WriteByte(';')
			default:
				for _, p := range props {
					sb.WriteString(p.Value())
					sb.WriteByte(';')
				}
			}
		}
		sigEventProps = append(sigEventProps, sb.String())
	}

	sort.Strings(info.exdates)
	sort.Strings(sigEventProps)
	sum := md5.Sum([]byte(strings.Join(sigEventProps, "")))
	info.significantChangeHash = hex.EncodeToString(sum[:])
	return info, nil
}

func cloneEventInfo(src *itipEventInfo) *itipEventInfo {
	cp := *src
	cp.exdates = append([]string(nil), src.exdates...)
	cp.instanceOrder = append([]string(nil), src.instanceOrder...)
	cp.instances = make(map[string]*Component, len(src.instances))
	for k, v := range src.instances {
		cp.instances[k] = v
	}
	cp.attendeeOrder = append([]string(nil), src.attendeeOrder...)
	cp.attendees = make(map[string]*itipAttendeeInfo, len(src.attendees))
	for k, a := range src.attendees {
		ac := &itipAttendeeInfo{
			href:      a.href,
			name:      a.name,
			forceSend: a.forceSend,
			instances: make(map[string]itipAttendeeInstance, len(a.instances)),
		}
		for ik, iv := range a.instances {
			ac.instances[ik] = iv
		}
		cp.attendees[k] = ac
	}
	return &cp
}

func containsExact(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
