// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"fmt"
	"strconv"
	"strings"
)

type validationRule struct {
	prop string
	rule string // "0", "1", "+", "*", "?"
}

func (c *Component) validationRules() []validationRule {
	switch c.Name {
	case "VCALENDAR":
		return []validationRule{
			{"PRODID", "1"},
			{"VERSION", "1"},
			{"CALSCALE", "?"},
			{"METHOD", "?"},
		}
	case "VCARD":
		return []validationRule{
			{"ADR", "*"},
			{"ANNIVERSARY", "?"},
			{"BDAY", "?"},
			{"CALADRURI", "*"},
			{"CALURI", "*"},
			{"CATEGORIES", "*"},
			{"CLIENTPIDMAP", "*"},
			{"EMAIL", "*"},
			{"FBURL", "*"},
			{"IMPP", "*"},
			{"GENDER", "?"},
			{"GEO", "*"},
			{"KEY", "*"},
			{"KIND", "?"},
			{"LANG", "*"},
			{"LOGO", "*"},
			{"MEMBER", "*"},
			{"N", "?"},
			{"NICKNAME", "*"},
			{"NOTE", "*"},
			{"ORG", "*"},
			{"PHOTO", "*"},
			{"PRODID", "?"},
			{"RELATED", "*"},
			{"REV", "?"},
			{"ROLE", "*"},
			{"SOUND", "*"},
			{"SOURCE", "*"},
			{"TEL", "*"},
			{"TITLE", "*"},
			{"TZ", "*"},
			{"URL", "*"},
			{"VERSION", "1"},
			{"XML", "*"},
			{"UID", "?"},
		}
	case "VEVENT":
		dtstartRule := "1"
		if c.parent != nil && c.parent.Has("METHOD") {
			dtstartRule = "?"
		}
		return []validationRule{
			{"UID", "1"},
			{"DTSTAMP", "1"},
			{"DTSTART", dtstartRule},
			{"CLASS", "?"},
			{"CREATED", "?"},
			{"DESCRIPTION", "?"},
			{"GEO", "?"},
			{"LAST-MODIFIED", "?"},
			{"LOCATION", "?"},
			{"ORGANIZER", "?"},
			{"PRIORITY", "?"},
			{"SEQUENCE", "?"},
			{"STATUS", "?"},
			{"SUMMARY", "?"},
			{"TRANSP", "?"},
			{"URL", "?"},
			{"RECURRENCE-ID", "?"},
			{"RRULE", "?"},
			{"DTEND", "?"},
			{"DURATION", "?"},
			{"ATTACH", "*"},
			{"ATTENDEE", "*"},
			{"CATEGORIES", "*"},
			{"COMMENT", "*"},
			{"CONTACT", "*"},
			{"EXDATE", "*"},
			{"REQUEST-STATUS", "*"},
			{"RELATED-TO", "*"},
			{"RESOURCES", "*"},
			{"RDATE", "*"},
		}
	case "VTODO":
		return []validationRule{
			{"UID", "1"},
			{"DTSTAMP", "1"},
			{"CLASS", "?"},
			{"COMPLETED", "?"},
			{"CREATED", "?"},
			{"DESCRIPTION", "?"},
			{"DTSTART", "?"},
			{"GEO", "?"},
			{"LAST-MODIFIED", "?"},
			{"LOCATION", "?"},
			{"ORGANIZER", "?"},
			{"PERCENT-COMPLETE", "?"},
			{"PRIORITY", "?"},
			{"RECURRENCE-ID", "?"},
			{"SEQUENCE", "?"},
			{"STATUS", "?"},
			{"SUMMARY", "?"},
			{"URL", "?"},
			{"RRULE", "?"},
			{"DUE", "?"},
			{"DURATION", "?"},
			{"ATTACH", "*"},
			{"ATTENDEE", "*"},
			{"CATEGORIES", "*"},
			{"COMMENT", "*"},
			{"CONTACT", "*"},
			{"EXDATE", "*"},
			{"REQUEST-STATUS", "*"},
			{"RELATED-TO", "*"},
			{"RESOURCES", "*"},
			{"RDATE", "*"},
		}
	case "VJOURNAL":
		return []validationRule{
			{"UID", "1"},
			{"DTSTAMP", "1"},
			{"CLASS", "?"},
			{"CREATED", "?"},
			{"DTSTART", "?"},
			{"LAST-MODIFIED", "?"},
			{"ORGANIZER", "?"},
			{"RECURRENCE-ID", "?"},
			{"SEQUENCE", "?"},
			{"STATUS", "?"},
			{"SUMMARY", "?"},
			{"URL", "?"},
			{"RRULE", "?"},
			{"ATTACH", "*"},
			{"ATTENDEE", "*"},
			{"CATEGORIES", "*"},
			{"COMMENT", "*"},
			{"CONTACT", "*"},
			{"DESCRIPTION", "*"},
			{"EXDATE", "*"},
			{"RELATED-TO", "*"},
			{"RDATE", "*"},
		}
	case "VFREEBUSY":
		return []validationRule{
			{"UID", "1"},
			{"DTSTAMP", "1"},
			{"CONTACT", "?"},
			{"DTSTART", "?"},
			{"DTEND", "?"},
			{"ORGANIZER", "?"},
			{"URL", "?"},
			{"ATTENDEE", "*"},
			{"COMMENT", "*"},
			{"FREEBUSY", "*"},
			{"REQUEST-STATUS", "*"},
		}
	case "VTIMEZONE":
		return []validationRule{
			{"TZID", "1"},
			{"LAST-MODIFIED", "?"},
			{"TZURL", "?"},
			{"STANDARD", "*"},
			{"DAYLIGHT", "*"},
		}
	case "VALARM":
		return []validationRule{
			{"ACTION", "1"},
			{"TRIGGER", "1"},
			{"DURATION", "?"},
			{"REPEAT", "?"},
			{"ATTACH", "?"},
		}
	case "VAVAILABILITY":
		return []validationRule{
			{"UID", "1"},
			{"DTSTAMP", "1"},
			{"BUSYTYPE", "?"},
			{"CLASS", "?"},
			{"CREATED", "?"},
			{"DESCRIPTION", "?"},
			{"DTSTART", "?"},
			{"LAST-MODIFIED", "?"},
			{"ORGANIZER", "?"},
			{"PRIORITY", "?"},
			{"SEQUENCE", "?"},
			{"SUMMARY", "?"},
			{"URL", "?"},
			{"DTEND", "?"},
			{"DURATION", "?"},
			{"CATEGORIES", "*"},
			{"COMMENT", "*"},
			{"CONTACT", "*"},
		}
	case "AVAILABLE":
		return []validationRule{
			{"UID", "1"},
			{"DTSTART", "1"},
			{"DTSTAMP", "1"},
			{"DTEND", "?"},
			{"DURATION", "?"},
			{"CREATED", "?"},
			{"DESCRIPTION", "?"},
			{"LAST-MODIFIED", "?"},
			{"RECURRENCE-ID", "?"},
			{"RRULE", "?"},
			{"SUMMARY", "?"},
			{"CATEGORIES", "*"},
			{"COMMENT", "*"},
			{"CONTACT", "*"},
			{"EXDATE", "*"},
			{"RDATE", "*"},
			{"AVAILABLE", "*"},
		}
	default:
		return nil
	}
}

// Validate checks this component and its descendants against RFC 5545 / RFC
// 6350 rules (and optional CalDAV/CardDAV profiles). When ValidateRepair is
// passed, supported defects are repaired in place and reported with
// LevelRepaired (1).
//
// PHP equivalent: Sabre\VObject\Component::validate and subclass overrides.
func (c *Component) Validate(options ValidateOption) []ValidationMessage {
	if c == nil {
		return nil
	}
	if c.Name == "VCARD" {
		return c.validateVCard(options)
	}
	messages := c.validateBase(options)
	switch c.Name {
	case "VCALENDAR":
		messages = append(messages, c.validateVCalendar(options)...)
	case "VTODO":
		messages = append(messages, c.validateVTodo()...)
	case "VAVAILABILITY", "AVAILABLE":
		if c.Has("DTEND") && c.Has("DURATION") {
			messages = append(messages, ValidationMessage{
				Level:   LevelError,
				Message: "DTEND and DURATION cannot both be present",
				Node:    c,
			})
		}
	}
	return messages
}

func (c *Component) validateBase(options ValidateOption) []ValidationMessage {
	rules := c.validationRules()
	defaults := make(map[string]string)
	for _, kv := range c.getDefaults() {
		defaults[kv.k] = kv.v
	}

	counters := make(map[string]int)
	var messages []ValidationMessage
	for _, child := range c.Children() {
		var name string
		switch ch := child.(type) {
		case *Property:
			name = strings.ToUpper(ch.Name)
		case *Component:
			name = strings.ToUpper(ch.Name)
		}
		counters[name]++
		messages = append(messages, child.Validate(options)...)
	}

	repair := (options & ValidateRepair) != 0
	for _, r := range rules {
		count := counters[r.prop]
		switch r.rule {
		case "0":
			if count > 0 {
				messages = append(messages, ValidationMessage{
					Level:   LevelError,
					Message: r.prop + " MUST NOT appear in a " + c.Name + " component",
					Node:    c,
				})
			}
		case "1":
			if count == 0 {
				level := LevelError
				if repair {
					if defVal, ok := defaults[r.prop]; ok {
						c.AddProperty(r.prop, defVal)
						level = LevelRepaired
					}
				}
				messages = append(messages, ValidationMessage{
					Level:   level,
					Message: r.prop + " MUST appear exactly once in a " + c.Name + " component",
					Node:    c,
				})
			} else if count > 1 {
				level := LevelError
				if repair {
					props := c.SelectProperties(r.prop)
					if len(props) > 1 && allPropertiesIdentical(props) {
						keep := props[0]
						c.Remove(r.prop)
						c.Add(keep)
						level = LevelRepaired
					}
				}
				messages = append(messages, ValidationMessage{
					Level:   level,
					Message: r.prop + " MUST appear exactly once in a " + c.Name + " component",
					Node:    c,
				})
			}
		case "+":
			if count < 1 {
				messages = append(messages, ValidationMessage{
					Level:   LevelError,
					Message: r.prop + " MUST appear at least once in a " + c.Name + " component",
					Node:    c,
				})
			}
		case "?":
			if count > 1 {
				level := LevelError
				if repair {
					props := c.SelectProperties(r.prop)
					if len(props) > 1 && allPropertiesIdentical(props) {
						keep := props[0]
						c.Remove(r.prop)
						c.Add(keep)
						level = LevelRepaired
					}
				}
				messages = append(messages, ValidationMessage{
					Level:   level,
					Message: r.prop + " MUST NOT appear more than once in a " + c.Name + " component",
					Node:    c,
				})
			}
		}
	}
	return messages
}

func allPropertiesIdentical(props []*Property) bool {
	if len(props) <= 1 {
		return true
	}
	first := props[0].Serialize()
	for _, p := range props[1:] {
		if p.Serialize() != first {
			return false
		}
	}
	return true
}

func (c *Component) validateVCalendar(options ValidateOption) []ValidationMessage {
	var warnings []ValidationMessage
	if ver := c.GetProperty("VERSION"); ver != nil {
		if ver.Value() != "2.0" {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: "Only iCalendar version 2.0 as defined in rfc5545 is supported.",
				Node:    c,
			})
		}
	}

	type uidInfo struct {
		count     int
		hasMaster int
	}
	uidList := make(map[string]*uidInfo)
	componentsFound := 0
	componentTypes := make(map[string]struct{})
	componentTypeCount := 0

	for _, child := range c.Components() {
		componentsFound++
		if child.Name != "VEVENT" && child.Name != "VTODO" && child.Name != "VJOURNAL" {
			continue
		}
		componentTypes[child.Name] = struct{}{}
		componentTypeCount++

		uid := child.GetString("UID")
		isMaster := 1
		if child.Has("RECURRENCE-ID") {
			isMaster = 0
		}
		if info, ok := uidList[uid]; ok {
			info.count++
			if isMaster == 1 && info.hasMaster > 0 {
				warnings = append(warnings, ValidationMessage{
					Level:   LevelError,
					Message: "More than one master object was found for the object with UID " + uid,
					Node:    c,
				})
			}
			info.hasMaster += isMaster
		} else {
			uidList[uid] = &uidInfo{count: 1, hasMaster: isMaster}
		}
	}

	if componentsFound == 0 {
		warnings = append(warnings, ValidationMessage{
			Level:   LevelError,
			Message: "An iCalendar object must have at least 1 component.",
			Node:    c,
		})
	}

	if (options & ValidateProfileCalDAV) != 0 {
		if len(uidList) > 1 {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: "A calendar object on a CalDAV server may only have components with the same UID.",
				Node:    c,
			})
		}
		if componentTypeCount == 0 {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: "A calendar object on a CalDAV server must have at least 1 component (VTODO, VEVENT, VJOURNAL).",
				Node:    c,
			})
		}
		if len(componentTypes) > 1 {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: "A calendar object on a CalDAV server may only have 1 type of component (VEVENT, VTODO or VJOURNAL).",
				Node:    c,
			})
		}
		if c.Has("METHOD") {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: "A calendar object on a CalDAV server MUST NOT have a METHOD property.",
				Node:    c,
			})
		}
	}
	return warnings
}

func (c *Component) validateVCard(options ValidateOption) []ValidationMessage {
	var warnings []ValidationMessage
	repair := (options & ValidateRepair) != 0
	carddav := (options & ValidateProfileCardDAV) != 0

	versions := c.SelectProperties("VERSION")
	if len(versions) == 1 {
		ver := versions[0].Value()
		if ver != "2.1" && ver != "3.0" && ver != "4.0" {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: "Only vcard version 4.0 (RFC6350), version 3.0 (RFC2426) or version 2.1 (icm-vcard-2.1) are supported.",
				Node:    c,
			})
			if repair {
				c.SetProperty("VERSION", "2.1")
			}
		}
		if ver == "2.1" && carddav {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: "CardDAV servers are not allowed to accept vCard 2.1.",
				Node:    c,
			})
		}
	}

	uids := c.SelectProperties("UID")
	if len(uids) == 0 {
		level := LevelWarning
		msg := "Adding a UID to a vCard property is recommended."
		if carddav {
			level = LevelError
			msg = "vCards on CardDAV servers MUST have a UID property."
		}
		if repair {
			c.SetProperty("UID", c.nextUUID())
			level = LevelRepaired
		}
		warnings = append(warnings, ValidationMessage{
			Level:   level,
			Message: msg,
			Node:    c,
		})
	}

	fns := c.SelectProperties("FN")
	if len(fns) != 1 {
		repaired := false
		if repair && len(fns) == 0 {
			if nProp := c.GetProperty("N"); nProp != nil {
				parts := strings.Split(nProp.Value(), ";")
				if len(parts) > 1 && parts[1] != "" {
					c.SetProperty("FN", parts[1]+" "+parts[0])
				} else if len(parts) > 0 {
					c.SetProperty("FN", parts[0])
				}
				repaired = true
			} else if org := c.GetProperty("ORG"); org != nil {
				c.SetProperty("FN", org.Value())
				repaired = true
			} else if nick := c.GetProperty("NICKNAME"); nick != nil {
				c.SetProperty("FN", nick.Value())
				repaired = true
			} else if email := c.GetProperty("EMAIL"); email != nil {
				c.SetProperty("FN", email.Value())
				repaired = true
			}
		}
		level := LevelError
		if repaired {
			level = LevelRepaired
		}
		warnings = append(warnings, ValidationMessage{
			Level:   level,
			Message: "The FN property must appear in the VCARD component exactly 1 time",
			Node:    c,
		})
	}

	// Sabre runs parent::validate($options) and merges $warnings after it.
	base := c.validateBase(options)
	return append(base, warnings...)
}

func (c *Component) validateVTodo() []ValidationMessage {
	var out []ValidationMessage
	due := c.GetProperty("DUE")
	dtStart := c.GetProperty("DTSTART")
	if due != nil && dtStart != nil {
		if due.ValueType() != dtStart.ValueType() {
			out = append(out, ValidationMessage{
				Level:   LevelError,
				Message: "The value type (DATE or DATE-TIME) must be identical for DUE and DTSTART",
				Node:    due,
			})
		} else {
			dueTime, err1 := due.DateTime(nil)
			startTime, err2 := dtStart.DateTime(nil)
			if err1 == nil && err2 == nil && dueTime.Before(startTime) {
				out = append(out, ValidationMessage{
					Level:   LevelError,
					Message: "DUE must occur after DTSTART",
					Node:    due,
				})
			}
		}
	}
	return out
}

// Validate checks this property against RFC 5545 / RFC 6350 rules (UTF-8,
// control characters, property name syntax, ENCODING validity, structured text
// minimum field counts, DATE/DATE-TIME syntax, and RRULE syntax).
//
// PHP equivalent: Sabre\VObject\Property::validate and subclass overrides.
func (p *Property) Validate(options ValidateOption) []ValidationMessage {
	if p == nil {
		return nil
	}
	repair := (options & ValidateRepair) != 0
	var warnings []ValidationMessage

	// 1. UTF-8 and control character check.
	raw := p.RawMimeDirValue()
	if !IsUTF8(raw) {
		level := LevelError
		if repair {
			_ = p.SetRawMimeDirValue(ConvertToUTF8(raw))
			level = LevelRepaired
		}
		var msg string
		if ctrl, ok := firstControlByte(raw); ok {
			msg = fmt.Sprintf("Property contained a control character (0x%02x)", ctrl)
		} else {
			msg = "Property is not valid UTF-8! " + raw
		}
		warnings = append(warnings, ValidationMessage{
			Level:   level,
			Message: msg,
			Node:    p,
		})
	}

	// 2. Property name check: only A-Z, 0-9, and -.
	if !isValidPropertyName(p.Name) {
		level := LevelError
		if repair {
			level = LevelRepaired
		}
		warnings = append(warnings, ValidationMessage{
			Level:   level,
			Message: "The property name: " + p.Name + " contains invalid characters. Only A-Z, 0-9 and - are allowed",
			Node:    p,
		})
		if repair {
			repaired := strings.ToUpper(strings.ReplaceAll(p.Name, "_", "-"))
			var clean strings.Builder
			for i := 0; i < len(repaired); i++ {
				c := repaired[i]
				if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
					clean.WriteByte(c)
				}
			}
			p.Name = clean.String()
		}
	}

	// 3. ENCODING parameter validation.
	if enc := p.Param("ENCODING"); enc != nil {
		docType := DocumentUnknown
		if p.root != nil {
			docType = p.root.DocumentType()
		}
		if docType == VCard40 {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: "ENCODING parameter is not valid in vCard 4.",
				Node:    p,
			})
		} else {
			encVal := enc.Value()
			var allowed []string
			switch docType {
			case ICalendar20:
				allowed = []string{"8BIT", "BASE64"}
			case VCard21:
				allowed = []string{"QUOTED-PRINTABLE", "BASE64", "8BIT"}
			case VCard30:
				allowed = []string{"B"}
				if repair && strings.EqualFold(encVal, "BASE64") {
					encVal = "B"
					p.SetParam("ENCODING", "B")
					warnings = append(warnings, ValidationMessage{
						Level:   LevelRepaired,
						Message: "ENCODING=BASE64 has been transformed to ENCODING=B.",
						Node:    p,
					})
				}
			}
			if len(allowed) > 0 && !containsUpper(allowed, encVal) {
				warnings = append(warnings, ValidationMessage{
					Level:   LevelError,
					Message: "ENCODING=" + strings.ToUpper(encVal) + " is not valid for this document type.",
					Node:    p,
				})
			}
		}
	}

	// 4. Inner parameters.
	for _, param := range p.rawParameters() {
		warnings = append(warnings, param.Validate(options)...)
	}

	// 5. Subclass-specific validation.
	switch p.kind {
	case kindText, kindFlatText, kindUnknown, kindVCardPhoneNumber:
		if minCount, ok := minimumPropertyValues[p.Name]; ok && p.kind == kindText {
			parts := p.Parts()
			if len(parts) < minCount {
				level := LevelError
				if repair {
					level = LevelRepaired
					padded := make([]string, minCount)
					copy(padded, parts)
					p.SetParts(padded)
				}
				warnings = append(warnings, ValidationMessage{
					Level:   level,
					Message: fmt.Sprintf("The %s property must have at least %d values. It only has %d", p.Name, minCount, len(parts)),
					Node:    p,
				})
			}
		}

	case kindICalDateTime, kindICalDate:
		vt := p.ValueType()
		for _, val := range p.Parts() {
			var err error
			if vt == "DATE" {
				_, err = ParseDate(val, nil)
			} else {
				_, err = ParseDateTime(val, nil)
			}
			if err != nil {
				warnings = append(warnings, ValidationMessage{
					Level:   LevelError,
					Message: fmt.Sprintf("The supplied value (%s) is not a correct %s", val, vt),
					Node:    p,
				})
				break
			}
		}

	case kindVCardDateAndOrTime, kindVCardDate, kindVCardDateTime:
		val := p.Value()
		if _, err := ParseVCardDateTime(val); err != nil {
			warnings = append(warnings, ValidationMessage{
				Level:   LevelError,
				Message: fmt.Sprintf("The supplied value (%s) is not a correct DATE-AND-OR-TIME property", val),
				Node:    p,
			})
		}

	case kindICalRecur:
		warnings = append(warnings, p.validateRecur(repair)...)
	}

	return warnings
}

func (p *Property) validateRecur(repair bool) []ValidationMessage {
	var warnings []ValidationMessage
	lvl := LevelError
	if repair {
		lvl = LevelRepaired
	}
	newOrder := make([]string, 0, len(p.recurOrder))
	newParts := make(map[string][]string, len(p.recurParts))

	for _, k := range p.recurOrder {
		vals := p.recurParts[k]
		if len(vals) == 0 || (len(vals) == 1 && vals[0] == "") {
			warnings = append(warnings, ValidationMessage{
				Level:   lvl,
				Message: "Invalid value for " + k + " in " + p.Name,
				Node:    p,
			})
			if !repair {
				newOrder = append(newOrder, k)
				newParts[k] = vals
			}
			continue
		}
		switch k {
		case "BYMONTH":
			kept := make([]string, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < 1 || n > 12 {
					warnings = append(warnings, ValidationMessage{
						Level:   lvl,
						Message: "BYMONTH in RRULE must have value(s) between 1 and 12!",
						Node:    p,
					})
					if !repair {
						kept = append(kept, v)
					}
				} else {
					kept = append(kept, v)
				}
			}
			if len(kept) > 0 {
				newOrder = append(newOrder, k)
				newParts[k] = kept
			}
		case "BYWEEKNO":
			kept := make([]string, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < -53 || n == 0 || n > 53 {
					warnings = append(warnings, ValidationMessage{
						Level:   lvl,
						Message: "BYWEEKNO in RRULE must have value(s) from -53 to -1, or 1 to 53!",
						Node:    p,
					})
					if !repair {
						kept = append(kept, v)
					}
				} else {
					kept = append(kept, v)
				}
			}
			if len(kept) > 0 {
				newOrder = append(newOrder, k)
				newParts[k] = kept
			}
		case "BYYEARDAY":
			kept := make([]string, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < -366 || n == 0 || n > 366 {
					warnings = append(warnings, ValidationMessage{
						Level:   lvl,
						Message: "BYYEARDAY in RRULE must have value(s) from -366 to -1, or 1 to 366!",
						Node:    p,
					})
					if !repair {
						kept = append(kept, v)
					}
				} else {
					kept = append(kept, v)
				}
			}
			if len(kept) > 0 {
				newOrder = append(newOrder, k)
				newParts[k] = kept
			}
		default:
			newOrder = append(newOrder, k)
			newParts[k] = vals
		}
	}

	if _, hasFreq := newParts["FREQ"]; !hasFreq {
		warnings = append(warnings, ValidationMessage{
			Level:   lvl,
			Message: "FREQ is required in " + p.Name,
			Node:    p,
		})
		if repair && p.parent != nil {
			p.parent.RemoveNode(p)
		}
	}
	if repair {
		p.recurOrder = newOrder
		p.recurParts = newParts
	}
	return warnings
}

func isValidPropertyName(name string) bool {
	if len(name) == 0 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-') {
			return false
		}
	}
	return true
}

func containsUpper(list []string, target string) bool {
	u := strings.ToUpper(target)
	for _, s := range list {
		if s == u {
			return true
		}
	}
	return false
}
