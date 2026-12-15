// Ported from sabre/vobject 5.0.0 and sabre/xml (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	// XCalNamespace is the RFC 6321 xCal XML namespace.
	//
	// PHP equivalent: Sabre\VObject\Parser\XML::XCAL_NAMESPACE.
	XCalNamespace = "urn:ietf:params:xml:ns:icalendar-2.0"

	// XCardNamespace is the RFC 6351 xCard XML namespace.
	//
	// PHP equivalent: Sabre\VObject\Parser\XML::XCARD_NAMESPACE.
	XCardNamespace = "urn:ietf:params:xml:ns:vcard-4.0"
)

type xmlNode struct {
	name     xml.Name
	attrs    []xml.Attr
	children []*xmlNode
	text     strings.Builder
}

// ReadXML parses an xCal (RFC 6321) or xCard (RFC 6351) XML document from r.
// External entities and DTD directives (<!DOCTYPE, <!ENTITY) are rejected to
// prevent XXE and entity expansion attacks.
//
// PHP equivalent: Sabre\VObject\Reader::readXML.
func ReadXML(r io.Reader, opts ...Option) (*Component, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: No input provided to parse", ErrParse)
	}
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	raw, err := readBounded(r, cfg.limits.MaxInputBytes)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, ErrEOF
	}
	rootEl, err := parseSafeXMLTree(raw, cfg.limits)
	if err != nil {
		return nil, err
	}
	if rootEl == nil {
		return nil, ErrEOF
	}

	p := &xmlDocParser{cfg: cfg}
	switch {
	case rootEl.name.Space == XCalNamespace && rootEl.name.Local == "icalendar":
		p.root = newComponentInternal(nil, "VCALENDAR", cfg)
		p.root.root = p.root
		p.componentCount = 1
		if len(rootEl.children) > 0 {
			if err := p.parseXCalComponent(p.root, rootEl.children[0], 1); err != nil {
				return nil, err
			}
		}
		return p.root, nil

	case rootEl.name.Space == XCardNamespace && rootEl.name.Local == "vcards":
		p.root = newComponentInternal(nil, "VCARD", cfg)
		p.root.root = p.root
		p.componentCount = 1
		p.root.AddProperty("VERSION", "4.0")
		p.propertyCount = 1
		if len(rootEl.children) > 0 {
			// xCard root contains <vcard> whose children are properties and <group>s.
			if err := p.parseProperties(p.root, rootEl.children[0].children, ""); err != nil {
				return nil, err
			}
		}
		return p.root, nil

	default:
		return nil, fmt.Errorf("%w: %s:%s", ErrUnsupportedXML, rootEl.name.Space, rootEl.name.Local)
	}
}

// ReadXMLString parses an xCal or xCard XML document from string s.
func ReadXMLString(s string, opts ...Option) (*Component, error) {
	return ReadXML(strings.NewReader(s), opts...)
}

func parseSafeXMLTree(raw []byte, limits Limits) (*xmlNode, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	// Entity map left nil so Go's xml.Decoder never expands custom or external entities.
	var stack []*xmlNode
	var root *xmlNode
	tokens := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("%w: invalid XML: %v", ErrParse, err)
		}
		tokens++
		if tokens > limits.MaxXMLTokens {
			return nil, fmt.Errorf("%w: XML token count exceeds MaxXMLTokens (%d)", ErrLimitExceeded, limits.MaxXMLTokens)
		}
		switch t := tok.(type) {
		case xml.Directive:
			// Reject <!DOCTYPE ...>, <!ENTITY ...>, etc. outright.
			return nil, fmt.Errorf("%w: XML directives (DOCTYPE/ENTITY) are not allowed", ErrParse)
		case xml.StartElement:
			if len(stack) >= limits.MaxXMLDepth {
				return nil, fmt.Errorf("%w: XML nesting depth exceeds MaxXMLDepth (%d)", ErrLimitExceeded, limits.MaxXMLDepth)
			}
			node := &xmlNode{
				name:  t.Name,
				attrs: append([]xml.Attr(nil), t.Attr...),
			}
			if len(stack) == 0 {
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text.Write(t)
			}
		}
	}
	return root, nil
}

type xmlDocParser struct {
	cfg            options
	root           *Component
	componentCount int
	propertyCount  int
}

func (p *xmlDocParser) parseXCalComponent(parent *Component, el *xmlNode, depth int) error {
	for _, child := range el.children {
		switch child.name.Local {
		case "properties":
			if err := p.parseProperties(parent, child.children, ""); err != nil {
				return err
			}
		case "components":
			for _, subEl := range child.children {
				if depth >= p.cfg.limits.MaxNestingDepth {
					return fmt.Errorf("%w: component nesting depth exceeds MaxNestingDepth (%d)", ErrLimitExceeded, p.cfg.limits.MaxNestingDepth)
				}
				p.componentCount++
				if p.componentCount > p.cfg.limits.MaxComponents {
					return fmt.Errorf("%w: component count exceeds MaxComponents (%d)", ErrLimitExceeded, p.cfg.limits.MaxComponents)
				}
				sub := p.root.CreateComponent(subEl.name.Local, false)
				if err := p.parseXCalComponent(sub, subEl, depth+1); err != nil {
					return err
				}
				parent.Add(sub)
			}
		}
	}
	return nil
}

func (p *xmlDocParser) parseProperties(parent *Component, elements []*xmlNode, groupPrefix string) error {
	for _, el := range elements {
		ns := el.name.Space
		local := el.name.Local

		// Foreign namespace element -> XML property (xCard RFC 6351 §6.1.5).
		if ns != XCalNamespace && ns != XCardNamespace {
			if err := p.checkPropCount(); err != nil {
				return err
			}
			raw := renderForeignXMLElement(el)
			prop := p.root.CreateProperty(groupPrefix+"XML", raw, nil, "")
			parent.Add(prop)
			continue
		}

		// <group name="..."> in xCard.
		if local == "group" {
			var gName string
			for _, a := range el.attrs {
				if a.Name.Local == "name" {
					gName = a.Value
					break
				}
			}
			if gName == "" {
				continue
			}
			if err := p.parseProperties(parent, el.children, strings.ToUpper(gName)+"."); err != nil {
				return err
			}
			continue
		}

		if err := p.checkPropCount(); err != nil {
			return err
		}

		propName := groupPrefix + strings.ToUpper(local)
		params := make(map[string][]string)
		var valueChildren []*xmlNode
		for _, ch := range el.children {
			if ch.name.Local == "parameters" {
				for _, paramEl := range ch.children {
					if len(params) >= p.cfg.limits.MaxParametersPerProperty {
						return fmt.Errorf("%w: property %s exceeds MaxParametersPerProperty (%d)", ErrLimitExceeded, propName, p.cfg.limits.MaxParametersPerProperty)
					}
					var pvals []string
					for _, pvEl := range paramEl.children {
						pvals = append(pvals, pvEl.text.String())
					}
					if len(pvals) > p.cfg.limits.MaxParameterValues {
						return fmt.Errorf("%w: parameter %s exceeds MaxParameterValues (%d)", ErrLimitExceeded, paramEl.name.Local, p.cfg.limits.MaxParameterValues)
					}
					params[strings.ToUpper(paramEl.name.Local)] = []string{strings.Join(pvals, ",")}
				}
			} else {
				valueChildren = append(valueChildren, ch)
			}
		}

		var valueType string
		var jsonVals []any

		switch {
		case ns == XCalNamespace && local == "geo":
			valueType = "float"
			lat, lon := "0", "0"
			for _, vc := range valueChildren {
				switch vc.name.Local {
				case "latitude":
					lat = vc.text.String()
				case "longitude":
					lon = vc.text.String()
				}
			}
			jsonVals = []any{[]any{lat, lon}}

		case ns == XCalNamespace && local == "request-status":
			valueType = "text"
			var parts []any
			for _, vc := range valueChildren {
				parts = append(parts, vc.text.String())
			}
			jsonVals = []any{parts}

		case ns == XCalNamespace && local == "freebusy":
			valueType = "period"
			for _, vc := range valueChildren {
				if vc.name.Local == "period" {
					jsonVals = append(jsonVals, xmlPeriodToPair(vc))
				}
			}

		case ns == XCalNamespace && local == "rdate":
			valueType = "date-time"
			for _, vc := range valueChildren {
				if vc.name.Local == "period" {
					params["VALUE"] = []string{"PERIOD"}
					valueType = "period"
					jsonVals = append(jsonVals, xmlPeriodToPair(vc))
				} else {
					if vc.name.Local == "date" {
						params["VALUE"] = []string{"DATE"}
						valueType = "date"
					}
					jsonVals = append(jsonVals, vc.text.String())
				}
			}

		case ns == XCardNamespace && (local == "n" || local == "adr" || local == "gender" || local == "clientpidmap"):
			valueType = "text"
			var parts []any
			for _, vc := range valueChildren {
				if len(vc.children) > 0 {
					// e.g. multiple sub-elements inside a structured field
					var subs []any
					for _, sc := range vc.children {
						subs = append(subs, sc.text.String())
					}
					parts = append(parts, subs)
				} else {
					parts = append(parts, vc.text.String())
				}
			}
			jsonVals = []any{parts}

		default:
			if len(valueChildren) > 0 {
				valueType = valueChildren[0].name.Local
				if valueType == "date" {
					params["VALUE"] = []string{"DATE"}
				}
				switch valueType {
				case "recur":
					obj := &orderedJSONObject{values: make(map[string]any)}
					for _, rc := range valueChildren[0].children {
						k := strings.ToLower(rc.name.Local)
						v := rc.text.String()
						if existing, ok := obj.values[k]; ok {
							if arr, isArr := existing.([]any); isArr {
								obj.values[k] = append(arr, v)
							} else {
								obj.values[k] = []any{existing, v}
							}
						} else {
							obj.keys = append(obj.keys, k)
							obj.values[k] = v
						}
					}
					jsonVals = []any{obj}
				case "period":
					for _, vc := range valueChildren {
						jsonVals = append(jsonVals, xmlPeriodToPair(vc))
					}
				default:
					if structuredTextProperties[strings.ToUpper(local)] && len(valueChildren) > 1 {
						var parts []any
						for _, vc := range valueChildren {
							parts = append(parts, vc.text.String())
						}
						jsonVals = []any{parts}
					} else {
						for _, vc := range valueChildren {
							jsonVals = append(jsonVals, vc.text.String())
						}
					}
				}
			}
		}

		prop := p.root.CreateProperty(propName, "", params, valueType)
		if err := prop.setXMLValues(jsonVals); err != nil {
			return err
		}
		parent.Add(prop)
	}
	return nil
}

func (p *xmlDocParser) checkPropCount() error {
	p.propertyCount++
	if p.propertyCount > p.cfg.limits.MaxProperties {
		return fmt.Errorf("%w: property count exceeds MaxProperties (%d)", ErrLimitExceeded, p.cfg.limits.MaxProperties)
	}
	return nil
}

func xmlPeriodToPair(el *xmlNode) []any {
	var start, end string
	for _, ch := range el.children {
		switch ch.name.Local {
		case "start":
			start = ch.text.String()
		case "end", "duration":
			end = ch.text.String()
		}
	}
	return []any{start, end}
}

func renderForeignXMLElement(el *xmlNode) string {
	var b strings.Builder
	b.WriteByte('<')
	b.WriteString(el.name.Local)
	if el.name.Space != "" {
		b.WriteString(` xmlns="`)
		b.WriteString(escapeXMLAttr(el.name.Space))
		b.WriteByte('"')
	}
	for _, a := range el.attrs {
		if a.Name.Local == "xmlns" && a.Name.Space == "" {
			continue
		}
		b.WriteByte(' ')
		b.WriteString(a.Name.Local)
		b.WriteString(`="`)
		b.WriteString(escapeXMLAttr(a.Value))
		b.WriteByte('"')
	}
	b.WriteByte('>')
	b.WriteString(escapeXMLText(el.text.String()))
	for _, ch := range el.children {
		b.WriteString(renderForeignXMLElement(ch))
	}
	b.WriteString("</")
	b.WriteString(el.name.Local)
	b.WriteByte('>')
	return b.String()
}

func (p *Property) setXMLValues(values []any) error {
	if p.kind == kindBoolean && len(values) > 0 {
		p.hasValue = true
		p.boolVal = strings.EqualFold(jsonScalarToString(values[0]), "true")
		return nil
	}
	return p.setJSONValues(values)
}

// WriteXML serializes a VCalendar to xCal (RFC 6321) or a VCard to xCard
// (RFC 6351) XML matching sabre/vobject's Writer::writeXml output.
//
// PHP equivalent: Sabre\VObject\Writer::writeXml.
func WriteXML(node Node) (string, error) {
	if node == nil {
		return "", fmt.Errorf("%w: nil node", ErrInvalidArgument)
	}
	var comp *Component
	switch n := node.(type) {
	case *Component:
		comp = n
	case *VCalendar:
		comp = n.Component
	case *VCard:
		comp = n.Component
	default:
		return "", fmt.Errorf("%w: WriteXML requires a Component, VCalendar, or VCard", ErrInvalidArgument)
	}
	if comp == nil {
		return "", fmt.Errorf("%w: nil component", ErrInvalidArgument)
	}

	w := &xmlWriter{}
	w.b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if comp.Name == "VCALENDAR" {
		w.openTag("icalendar", `xmlns="`+XCalNamespace+`"`)
		w.writeXCalComponent(comp)
		w.closeTag("icalendar")
	} else {
		w.openTag("vcards", `xmlns="`+XCardNamespace+`"`)
		w.writeXCard(comp)
		w.closeTag("vcards")
	}
	return w.b.String(), nil
}

type xmlWriter struct {
	b     strings.Builder
	depth int
}

func (w *xmlWriter) indent() {
	for i := 0; i < w.depth; i++ {
		w.b.WriteByte(' ')
	}
}

func (w *xmlWriter) openTag(name, attr string) {
	w.indent()
	w.b.WriteByte('<')
	w.b.WriteString(name)
	if attr != "" {
		w.b.WriteByte(' ')
		w.b.WriteString(attr)
	}
	w.b.WriteString(">\n")
	w.depth++
}

func (w *xmlWriter) closeTag(name string) {
	w.depth--
	w.indent()
	w.b.WriteString("</")
	w.b.WriteString(name)
	w.b.WriteString(">\n")
}

func (w *xmlWriter) emptyTag(name string) {
	w.indent()
	w.b.WriteByte('<')
	w.b.WriteString(name)
	w.b.WriteString("/>\n")
}

func (w *xmlWriter) leafTag(name, text string) {
	if text == "" {
		w.emptyTag(name)
		return
	}
	w.indent()
	w.b.WriteByte('<')
	w.b.WriteString(name)
	w.b.WriteByte('>')
	w.b.WriteString(escapeXMLText(text))
	w.b.WriteString("</")
	w.b.WriteString(name)
	w.b.WriteString(">\n")
}

func (w *xmlWriter) writeXCalComponent(c *Component) {
	props := c.Properties()
	comps := c.Components()
	tag := strings.ToLower(c.Name)
	if len(props) == 0 && len(comps) == 0 {
		w.emptyTag(tag)
		return
	}
	w.openTag(tag, "")
	if len(props) > 0 {
		w.openTag("properties", "")
		for _, prop := range props {
			w.writeProperty(prop)
		}
		w.closeTag("properties")
	}
	if len(comps) > 0 {
		w.openTag("components", "")
		for _, sub := range comps {
			w.writeXCalComponent(sub)
		}
		w.closeTag("components")
	}
	w.closeTag(tag)
}

func (w *xmlWriter) writeXCard(c *Component) {
	// Group children by property.Group preserving first-seen group order.
	var groupOrder []string
	grouped := make(map[string][]*Property)
	for _, prop := range c.Properties() {
		if prop.Name == "VERSION" {
			continue
		}
		g := prop.Group
		if _, ok := grouped[g]; !ok {
			groupOrder = append(groupOrder, g)
		}
		grouped[g] = append(grouped[g], prop)
	}
	tag := strings.ToLower(c.Name)
	if len(groupOrder) == 0 {
		w.emptyTag(tag)
		return
	}
	w.openTag(tag, "")
	for _, g := range groupOrder {
		if g != "" {
			w.openTag("group", `name="`+escapeXMLAttr(strings.ToLower(g))+`"`)
		}
		for _, prop := range grouped[g] {
			if prop.Name == "XML" {
				// Emit XML property value as raw fragment.
				w.indent()
				w.b.WriteString(prop.Value())
				w.b.WriteByte('\n')
				continue
			}
			w.writeProperty(prop)
		}
		if g != "" {
			w.closeTag("group")
		}
	}
	w.closeTag(tag)
}

func (w *xmlWriter) writeProperty(p *Property) {
	tag := strings.ToLower(p.Name)
	w.openTag(tag, "")
	// Write parameters (excluding VALUE).
	var params []*Parameter
	for _, param := range p.rawParameters() {
		if param.Name == "VALUE" {
			continue
		}
		params = append(params, param)
	}
	if len(params) > 0 {
		w.openTag("parameters", "")
		for _, param := range params {
			ptag := strings.ToLower(param.Name)
			w.openTag(ptag, "")
			for _, item := range strings.Split(param.Value(), ",") {
				w.leafTag("text", item)
			}
			w.closeTag(ptag)
		}
		w.closeTag("parameters")
	}
	w.writePropertyValue(p)
	w.closeTag(tag)
}

func (w *xmlWriter) writePropertyValue(p *Property) {
	switch p.kind {
	case kindFloat:
		if p.Name == "GEO" && len(p.parts) >= 2 {
			w.leafTag("latitude", p.parts[0])
			w.leafTag("longitude", p.parts[1])
			return
		}
		for _, part := range p.parts {
			w.leafTag("float", part)
		}
		return

	case kindText:
		switch p.Name {
		case "REQUEST-STATUS":
			parts := p.Parts()
			if len(parts) > 0 {
				w.leafTag("code", parts[0])
			}
			if len(parts) > 1 {
				w.leafTag("description", parts[1])
			}
			if len(parts) > 2 {
				w.leafTag("data", parts[2])
			}
			return
		case "N":
			writeStructuredXMLElements(w, p, []string{"surname", "given", "additional", "prefix", "suffix"})
			return
		case "GENDER":
			writeStructuredXMLElements(w, p, []string{"sex", "text"})
			return
		case "ADR":
			writeStructuredXMLElements(w, p, []string{"pobox", "ext", "street", "locality", "region", "code", "country"})
			return
		case "CLIENTPIDMAP":
			writeStructuredXMLElements(w, p, []string{"sourceid", "uri"})
			return
		}

	case kindICalPeriod:
		vals := p.jsonValues()
		if len(vals) > 0 {
			if pair, ok := vals[0].([]string); ok && len(pair) == 2 {
				w.openTag("period", "")
				w.leafTag("start", pair[0])
				if len(pair[1]) > 0 && pair[1][0] == 'P' {
					w.leafTag("duration", pair[1])
				} else {
					w.leafTag("end", pair[1])
				}
				w.closeTag("period")
			}
		}
		return

	case kindICalRecur:
		w.openTag("recur", "")
		for _, k := range p.recurOrder {
			vals, ok := p.recurParts[k]
			if !ok {
				continue
			}
			kl := strings.ToLower(k)
			if kl == "count" && len(vals) > 0 {
				n, _ := strconv.Atoi(vals[0])
				w.leafTag(kl, strconv.Itoa(n))
			} else if kl == "until" && len(vals) > 0 {
				w.leafTag(kl, formatICalUntilJSON(vals[0]))
			} else {
				for _, v := range vals {
					w.leafTag(kl, v)
				}
			}
		}
		w.closeTag("recur")
		return

	case kindVCardDateAndOrTime, kindVCardDate, kindVCardDateTime:
		vt := strings.ToLower(p.ValueType())
		val := p.Value()
		if parts, err := ParseVCardDateAndOrTime(val); err == nil {
			w.leafTag(vt, formatVCardCompactXML(parts))
		} else {
			w.leafTag(vt, val)
		}
		return

	case kindVCardTimeStamp:
		w.leafTag("timestamp", p.Value())
		return
	}

	vt := strings.ToLower(p.ValueType())
	for _, v := range p.jsonValues() {
		switch tv := v.(type) {
		case []any:
			for _, sub := range tv {
				w.leafTag(vt, jsonScalarToString(sub))
			}
		case []string:
			for _, sub := range tv {
				w.leafTag(vt, sub)
			}
		default:
			w.leafTag(vt, jsonScalarToString(tv))
		}
	}
}

func writeStructuredXMLElements(w *xmlWriter, p *Property, tags []string) {
	parts := p.Parts()
	for i, tag := range tags {
		val := ""
		if i < len(parts) {
			val = parts[i]
		}
		w.leafTag(tag, val)
	}
}

func formatVCardCompactXML(parts VCardDateParts) string {
	var b strings.Builder
	if parts.Year != "" {
		b.WriteString(parts.Year)
		if parts.Month != "" {
			if parts.Date == "" {
				b.WriteByte('-')
			}
			b.WriteString(parts.Month)
			b.WriteString(parts.Date)
		}
	} else if parts.Month != "" {
		b.WriteString("--")
		b.WriteString(parts.Month)
		b.WriteString(parts.Date)
	} else if parts.Date != "" {
		b.WriteString("---")
		b.WriteString(parts.Date)
	}

	if parts.Hour != "" || parts.Minute != "" || parts.Second != "" {
		if b.Len() > 0 {
			b.WriteByte('T')
		}
		if parts.Hour != "" {
			b.WriteString(parts.Hour)
			b.WriteString(parts.Minute)
			b.WriteString(parts.Second)
		} else if parts.Minute != "" {
			b.WriteByte('-')
			b.WriteString(parts.Minute)
			b.WriteString(parts.Second)
		} else if parts.Second != "" {
			b.WriteString("--")
			b.WriteString(parts.Second)
		}
		b.WriteString(parts.Timezone)
	}
	return b.String()
}

func escapeXMLText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func escapeXMLAttr(s string) string {
	s = escapeXMLText(s)
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}
