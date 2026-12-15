// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"encoding/base64"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type propKind int

const (
	kindUnknown propKind = iota
	kindText
	kindFlatText
	kindBinary
	kindBoolean
	kindFloat
	kindInteger
	kindTime
	kindUri
	kindUtcOffset
	kindCalAddress
	kindICalDate
	kindICalDateTime
	kindICalDuration
	kindICalPeriod
	kindICalRecur
	kindVCardDate
	kindVCardDateTime
	kindVCardDateAndOrTime
	kindVCardLanguageTag
	kindVCardPhoneNumber
	kindVCardTimeStamp
)

var structuredTextProperties = map[string]bool{
	"N":              true,
	"ADR":            true,
	"ORG":            true,
	"GENDER":         true,
	"CLIENTPIDMAP":   true,
	"REQUEST-STATUS": true,
}

var minimumPropertyValues = map[string]int{
	"N":   5,
	"ADR": 7,
}

var vcalendarValueMap = map[string]propKind{
	"BINARY":      kindBinary,
	"BOOLEAN":     kindBoolean,
	"CAL-ADDRESS": kindCalAddress,
	"DATE":        kindICalDate,
	"DATE-TIME":   kindICalDateTime,
	"DURATION":    kindICalDuration,
	"FLOAT":       kindFloat,
	"INTEGER":     kindInteger,
	"PERIOD":      kindICalPeriod,
	"RECUR":       kindICalRecur,
	"TEXT":        kindText,
	"TIME":        kindTime,
	"UNKNOWN":     kindUnknown,
	"URI":         kindUri,
	"UTC-OFFSET":  kindUtcOffset,
}

var vcalendarPropertyMap = map[string]propKind{
	"CALSCALE":         kindFlatText,
	"METHOD":           kindFlatText,
	"PRODID":           kindFlatText,
	"VERSION":          kindFlatText,
	"ATTACH":           kindUri,
	"CATEGORIES":       kindText,
	"CLASS":            kindFlatText,
	"COMMENT":          kindFlatText,
	"DESCRIPTION":      kindFlatText,
	"GEO":              kindFloat,
	"LOCATION":         kindFlatText,
	"PERCENT-COMPLETE": kindInteger,
	"PRIORITY":         kindInteger,
	"RESOURCES":        kindText,
	"STATUS":           kindFlatText,
	"SUMMARY":          kindFlatText,
	"COMPLETED":        kindICalDateTime,
	"DTEND":            kindICalDateTime,
	"DUE":              kindICalDateTime,
	"DTSTART":          kindICalDateTime,
	"DURATION":         kindICalDuration,
	"FREEBUSY":         kindICalPeriod,
	"TRANSP":           kindFlatText,
	"TZID":             kindFlatText,
	"TZNAME":           kindFlatText,
	"TZOFFSETFROM":     kindUtcOffset,
	"TZOFFSETTO":       kindUtcOffset,
	"TZURL":            kindUri,
	"ATTENDEE":         kindCalAddress,
	"CONTACT":          kindFlatText,
	"ORGANIZER":        kindCalAddress,
	"RECURRENCE-ID":    kindICalDateTime,
	"RELATED-TO":       kindFlatText,
	"URL":              kindUri,
	"UID":              kindFlatText,
	"EXDATE":           kindICalDateTime,
	"RDATE":            kindICalDateTime,
	"RRULE":            kindICalRecur,
	"EXRULE":           kindICalRecur,
	"ACTION":           kindFlatText,
	"REPEAT":           kindInteger,
	"TRIGGER":          kindICalDuration,
	"CREATED":          kindICalDateTime,
	"DTSTAMP":          kindICalDateTime,
	"LAST-MODIFIED":    kindICalDateTime,
	"SEQUENCE":         kindInteger,
	"REQUEST-STATUS":   kindText,
	"ALARM-AGENT":      kindText,
	"ACKNOWLEDGED":     kindICalDateTime,
	"PROXIMITY":        kindText,
	"DEFAULT-ALARM":    kindBoolean,
	"BUSYTYPE":         kindText,
}

var vcardValueMap = map[string]propKind{
	"BINARY":           kindBinary,
	"BOOLEAN":          kindBoolean,
	"CONTENT-ID":       kindFlatText,
	"DATE":             kindVCardDate,
	"DATE-TIME":        kindVCardDateTime,
	"DATE-AND-OR-TIME": kindVCardDateAndOrTime,
	"FLOAT":            kindFloat,
	"INTEGER":          kindInteger,
	"LANGUAGE-TAG":     kindVCardLanguageTag,
	"PHONE-NUMBER":     kindVCardPhoneNumber,
	"TIMESTAMP":        kindVCardTimeStamp,
	"TEXT":             kindText,
	"TIME":             kindTime,
	"UNKNOWN":          kindUnknown,
	"URI":              kindUri,
	"URL":              kindUri,
	"UTC-OFFSET":       kindUtcOffset,
}

var vcardPropertyMap = map[string]propKind{
	"N":             kindText,
	"FN":            kindFlatText,
	"PHOTO":         kindBinary,
	"BDAY":          kindVCardDateAndOrTime,
	"ADR":           kindText,
	"LABEL":         kindFlatText,
	"TEL":           kindFlatText,
	"EMAIL":         kindFlatText,
	"MAILER":        kindFlatText,
	"GEO":           kindFlatText,
	"TITLE":         kindFlatText,
	"ROLE":          kindFlatText,
	"LOGO":          kindBinary,
	"ORG":           kindText,
	"NOTE":          kindFlatText,
	"REV":           kindVCardTimeStamp,
	"SOUND":         kindFlatText,
	"URL":           kindUri,
	"UID":           kindFlatText,
	"VERSION":       kindFlatText,
	"KEY":           kindFlatText,
	"TZ":            kindText,
	"CATEGORIES":    kindText,
	"SORT-STRING":   kindFlatText,
	"PRODID":        kindFlatText,
	"NICKNAME":      kindText,
	"CLASS":         kindFlatText,
	"FBURL":         kindUri,
	"CAPURI":        kindUri,
	"CALURI":        kindUri,
	"CALADRURI":     kindUri,
	"IMPP":          kindUri,
	"SOURCE":        kindUri,
	"XML":           kindFlatText,
	"ANNIVERSARY":   kindVCardDateAndOrTime,
	"CLIENTPIDMAP":  kindText,
	"LANG":          kindVCardLanguageTag,
	"GENDER":        kindText,
	"KIND":          kindFlatText,
	"MEMBER":        kindUri,
	"RELATED":       kindUri,
	"BIRTHPLACE":    kindFlatText,
	"DEATHPLACE":    kindFlatText,
	"DEATHDATE":     kindVCardDateAndOrTime,
	"EXPERTISE":     kindFlatText,
	"HOBBY":         kindFlatText,
	"INTEREST":      kindFlatText,
	"ORG-DIRECTORY": kindFlatText,
}

// Property represents a single iCalendar or vCard property with its optional
// group, parameters, typed value, and source line metadata.
//
// PHP equivalent: Sabre\VObject\Property and its subclasses.
type Property struct {
	Name       string
	Group      string
	Delimiter  string
	LineIndex  int
	LineString string

	kind       propKind
	root       *Component
	parent     *Component
	paramOrder []string
	params     map[string]*Parameter

	// Value storage by kind:
	parts      []string
	subParts   map[int][]string // optional multi-value sub-items inside structured text parts
	rawBinary  []byte
	boolVal    bool
	hasValue   bool
	recurOrder []string
	recurParts map[string][]string
}

func (*Property) nodeMarker() {}

func (c *Component) resolvePropertyKind(name, valueType string) propKind {
	r := c.docRoot()
	isVCard := r != nil && r.Name == "VCARD"
	if valueType != "" {
		vt := strings.ToUpper(valueType)
		if isVCard {
			if k, ok := vcardValueMap[vt]; ok {
				return k
			}
		} else {
			if k, ok := vcalendarValueMap[vt]; ok {
				return k
			}
		}
	}
	if isVCard {
		k, ok := vcardPropertyMap[name]
		if !ok {
			return kindUnknown
		}
		if k == kindBinary && r.DocumentType() == VCard40 {
			return kindUri
		}
		return k
	}
	if k, ok := vcalendarPropertyMap[name]; ok {
		return k
	}
	return kindUnknown
}

func defaultDelimiterForKind(k propKind, name string) string {
	switch k {
	case kindText, kindUnknown:
		if structuredTextProperties[name] {
			return ";"
		}
		return ","
	case kindFlatText, kindVCardPhoneNumber:
		return ","
	case kindFloat:
		return ";"
	case kindICalDateTime, kindICalDate, kindICalDuration, kindICalPeriod:
		return ","
	case kindICalRecur:
		return ";"
	default:
		return ""
	}
}

// CreateProperty constructs a property bound to c's document root without adding
// it to c. Group prefixes (e.g. "item1.EMAIL") are split cleanly.
//
// PHP equivalent: Sabre\VObject\Document::createProperty.
func (c *Component) CreateProperty(name, value string, params map[string][]string, valueType string) *Property {
	group := ""
	propName := name
	if idx := strings.IndexByte(name, '.'); idx >= 0 {
		group = name[:idx]
		propName = name[idx+1:]
	}
	propName = strings.ToUpper(propName)

	if valueType == "" && params != nil {
		if vals, ok := params["VALUE"]; ok && len(vals) > 0 {
			valueType = vals[0]
		}
	}

	k := c.resolvePropertyKind(propName, valueType)
	p := &Property{
		Name:      propName,
		Group:     group,
		Delimiter: defaultDelimiterForKind(k, propName),
		kind:      k,
		root:      c.docRoot(),
		params:    make(map[string]*Parameter),
	}
	if params != nil {
		// Deterministic parameter addition order when constructed from map:
		// callers needing custom order can use AddParam/SetParam.
		for _, pk := range sortedMapKeys(params) {
			p.AddParam(pk, params[pk]...)
		}
	}
	if value != "" {
		p.SetValue(value)
	}
	return p
}

func sortedMapKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// insertion sort for small maps without extra imports
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

// ValueType returns the RFC 5545 / RFC 6350 value type string (e.g. "TEXT",
// "DATE-TIME", "DATE", "URI", "BINARY", "RECUR", "UNKNOWN").
//
// PHP equivalent: Sabre\VObject\Property::getValueType.
func (p *Property) ValueType() string {
	switch p.kind {
	case kindText, kindFlatText:
		return "TEXT"
	case kindBinary:
		return "BINARY"
	case kindBoolean:
		return "BOOLEAN"
	case kindFloat:
		return "FLOAT"
	case kindInteger:
		return "INTEGER"
	case kindTime:
		return "TIME"
	case kindUri:
		return "URI"
	case kindUtcOffset:
		return "UTC-OFFSET"
	case kindCalAddress:
		return "CAL-ADDRESS"
	case kindICalDate:
		return "DATE"
	case kindICalDateTime:
		if p.HasTime() {
			return "DATE-TIME"
		}
		return "DATE"
	case kindICalDuration:
		return "DURATION"
	case kindICalPeriod:
		return "PERIOD"
	case kindICalRecur:
		return "RECUR"
	case kindVCardDate:
		return "DATE"
	case kindVCardDateTime:
		return "DATE-TIME"
	case kindVCardDateAndOrTime:
		return "DATE-AND-OR-TIME"
	case kindVCardLanguageTag:
		return "LANGUAGE-TAG"
	case kindVCardPhoneNumber:
		return "PHONE-NUMBER"
	case kindVCardTimeStamp:
		return "TIMESTAMP"
	default:
		return "UNKNOWN"
	}
}

// Value returns the string representation of this property's value.
//
// PHP equivalent: Sabre\VObject\Property::getValue / __toString.
func (p *Property) Value() string {
	if p == nil || !p.hasValue {
		return ""
	}
	switch p.kind {
	case kindBinary:
		return string(p.rawBinary)
	case kindBoolean:
		if p.boolVal {
			return "TRUE"
		}
		return "FALSE"
	case kindICalRecur:
		return p.RawMimeDirValue()
	default:
		if len(p.parts) == 0 {
			return ""
		}
		if len(p.parts) == 1 && len(p.subParts) == 0 {
			return p.parts[0]
		}
		return p.RawMimeDirValue()
	}
}

// String returns Value().
func (p *Property) String() string {
	return p.Value()
}

// Parts returns the property's value parts.
//
// PHP equivalent: Sabre\VObject\Property::getParts.
func (p *Property) Parts() []string {
	if p == nil || !p.hasValue {
		return nil
	}
	switch p.kind {
	case kindBinary:
		return []string{string(p.rawBinary)}
	case kindBoolean:
		if p.boolVal {
			return []string{"TRUE"}
		}
		return []string{"FALSE"}
	default:
		out := make([]string, len(p.parts))
		copy(out, p.parts)
		return out
	}
}

// SetValue sets a single string value on p. For RECUR properties, parses the
// RRULE string into key/value parts.
//
// PHP equivalent: Sabre\VObject\Property::setValue.
func (p *Property) SetValue(v string) {
	p.invalidateVersionCache()
	p.hasValue = true
	p.subParts = nil
	switch p.kind {
	case kindBinary:
		p.rawBinary = []byte(v)
	case kindBoolean:
		p.boolVal = strings.EqualFold(v, "TRUE") || v == "1"
	case kindICalRecur:
		_ = p.SetRawMimeDirValue(v)
	case kindFloat:
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			p.parts = []string{formatFloat(f)}
		} else {
			p.parts = []string{v}
		}
	case kindInteger:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			p.parts = []string{strconv.Itoa(n)}
		} else {
			p.parts = []string{"0"}
		}
	default:
		p.parts = []string{v}
	}
}

// SetParts sets multi-value parts on p.
//
// PHP equivalent: Sabre\VObject\Property::setParts.
func (p *Property) SetParts(parts []string) {
	p.invalidateVersionCache()
	p.subParts = nil
	if len(parts) == 0 {
		p.hasValue = false
		p.parts = nil
		p.rawBinary = nil
		return
	}
	p.hasValue = true
	switch p.kind {
	case kindBinary:
		p.rawBinary = []byte(parts[0])
	case kindBoolean:
		p.boolVal = strings.EqualFold(parts[0], "TRUE") || parts[0] == "1"
	case kindFloat:
		out := make([]string, len(parts))
		for i, item := range parts {
			if f, err := strconv.ParseFloat(strings.TrimSpace(item), 64); err == nil {
				out[i] = formatFloat(f)
			} else {
				out[i] = "0"
			}
		}
		p.parts = out
	default:
		p.parts = append([]string(nil), parts...)
	}
}

// Binary returns the decoded binary payload of a BINARY property.
func (p *Property) Binary() []byte {
	if p == nil {
		return nil
	}
	if p.kind == kindBinary {
		out := make([]byte, len(p.rawBinary))
		copy(out, p.rawBinary)
		return out
	}
	return []byte(p.Value())
}

// SetBinary sets raw binary bytes on a BINARY property.
func (p *Property) SetBinary(b []byte) {
	p.hasValue = true
	p.rawBinary = append([]byte(nil), b...)
}

// Bool returns the boolean value of a BOOLEAN property.
func (p *Property) Bool() bool {
	if p == nil {
		return false
	}
	if p.kind == kindBoolean {
		return p.boolVal
	}
	return strings.EqualFold(p.Value(), "TRUE")
}

// Int returns the integer value of an INTEGER property (or 0 if unparseable).
func (p *Property) Int() int {
	if p == nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(p.Value()))
	return n
}

// SetBool sets the boolean value of a BOOLEAN property.
func (p *Property) SetBool(v bool) {
	p.hasValue = true
	p.boolVal = v
}

// RecurParts returns a copy of the parsed RRULE/EXRULE key-value map.
func (p *Property) RecurParts() map[string][]string {
	if p == nil || len(p.recurParts) == 0 {
		return nil
	}
	out := make(map[string][]string, len(p.recurParts))
	for k, v := range p.recurParts {
		out[k] = append([]string(nil), v...)
	}
	return out
}

// SetRecur replaces the RRULE/EXRULE key-value map.
func (p *Property) SetRecur(order []string, parts map[string][]string) {
	p.hasValue = len(parts) > 0
	p.recurOrder = nil
	p.recurParts = make(map[string][]string, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, k := range order {
		ku := strings.ToUpper(k)
		if v, ok := parts[k]; ok && !seen[ku] {
			seen[ku] = true
			p.recurOrder = append(p.recurOrder, ku)
			p.recurParts[ku] = upperSlice(v)
		} else if v, ok := parts[ku]; ok && !seen[ku] {
			seen[ku] = true
			p.recurOrder = append(p.recurOrder, ku)
			p.recurParts[ku] = upperSlice(v)
		}
	}
	for k, v := range parts {
		ku := strings.ToUpper(k)
		if !seen[ku] {
			seen[ku] = true
			p.recurOrder = append(p.recurOrder, ku)
			p.recurParts[ku] = upperSlice(v)
		}
	}
}

func upperSlice(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToUpper(s)
	}
	return out
}

// ParseRecurString parses an RRULE string ("FREQ=DAILY;COUNT=5;BYDAY=MO,WE")
// into ordered keys and uppercase values.
//
// PHP equivalent: Sabre\VObject\Property\ICalendar\Recur::stringToArray.
func ParseRecurString(value string) ([]string, map[string][]string, error) {
	upper := strings.ToUpper(value)
	rawParts := strings.Split(upper, ";")
	order := make([]string, 0, len(rawParts))
	out := make(map[string][]string, len(rawParts))
	for _, part := range rawParts {
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq < 0 || strings.IndexByte(part[eq+1:], '=') >= 0 {
			return nil, nil, fmt.Errorf("%w: Invalid RRULE part: %s", ErrInvalidData, part)
		}
		k := part[:eq]
		v := part[eq+1:]
		if _, exists := out[k]; !exists {
			order = append(order, k)
		}
		if strings.Contains(v, ",") {
			out[k] = strings.Split(v, ",")
		} else {
			out[k] = []string{v}
		}
	}
	return order, out, nil
}

// Parameters returns all parameters on p in insertion order.
// For URL and PHOTO properties with kindUri and no explicit VALUE parameter,
// appends a synthetic VALUE=URI parameter (matching Sabre\VObject\Property\Uri::parameters).
//
// PHP equivalent: Sabre\VObject\Property::parameters.
func (p *Property) Parameters() []*Parameter {
	if p == nil {
		return nil
	}
	out := make([]*Parameter, 0, len(p.paramOrder)+1)
	for _, k := range p.paramOrder {
		if param, ok := p.params[k]; ok {
			out = append(out, param)
		}
	}
	if p.kind == kindUri && (p.Name == "URL" || p.Name == "PHOTO") {
		if _, exists := p.params["VALUE"]; !exists {
			out = append(out, NewParameter(p.root, "VALUE", "URI"))
		}
	}
	return out
}

// rawParameters returns only explicitly stored parameters (without synthetic VALUE=URI).
func (p *Property) rawParameters() []*Parameter {
	if p == nil {
		return nil
	}
	out := make([]*Parameter, 0, len(p.paramOrder))
	for _, k := range p.paramOrder {
		if param, ok := p.params[k]; ok {
			out = append(out, param)
		}
	}
	return out
}

// Param returns the parameter with name (case-insensitive), or nil.
func (p *Property) Param(name string) *Parameter {
	if p == nil {
		return nil
	}
	return p.params[strings.ToUpper(name)]
}

// HasParam reports whether parameter name exists on p.
func (p *Property) HasParam(name string) bool {
	return p.Param(name) != nil
}

// SetParam replaces or creates parameter name with values.
// Setting VALUE on an iCalendar DateTime/Date property reformats stored values,
// matching Sabre\VObject\Property\ICalendar\DateTime::offsetSet.
func (p *Property) SetParam(name string, values ...string) {
	if p == nil {
		return
	}
	upper := strings.ToUpper(name)
	param := NewParameter(p.root, upper, values...)
	param.parent = p
	if _, exists := p.params[upper]; !exists {
		p.paramOrder = append(p.paramOrder, upper)
	}
	p.params[upper] = param
	if upper == "VALUE" && (p.kind == kindICalDateTime || p.kind == kindICalDate) && p.hasValue {
		if dts, err := p.DateTimes(nil); err == nil && len(dts) > 0 {
			floating := !p.HasParam("TZID") && !strings.Contains(p.Value(), "Z")
			p.SetDateTimes(dts, floating)
		}
	}
}

// AddParam adds values to an existing parameter or creates a new one.
// Passing name == "" infers the parameter name via GuessParameterNameByValue
// (vCard 2.1 bare parameters).
//
// PHP equivalent: Sabre\VObject\Property::add.
func (p *Property) AddParam(name string, values ...string) {
	if p == nil {
		return
	}
	noName := false
	resolved := strings.ToUpper(name)
	if name == "" {
		noName = true
		if len(values) > 0 {
			resolved = GuessParameterNameByValue(values[0])
			if resolved == "" {
				noName = false
				resolved = strings.ToUpper(values[0])
				values = nil
			}
		}
	}
	if existing, ok := p.params[resolved]; ok {
		if len(values) > 0 {
			existing.AddValue(values...)
		}
		return
	}
	param := NewParameter(p.root, resolved, values...)
	param.NoName = noName
	param.parent = p
	p.paramOrder = append(p.paramOrder, param.Name)
	p.params[param.Name] = param
}

// DeleteParam removes parameter name (case-insensitive) from p.
func (p *Property) DeleteParam(name string) {
	if p == nil {
		return
	}
	upper := strings.ToUpper(name)
	if _, exists := p.params[upper]; !exists {
		return
	}
	delete(p.params, upper)
	for i, k := range p.paramOrder {
		if k == upper {
			p.paramOrder = append(p.paramOrder[:i], p.paramOrder[i+1:]...)
			break
		}
	}
}

// Clone returns a deep copy of p.
func (p *Property) Clone() *Property {
	if p == nil {
		return nil
	}
	cp := &Property{
		Name:       p.Name,
		Group:      p.Group,
		Delimiter:  p.Delimiter,
		LineIndex:  p.LineIndex,
		LineString: p.LineString,
		kind:       p.kind,
		root:       p.root,
		paramOrder: append([]string(nil), p.paramOrder...),
		params:     make(map[string]*Parameter, len(p.params)),
		parts:      append([]string(nil), p.parts...),
		rawBinary:  append([]byte(nil), p.rawBinary...),
		boolVal:    p.boolVal,
		hasValue:   p.hasValue,
		recurOrder: append([]string(nil), p.recurOrder...),
	}
	if len(p.subParts) > 0 {
		cp.subParts = make(map[int][]string, len(p.subParts))
		for k, v := range p.subParts {
			cp.subParts[k] = append([]string(nil), v...)
		}
	}
	if len(p.recurParts) > 0 {
		cp.recurParts = make(map[string][]string, len(p.recurParts))
		for k, v := range p.recurParts {
			cp.recurParts[k] = append([]string(nil), v...)
		}
	}
	for k, param := range p.params {
		cloned := param.Clone()
		cloned.parent = cp
		cp.params[k] = cloned
	}
	return cp
}

// UnescapeMimeDirValue unescapes backslash sequences (\\, \n, \N, \;, \,) and
// splits on unescaped delimiter (when non-empty).
//
// PHP equivalent: Sabre\VObject\Parser\MimeDir::unescapeValue.
func UnescapeMimeDirValue(input, delimiter string) []string {
	if delimiter == "" {
		return []string{unescapeSingle(input)}
	}
	delim := delimiter[0]
	var out []string
	var cur strings.Builder
	for i := 0; i < len(input); i++ {
		c := input[i]
		if c == '\\' && i+1 < len(input) {
			next := input[i+1]
			switch next {
			case '\\':
				cur.WriteByte('\\')
				i++
				continue
			case 'n', 'N':
				cur.WriteByte('\n')
				i++
				continue
			case ';':
				cur.WriteByte(';')
				i++
				continue
			case ',':
				cur.WriteByte(',')
				i++
				continue
			}
		}
		if c == delim {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	out = append(out, cur.String())
	return out
}

func unescapeMimeDirValueBounded(input, delimiter string, maxParts int) ([]string, error) {
	if delimiter == "" {
		return []string{unescapeSingle(input)}, nil
	}
	delim := delimiter[0]
	var out []string
	var cur strings.Builder
	for i := 0; i < len(input); i++ {
		c := input[i]
		if c == '\\' && i+1 < len(input) {
			switch input[i+1] {
			case '\\':
				cur.WriteByte('\\')
				i++
				continue
			case 'n', 'N':
				cur.WriteByte('\n')
				i++
				continue
			case ';':
				cur.WriteByte(';')
				i++
				continue
			case ',':
				cur.WriteByte(',')
				i++
				continue
			}
		}
		if c == delim {
			if maxParts > 0 && len(out)+1 >= maxParts {
				return nil, fmt.Errorf("%w: property value exceeds MaxPropertyParts (%d)", ErrLimitExceeded, maxParts)
			}
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	out = append(out, cur.String())
	if maxParts > 0 && len(out) > maxParts {
		return nil, fmt.Errorf("%w: property value exceeds MaxPropertyParts (%d)", ErrLimitExceeded, maxParts)
	}
	return out, nil
}

func exactBase64DecodedLen(s string) int {
	n := len(s)
	if n == 0 {
		return 0
	}
	pad := 0
	if s[n-1] == '=' {
		pad++
		if n >= 2 && s[n-2] == '=' {
			pad++
		}
	}
	decoded := base64.StdEncoding.DecodedLen(n) - pad
	if decoded < 0 {
		return 0
	}
	return decoded
}

func (p *Property) invalidateVersionCache() {
	if p != nil && p.Name == "VERSION" && p.root != nil && p.root.Name == "VCARD" {
		p.root.cachedVCardVersion = 0
		p.root.cachedVCardVersionSet = false
	}
}

func isSafeMimeToken(s string) bool {
	if len(s) == 0 || len(s) > 256 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func unescapeSingle(input string) string {
	var cur strings.Builder
	cur.Grow(len(input))
	for i := 0; i < len(input); i++ {
		c := input[i]
		if c == '\\' && i+1 < len(input) {
			switch input[i+1] {
			case '\\':
				cur.WriteByte('\\')
				i++
				continue
			case 'n', 'N':
				cur.WriteByte('\n')
				i++
				continue
			case ';':
				cur.WriteByte(';')
				i++
				continue
			case ',':
				cur.WriteByte(',')
				i++
				continue
			}
		}
		cur.WriteByte(c)
	}
	return cur.String()
}

func escapeTextPart(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case ';':
			b.WriteString(`\;`)
		case ',':
			b.WriteString(`\,`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			// stripped, matching Sabre\VObject\Property\Text::getRawMimeDirValue
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// SetRawMimeDirValue parses a raw MIME Dir value string according to p's value type.
//
// PHP equivalent: Sabre\VObject\Property::setRawMimeDirValue.
func (p *Property) SetRawMimeDirValue(val string) error {
	p.invalidateVersionCache()
	p.hasValue = true
	p.subParts = nil
	switch p.kind {
	case kindBinary:
		clean := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, val)
		maxBin := DefaultMaxBinaryBytes
		if p.root != nil && p.root.limits.MaxBinaryBytes > 0 {
			maxBin = p.root.limits.MaxBinaryBytes
		}
		if exactBase64DecodedLen(clean) > maxBin {
			return fmt.Errorf("%w: binary property exceeds MaxBinaryBytes (%d)", ErrLimitExceeded, maxBin)
		}
		decoded, err := base64.StdEncoding.DecodeString(clean)
		if err != nil {
			// Match PHP base64_decode($val, true) returning false -> empty string on invalid base64
			// while still allowing round-trip parse without crashing.
			p.rawBinary = nil
			return nil
		}
		if len(decoded) > maxBin {
			return fmt.Errorf("%w: binary property exceeds MaxBinaryBytes (%d)", ErrLimitExceeded, maxBin)
		}
		p.rawBinary = decoded
		return nil

	case kindBoolean:
		p.boolVal = strings.EqualFold(val, "TRUE")
		return nil

	case kindInteger:
		n, _ := strconv.Atoi(strings.TrimSpace(val))
		p.parts = []string{strconv.Itoa(n)}
		return nil

	case kindFloat:
		if err := p.checkPartLimit(strings.Count(val, ";") + 1); err != nil {
			return err
		}
		rawParts := strings.Split(val, ";")
		out := make([]string, len(rawParts))
		for i, item := range rawParts {
			f, _ := strconv.ParseFloat(strings.TrimSpace(item), 64)
			out[i] = formatFloat(f)
		}
		p.parts = out
		return nil

	case kindUri:
		if p.Name == "URL" {
			// Google Contacts workaround: unescape \: -> : while keeping \\ as \\.
			var b strings.Builder
			b.Grow(len(val))
			for i := 0; i < len(val); i++ {
				if val[i] == '\\' && i+1 < len(val) {
					if val[i+1] == ':' {
						b.WriteByte(':')
						i++
						continue
					}
					if val[i+1] == '\\' {
						b.WriteString(`\\`)
						i++
						continue
					}
				}
				b.WriteByte(val[i])
			}
			p.parts = []string{b.String()}
		} else {
			p.parts = []string{strings.ReplaceAll(val, `\,`, ",")}
		}
		return nil

	case kindICalDateTime, kindICalDate, kindICalDuration, kindICalPeriod:
		if err := p.checkPartLimit(strings.Count(val, ",") + 1); err != nil {
			return err
		}
		p.parts = strings.Split(val, ",")
		return nil

	case kindICalRecur:
		if err := p.checkPartLimit(strings.Count(val, ";") + strings.Count(val, ",") + 1); err != nil {
			return err
		}
		order, rec, err := ParseRecurString(val)
		if err != nil {
			return err
		}
		totalVals := 0
		for _, vs := range rec {
			totalVals += len(vs)
		}
		if err := p.checkPartLimit(totalVals); err != nil {
			return err
		}
		p.recurOrder = order
		p.recurParts = rec
		return nil

	case kindTime, kindUtcOffset, kindCalAddress, kindVCardDate, kindVCardDateTime,
		kindVCardDateAndOrTime, kindVCardTimeStamp, kindVCardLanguageTag:
		p.parts = []string{val}
		return nil

	case kindText, kindFlatText, kindPhoneNumberOrUnknown, kindUnknown, kindVCardPhoneNumber:
		parts, err := unescapeMimeDirValueBounded(val, p.Delimiter, p.maxPartLimit())
		if err != nil {
			return err
		}
		p.parts = parts
		return nil

	default:
		parts, err := unescapeMimeDirValueBounded(val, p.Delimiter, p.maxPartLimit())
		if err != nil {
			return err
		}
		p.parts = parts
		return nil
	}
}

const kindPhoneNumberOrUnknown propKind = -1

func (p *Property) maxPartLimit() int {
	if p.root != nil && p.root.limits.MaxPropertyParts > 0 {
		return p.root.limits.MaxPropertyParts
	}
	return DefaultMaxPropertyParts
}

func (p *Property) checkPartLimit(n int) error {
	maxParts := p.maxPartLimit()
	if n > maxParts {
		return fmt.Errorf("%w: property %s has %d parts (max %d)", ErrLimitExceeded, p.Name, n, maxParts)
	}
	return nil
}

// SetQuotedPrintableValue decodes a vCard 2.1 QUOTED-PRINTABLE value and stores
// it on p (splitting on unescaped semicolons for structured/Text properties, and
// keeping a single value for FlatText).
//
// PHP equivalent: Property\Text::setQuotedPrintableValue / Property\FlatText::setQuotedPrintableValue.
func (p *Property) SetQuotedPrintableValue(val string) {
	_ = p.setQuotedPrintableValueBounded(val)
}

func (p *Property) setQuotedPrintableValueBounded(val string) error {
	decoded := decodeQuotedPrintable(val)
	p.hasValue = true
	p.subParts = nil
	if p.kind == kindFlatText || p.kind == kindUri || p.kind == kindVCardLanguageTag {
		p.parts = []string{decoded}
		return nil
	}
	maxParts := p.maxPartLimit()
	// Split on semicolons not preceded by backslash (matches PHP preg_split('/(?<!\\\\);/', $val)).
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(decoded); i++ {
		if decoded[i] == ';' && (i == 0 || decoded[i-1] != '\\') {
			if len(parts)+1 >= maxParts {
				return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
			}
			parts = append(parts, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(decoded[i])
	}
	parts = append(parts, cur.String())
	if len(parts) > maxParts {
		return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
	}
	p.parts = parts
	return nil
}

func decodeQuotedPrintable(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			if i+2 < len(s) && s[i+1] == '\r' && s[i+2] == '\n' {
				i += 2
				continue
			}
			if i+1 < len(s) && (s[i+1] == '\n' || s[i+1] == '\r') {
				i++
				continue
			}
			if i+2 < len(s) {
				hi := unhex(s[i+1])
				lo := unhex(s[i+2])
				if hi >= 0 && lo >= 0 {
					b.WriteByte(byte(hi<<4 | lo))
					i += 2
					continue
				}
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'F':
		return int(c - 'A' + 10)
	case c >= 'a' && c <= 'f':
		return int(c - 'a' + 10)
	default:
		return -1
	}
}

// RawMimeDirValue encodes p's value back to its MIME Dir representation.
//
// PHP equivalent: Sabre\VObject\Property::getRawMimeDirValue.
func (p *Property) RawMimeDirValue() string {
	if p == nil || !p.hasValue {
		return ""
	}
	switch p.kind {
	case kindBinary:
		return base64.StdEncoding.EncodeToString(p.rawBinary)
	case kindBoolean:
		if p.boolVal {
			return "TRUE"
		}
		return "FALSE"
	case kindFloat:
		return stripCRLF(strings.Join(p.parts, ";"))
	case kindUri:
		if len(p.parts) == 0 {
			return ""
		}
		return stripCRLF(strings.ReplaceAll(p.parts[0], ",", `\,`))
	case kindICalDateTime, kindICalDate, kindICalDuration, kindICalPeriod:
		return stripCRLF(strings.Join(p.parts, ","))
	case kindICalRecur:
		var out []string
		for _, k := range p.recurOrder {
			vals, ok := p.recurParts[k]
			if !ok {
				continue
			}
			out = append(out, stripCRLF(strings.ToUpper(k)+"="+strings.ToUpper(strings.Join(vals, ","))))
		}
		return strings.Join(out, ";")
	case kindTime, kindUtcOffset, kindCalAddress, kindInteger, kindVCardDate,
		kindVCardDateTime, kindVCardDateAndOrTime, kindVCardTimeStamp, kindVCardLanguageTag:
		if len(p.parts) == 0 {
			return ""
		}
		return stripCRLF(p.parts[0])
	default:
		parts := p.parts
		if minCount, ok := minimumPropertyValues[p.Name]; ok && p.kind == kindText && len(parts) < minCount {
			padded := make([]string, minCount)
			copy(padded, parts)
			parts = padded
		}
		encoded := make([]string, len(parts))
		for i, item := range parts {
			if subs, ok := p.subParts[i]; ok && len(subs) > 0 {
				subEnc := make([]string, len(subs))
				for j, sub := range subs {
					subEnc[j] = escapeTextPart(sub)
				}
				encoded[i] = strings.Join(subEnc, ",")
			} else {
				encoded[i] = escapeTextPart(item)
			}
		}
		return strings.Join(encoded, p.Delimiter)
	}
}

func formatFloat(f float64) string {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "0"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// --- Typed Property Helpers ---

// NormalizedCalAddress returns the normalized CAL-ADDRESS value (lowercase
// scheme, and lowercase full address when scheme is "mailto").
//
// PHP equivalent: Sabre\VObject\Property\ICalendar\CalAddress::getNormalizedValue.
func (p *Property) NormalizedCalAddress() string {
	val := p.Value()
	idx := strings.IndexByte(val, ':')
	if idx < 0 {
		return val
	}
	scheme := strings.ToLower(val[:idx])
	rest := val[idx+1:]
	if scheme == "mailto" {
		return "mailto:" + strings.ToLower(rest)
	}
	return scheme + ":" + rest
}

// HasTime reports whether an iCalendar DateTime property includes a time
// component (true unless VALUE=DATE).
//
// PHP equivalent: Sabre\VObject\Property\ICalendar\DateTime::hasTime.
func (p *Property) HasTime() bool {
	if p == nil {
		return false
	}
	if p.kind == kindICalDate {
		return false
	}
	if vp := p.Param("VALUE"); vp != nil && strings.EqualFold(vp.Value(), "DATE") {
		return false
	}
	return true
}

// IsFloating reports whether an iCalendar DateTime property is a floating local
// time (DATE, or neither TZID nor trailing 'Z').
//
// PHP equivalent: Sabre\VObject\Property\ICalendar\DateTime::isFloating.
func (p *Property) IsFloating() bool {
	if p == nil {
		return false
	}
	return !p.HasTime() || (!p.HasParam("TZID") && !strings.Contains(p.Value(), "Z"))
}

// DateTimes parses all date/date-time values on an iCalendar DateTime property,
// resolving any TZID parameter against the enclosing VCALENDAR.
//
// PHP equivalent: Sabre\VObject\Property\ICalendar\DateTime::getDateTimes.
func (p *Property) DateTimes(loc *time.Location) ([]time.Time, error) {
	return p.dateTimesWithCalendar(loc, nil)
}

func (p *Property) dateTimesWithCalendar(loc *time.Location, cal *Component) ([]time.Time, error) {
	if p == nil || !p.hasValue {
		return nil, nil
	}
	tz := loc
	if tz == nil && p.root != nil && p.root.defaultLoc != nil {
		tz = p.root.defaultLoc
	}
	if tz == nil && cal != nil && cal.defaultLoc != nil {
		tz = cal.defaultLoc
	}
	if tzParam := p.Param("TZID"); tzParam != nil {
		tzCal := p.root
		if cal != nil {
			tzCal = cal
		}
		resolved, err := GetTimeZone(tzParam.Value(), tzCal, false)
		if err == nil && resolved != nil {
			tz = resolved
		}
	}
	out := make([]time.Time, 0, len(p.parts))
	for _, part := range p.parts {
		t, _, isDur, err := ParseICalDateOrDuration(part, tz)
		if err != nil {
			return nil, err
		}
		if isDur {
			return nil, fmt.Errorf("%w: unexpected duration in date-time property: %s", ErrInvalidData, part)
		}
		out = append(out, t)
	}
	return out, nil
}

func (p *Property) dateTimeWithCalendar(loc *time.Location, cal *Component) (time.Time, error) {
	if p == nil || !p.hasValue {
		return time.Time{}, fmt.Errorf("%w: empty date-time property", ErrInvalidData)
	}
	if p.kind == kindVCardDateAndOrTime || p.kind == kindVCardDate || p.kind == kindVCardDateTime || p.kind == kindVCardTimeStamp {
		return p.DateTime(loc)
	}
	dts, err := p.dateTimesWithCalendar(loc, cal)
	if err != nil {
		return time.Time{}, err
	}
	if len(dts) == 0 {
		return time.Time{}, fmt.Errorf("%w: empty date-time property", ErrInvalidData)
	}
	return dts[0], nil
}

// DateTime returns the first parsed time.Time for an iCalendar DateTime or
// vCard DateAndOrTime property.
//
// PHP equivalent: Property\ICalendar\DateTime::getDateTime / Property\VCard\DateAndOrTime::getDateTime.
func (p *Property) DateTime(loc *time.Location) (time.Time, error) {
	if p == nil || !p.hasValue {
		return time.Time{}, fmt.Errorf("%w: empty date-time property", ErrInvalidData)
	}
	if p.kind == kindVCardDateAndOrTime || p.kind == kindVCardDate || p.kind == kindVCardDateTime || p.kind == kindVCardTimeStamp {
		parts, err := ParseVCardDateTime(p.Value())
		if err != nil {
			return time.Time{}, err
		}
		now := time.Now().UTC()
		if p.root != nil && p.root.clock != nil {
			now = p.root.clock().UTC()
		}
		y := now.Year()
		if parts.Year != "" {
			y, _ = strconv.Atoi(parts.Year)
		}
		mo := int(now.Month())
		if parts.Month != "" {
			mo, _ = strconv.Atoi(parts.Month)
		}
		d := now.Day()
		if parts.Date != "" {
			d, _ = strconv.Atoi(parts.Date)
		}
		h := now.Hour()
		if parts.Hour != "" {
			h, _ = strconv.Atoi(parts.Hour)
		}
		mi := now.Minute()
		if parts.Minute != "" {
			mi, _ = strconv.Atoi(parts.Minute)
		}
		s := now.Second()
		if parts.Second != "" {
			s, _ = strconv.Atoi(parts.Second)
		}
		tz := time.UTC
		if parts.Timezone != "" && parts.Timezone != "Z" {
			tz = parseVCardOffset(parts.Timezone)
		}
		return time.Date(y, time.Month(mo), d, h, mi, s, 0, tz), nil
	}
	dts, err := p.DateTimes(loc)
	if err != nil {
		return time.Time{}, err
	}
	if len(dts) == 0 {
		return time.Time{}, fmt.Errorf("%w: empty date-time property", ErrInvalidData)
	}
	return dts[0], nil
}

func parseVCardOffset(tz string) *time.Location {
	clean := strings.ReplaceAll(tz, ":", "")
	if len(clean) == 5 && (clean[0] == '+' || clean[0] == '-') {
		h, _ := strconv.Atoi(clean[1:3])
		m, _ := strconv.Atoi(clean[3:5])
		off := h*3600 + m*60
		if clean[0] == '-' {
			off = -off
		}
		return time.FixedZone(tz, off)
	}
	return time.UTC
}

// SetDateTime updates a DateTime/Date property from a single time.Time.
//
// PHP equivalent: Property\ICalendar\DateTime::setDateTime / Property\VCard\DateAndOrTime::setDateTime.
func (p *Property) SetDateTime(dt time.Time, isFloating bool) {
	if p == nil {
		return
	}
	if p.kind == kindVCardDate {
		p.SetValue(dt.Format("20060102"))
		return
	}
	if p.kind == kindVCardDateAndOrTime || p.kind == kindVCardDateTime || p.kind == kindVCardTimeStamp {
		if isUTCLocation(dt.Location()) {
			p.SetValue(dt.UTC().Format("20060102T150405Z"))
		} else {
			p.SetValue(dt.Format("20060102T150405-0700"))
		}
		return
	}
	p.SetDateTimes([]time.Time{dt}, isFloating)
}

// SetDateTimes updates an iCalendar DateTime/Date property from a slice of times.
//
// PHP equivalent: Sabre\VObject\Property\ICalendar\DateTime::setDateTimes.
func (p *Property) SetDateTimes(dts []time.Time, isFloating bool) {
	if p == nil {
		return
	}
	if len(dts) == 0 {
		p.hasValue = false
		p.parts = nil
		return
	}
	values := make([]string, 0, len(dts))
	if p.HasTime() {
		if isFloating {
			for _, d := range dts {
				values = append(values, d.Format("20060102T150405"))
			}
			p.DeleteParam("TZID")
		} else {
			tz := dts[0].Location()
			if tz == nil {
				tz = time.UTC
			}
			if isUTCLocation(tz) {
				for _, d := range dts {
					values = append(values, d.UTC().Format("20060102T150405Z"))
				}
				p.DeleteParam("TZID")
			} else {
				for _, d := range dts {
					values = append(values, d.In(tz).Format("20060102T150405"))
				}
				p.SetParam("TZID", tz.String())
			}
		}
	} else {
		for _, d := range dts {
			values = append(values, d.Format("20060102"))
		}
		p.DeleteParam("TZID")
	}
	p.hasValue = true
	p.parts = values
}

// Duration parses the first duration part on a DURATION/TRIGGER property.
//
// PHP equivalent: Sabre\VObject\Property\ICalendar\Duration::getDateInterval.
func (p *Property) Duration() (Duration, error) {
	if p == nil || len(p.parts) == 0 {
		return Duration{}, fmt.Errorf("%w: empty duration property", ErrInvalidData)
	}
	return ParseDuration(p.parts[0])
}
