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
	// MaxXMLNamespaceDeclarations is the most namespace declarations that may be in scope at one time
	// while xCal or xCard is read: those of an element and of every element that contains it. A
	// lookup of a namespace walks the declarations in scope, so this bounds the walk. It is a fixed
	// bound and not a field of Limits.
	MaxXMLNamespaceDeclarations = 256

	// XCalNamespace is the RFC 6321 xCal XML namespace.
	//
	// PHP equivalent: Sabre\VObject\Parser\XML::XCAL_NAMESPACE.
	XCalNamespace = "urn:ietf:params:xml:ns:icalendar-2.0"

	// XCardNamespace is the RFC 6351 xCard XML namespace.
	//
	// PHP equivalent: Sabre\VObject\Parser\XML::XCARD_NAMESPACE.
	XCardNamespace = "urn:ietf:params:xml:ns:vcard-4.0"
)

type xmlContentItem struct {
	text  string
	child *xmlNode
}

type xmlNode struct {
	name     xml.Name
	ns       int // the number of the namespace of the element
	attrs    []xmlAttr
	children []*xmlNode
	items    []xmlContentItem
	text     strings.Builder
}

// xmlAttr is an attribute as the reader keeps it: its name with the namespace URI in place of the
// prefix, its value, and the number of its namespace (noNamespace when it has none). A namespace
// declaration keeps the prefix `xmlns` in place of the namespace.
type xmlAttr struct {
	name  xml.Name
	value string
	ns    int
}

const (
	// xmlNamespace is the namespace of the `xml` prefix, which every document may use without declaring it.
	xmlNamespace = "http://www.w3.org/XML/1998/namespace"
	// xmlnsNamespace is the namespace of the `xmlns` prefix, which no declaration may use.
	xmlnsNamespace = "http://www.w3.org/2000/xmlns/"

	// noNamespace is the number of "no namespace", of an element without a prefix outside a default
	// namespace and of an attribute without a prefix.
	noNamespace = 0
	// xmlNamespaceID is the number of the namespace of the `xml` prefix.
	xmlNamespaceID = 1

	xmlUndeclaredPrefix   = "invalid XML: an element or an attribute uses a namespace prefix that is not declared"
	xmlReservedPrefix     = "invalid XML: a namespace declaration binds a prefix or a namespace name that XML reserves"
	xmlEmptyNamespace     = "invalid XML: a namespace prefix is declared with an empty namespace name"
	xmlDuplicateAttribute = "invalid XML: an element has the same attribute more than once"
	xmlClosedBy           = "invalid XML: element <%s> closed by </%s>"
	xmlUnexpectedEnd      = "invalid XML: unexpected end element </%s>"
	xmlUnclosed           = "invalid XML: unexpected end of input inside an element"
)

// xmlBinding is a prefix and the number of the namespace a declaration bound it to.
type xmlBinding struct {
	prefix    string
	namespace int
}

// xmlNamespaces holds the namespace declarations in scope while a document is read, and gives each
// namespace name of the document a number. A name is resolved once, where a declaration says it:
// an element or an attribute in that namespace holds the number and never reads the name again.
type xmlNamespaces struct {
	// bindings are in scope, the latest last. The first is the `xml` prefix.
	bindings []xmlBinding
	// open gives the declarations of each open element, to take them out of the scope when it closes.
	open []int
	// where the bindings of the element being read start.
	mark  int
	index map[string]int
	names []string
}

func newXMLNamespaces() *xmlNamespaces {
	return &xmlNamespaces{
		bindings: []xmlBinding{{prefix: "xml", namespace: xmlNamespaceID}},
		index:    map[string]int{"": noNamespace, xmlNamespace: xmlNamespaceID},
		names:    []string{"", xmlNamespace},
	}
}

// writtenName gives an element's name as the document writes it, prefix included.
func writtenName(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

// name is the namespace name that has the number.
func (ns *xmlNamespaces) name(id int) string {
	return ns.names[id]
}

// lookup gives the number of the namespace a prefix is bound to: that of its latest declaration in scope.
func (ns *xmlNamespaces) lookup(prefix string) (int, bool) {
	for i := len(ns.bindings) - 1; i >= 0; i-- {
		if ns.bindings[i].prefix == prefix {
			return ns.bindings[i].namespace, true
		}
	}
	return noNamespace, false
}

// namespaceOf gives the number of the namespace a name is in: a name with a prefix needs the prefix
// declared; a name without one is in the default namespace when one is declared.
func (ns *xmlNamespaces) namespaceOf(prefix string) (int, error) {
	if id, ok := ns.lookup(prefix); ok {
		return id, nil
	}
	if prefix == "" {
		return noNamespace, nil
	}
	return noNamespace, fmt.Errorf("%w: %s", ErrParse, xmlUndeclaredPrefix)
}

// startElement is called before an element's tag is read: the declarations it makes come after
// those in scope.
func (ns *xmlNamespaces) startElement() {
	ns.mark = len(ns.bindings)
}

// elementOpened leaves the declarations of the element that was read in scope.
func (ns *xmlNamespaces) elementOpened() {
	ns.open = append(ns.open, len(ns.bindings)-ns.mark)
}

// elementClosed takes the declarations of an open element out of scope.
func (ns *xmlNamespaces) elementClosed() {
	declared := ns.open[len(ns.open)-1]
	ns.open = ns.open[:len(ns.open)-1]
	ns.bindings = ns.bindings[:len(ns.bindings)-declared]
}

// declare binds a prefix to the namespace name a declaration gives. The value is the one
// encoding/xml decoded. XML reserves some prefixes and namespace names, and a prefix may not be
// declared with an empty namespace name: PHP's parser refuses those too.
func (ns *xmlNamespaces) declare(prefix, namespace string) error {
	reserved := prefix == "xmlns" || namespace == xmlnsNamespace ||
		(prefix == "xml" && namespace != xmlNamespace) ||
		(prefix != "xml" && namespace == xmlNamespace)
	if reserved {
		return fmt.Errorf("%w: %s", ErrParse, xmlReservedPrefix)
	}
	if prefix != "" && namespace == "" {
		return fmt.Errorf("%w: %s", ErrParse, xmlEmptyNamespace)
	}
	if prefix == "xml" {
		// Bound from the start.
		return nil
	}
	// Besides the `xml` prefix, the bindings are the declarations in scope: those of the open
	// elements and those this element made so far.
	if len(ns.bindings)-1 >= MaxXMLNamespaceDeclarations {
		return fmt.Errorf("%w: XML namespace declarations in scope exceed MaxXMLNamespaceDeclarations (%d)",
			ErrLimitExceeded, MaxXMLNamespaceDeclarations)
	}
	id, ok := ns.index[namespace]
	if !ok {
		id = len(ns.names)
		ns.names = append(ns.names, namespace)
		ns.index[namespace] = id
	}
	ns.bindings = append(ns.bindings, xmlBinding{prefix: prefix, namespace: id})
	return nil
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

	maxDecoded := cfg.limits.MaxInputBytes * 2
	if maxDecoded < cfg.limits.MaxInputBytes {
		maxDecoded = cfg.limits.MaxInputBytes
	}
	p := &xmlDocParser{cfg: cfg, maxDecodedBytes: maxDecoded}
	switch {
	case rootEl.name.Space == XCalNamespace && rootEl.name.Local == "icalendar":
		p.root = newComponentInternal(nil, "VCALENDAR", cfg)
		p.root.root = p.root
		p.componentCount = 1
		if len(rootEl.children) > 1 {
			return nil, fmt.Errorf("%w: <icalendar> must contain at most one <vcalendar> element", ErrParse)
		}
		if len(rootEl.children) == 1 {
			vc := rootEl.children[0]
			if vc.name.Space != XCalNamespace || vc.name.Local != "vcalendar" {
				return nil, fmt.Errorf("%w: unexpected child <%s> in <icalendar>", ErrParse, vc.name.Local)
			}
			if err := p.parseXCalComponent(p.root, vc, 1); err != nil {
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
		if len(rootEl.children) > 1 {
			return nil, fmt.Errorf("%w: <vcards> must contain at most one <vcard> element", ErrParse)
		}
		if len(rootEl.children) == 1 {
			vc := rootEl.children[0]
			if vc.name.Space != XCardNamespace || vc.name.Local != "vcard" {
				return nil, fmt.Errorf("%w: unexpected child <%s> in <vcards>", ErrParse, vc.name.Local)
			}
			// xCard root contains <vcard> whose children are properties and <group>s.
			if err := p.parseProperties(p.root, vc.children, ""); err != nil {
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

// parseSafeXMLTree reads the elements of a document into a tree.
//
// The decoder only splits the document into tokens: the port keeps the namespace declarations
// itself. encoding/xml leaves a prefix that is not declared in place of the namespace and accepts
// declarations XML forbids, where PHP's parser refuses the document.
func parseSafeXMLTree(raw []byte, limits Limits) (*xmlNode, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	// Entity map left nil so Go's xml.Decoder never expands custom or external entities.
	var stack []*xmlNode
	// The names as they are written of the open elements, for the closing tags.
	var openNames []xml.Name
	var root *xmlNode
	namespaces := newXMLNamespaces()
	tokens := 0
	for {
		tok, err := dec.RawToken()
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
			if len(stack) == 0 && root != nil {
				return nil, fmt.Errorf("%w: multiple top-level XML elements are not allowed", ErrParse)
			}
			if len(stack) >= limits.MaxXMLDepth {
				return nil, fmt.Errorf("%w: XML nesting depth exceeds MaxXMLDepth (%d)", ErrLimitExceeded, limits.MaxXMLDepth)
			}
			node, err := startXMLNode(namespaces, t)
			if err != nil {
				return nil, err
			}
			if len(stack) == 0 {
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
				parent.items = append(parent.items, xmlContentItem{child: node})
			}
			stack = append(stack, node)
			openNames = append(openNames, t.Name)
			namespaces.elementOpened()
		case xml.EndElement:
			// A closing tag repeats the name of its opening tag as it is written.
			if len(stack) == 0 {
				return nil, fmt.Errorf("%w: "+xmlUnexpectedEnd, ErrParse, writtenName(t.Name))
			}
			top := len(stack) - 1
			if openNames[top].Space != t.Name.Space || openNames[top].Local != t.Name.Local {
				return nil, fmt.Errorf("%w: "+xmlClosedBy, ErrParse, writtenName(openNames[top]), writtenName(t.Name))
			}
			stack = stack[:top]
			openNames = openNames[:top]
			namespaces.elementClosed()
		case xml.CharData:
			if len(stack) == 0 {
				if len(bytes.TrimSpace(t)) > 0 {
					return nil, fmt.Errorf("%w: unexpected text outside root XML element", ErrParse)
				}
				continue
			}
			parent := stack[len(stack)-1]
			parent.text.Write(t)
			parent.items = append(parent.items, xmlContentItem{text: string(t)})
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrParse, xmlUnclosed)
	}
	return root, nil
}

type xmlAttrKey struct {
	ns    int
	local string
}

// startXMLNode reads a start tag: the namespaces its declarations bind, the namespace of the
// element and of its attributes. The declarations of the element are in scope over its whole
// start tag, so its name and its attributes may use a prefix that the tag declares.
func startXMLNode(namespaces *xmlNamespaces, t xml.StartElement) (*xmlNode, error) {
	namespaces.startElement()
	var seenDecls map[string]struct{}
	for _, a := range t.Attr {
		var prefix string
		switch {
		case a.Name.Space == "xmlns":
			prefix = a.Name.Local
		case a.Name.Space == "" && a.Name.Local == "xmlns":
			prefix = ""
		default:
			continue
		}
		if len(t.Attr) > 1 {
			if seenDecls == nil {
				seenDecls = make(map[string]struct{})
			}
			if _, dup := seenDecls[prefix]; dup {
				return nil, fmt.Errorf("%w: %s", ErrParse, xmlDuplicateAttribute)
			}
			seenDecls[prefix] = struct{}{}
		}
		if err := namespaces.declare(prefix, a.Value); err != nil {
			return nil, err
		}
	}
	elementNS, err := namespaces.namespaceOf(t.Name.Space)
	if err != nil {
		return nil, err
	}
	node := &xmlNode{
		name: xml.Name{Space: namespaces.name(elementNS), Local: t.Name.Local},
		ns:   elementNS,
	}
	node.attrs = make([]xmlAttr, 0, len(t.Attr))
	var seenAttrs map[xmlAttrKey]struct{}
	for _, a := range t.Attr {
		attr := xmlAttr{name: a.Name, value: a.Value}
		if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
			node.attrs = append(node.attrs, attr)
			continue
		}
		// An attribute with a prefix is in that namespace; one without is in none, whatever the
		// default namespace is.
		if a.Name.Space != "" {
			attrNS, err := namespaces.namespaceOf(a.Name.Space)
			if err != nil {
				return nil, err
			}
			attr.name.Space = namespaces.name(attrNS)
			attr.ns = attrNS
		}
		if len(t.Attr) > 1 {
			if seenAttrs == nil {
				seenAttrs = make(map[xmlAttrKey]struct{}, len(t.Attr))
			}
			key := xmlAttrKey{ns: attr.ns, local: attr.name.Local}
			if _, dup := seenAttrs[key]; dup {
				return nil, fmt.Errorf("%w: %s", ErrParse, xmlDuplicateAttribute)
			}
			seenAttrs[key] = struct{}{}
		}
		node.attrs = append(node.attrs, attr)
	}
	return node, nil
}

type xmlDocParser struct {
	cfg             options
	root            *Component
	componentCount  int
	propertyCount   int
	decodedBytes    int
	maxDecodedBytes int
}

func (p *xmlDocParser) chargeBytes(n int) error {
	if n <= 0 {
		return nil
	}
	p.decodedBytes += n
	if p.maxDecodedBytes > 0 && p.decodedBytes > p.maxDecodedBytes {
		return fmt.Errorf("%w: decoded XML content exceeds budget (%d bytes)", ErrLimitExceeded, p.maxDecodedBytes)
	}
	return nil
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
				if !isSafeMimeToken(subEl.name.Local) {
					return fmt.Errorf("%w: invalid xCal component name %q", ErrParse, subEl.name.Local)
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

func (p *xmlDocParser) parseProperties(parent *Component, elements []*xmlNode, groupName string) error {
	for _, el := range elements {
		ns := el.name.Space
		local := el.name.Local

		// Foreign namespace element -> XML property (xCard RFC 6351 §6.1.5).
		if ns != XCalNamespace && ns != XCardNamespace {
			if err := p.checkPropCount(); err != nil {
				return err
			}
			if err := p.chargeBytes(len(groupName) + 4); err != nil {
				return err
			}
			raw, err := renderForeignXMLElementBounded(el, &p.decodedBytes, p.maxDecodedBytes)
			if err != nil {
				return err
			}
			prop := p.root.CreateProperty("XML", raw, nil, "")
			prop.Group = groupName
			parent.Add(prop)
			continue
		}

		// <group name="..."> in xCard.
		if local == "group" {
			// The `name` of the group is an attribute without a prefix, as PHP's parser keeps
			// attributes with a prefix under another name.
			var gName string
			for _, a := range el.attrs {
				if a.name.Local == "name" && a.ns == noNamespace {
					gName = a.value
					break
				}
			}
			if gName == "" {
				continue
			}
			if !isSafeMimeToken(gName) {
				return fmt.Errorf("%w: invalid xCard group name %q", ErrParse, gName)
			}
			if err := p.parseProperties(parent, el.children, strings.ToUpper(gName)); err != nil {
				return err
			}
			continue
		}

		propName := strings.ToUpper(local)
		if !isSafeMimeToken(local) || propName == "BEGIN" || propName == "END" {
			return fmt.Errorf("%w: invalid XML property name %q", ErrParse, local)
		}
		if err := p.checkPropCount(); err != nil {
			return err
		}
		if err := p.chargeBytes(len(groupName) + len(local)); err != nil {
			return err
		}
		type xmlParam struct {
			name string
			vals []string
		}
		var orderedParams []xmlParam
		paramSeen := make(map[string]int)
		setParam := func(k string, v []string) {
			if idx, ok := paramSeen[k]; ok {
				orderedParams[idx].vals = v
			} else {
				paramSeen[k] = len(orderedParams)
				orderedParams = append(orderedParams, xmlParam{name: k, vals: v})
			}
		}
		var valueChildren []*xmlNode
		for _, ch := range el.children {
			if ch.name.Local == "parameters" {
				for _, paramEl := range ch.children {
					if !isSafeMimeToken(paramEl.name.Local) {
						return fmt.Errorf("%w: invalid XML parameter name %q", ErrParse, paramEl.name.Local)
					}
					if len(orderedParams) >= p.cfg.limits.MaxParametersPerProperty {
						return fmt.Errorf("%w: property %s exceeds MaxParametersPerProperty (%d)", ErrLimitExceeded, propName, p.cfg.limits.MaxParametersPerProperty)
					}
					var pvals []string
					for _, pvEl := range paramEl.children {
						txt := pvEl.text.String()
						if err := p.chargeBytes(len(txt)); err != nil {
							return err
						}
						pvals = append(pvals, txt)
					}
					if len(pvals) > p.cfg.limits.MaxParameterValues {
						return fmt.Errorf("%w: parameter %s exceeds MaxParameterValues (%d)", ErrLimitExceeded, paramEl.name.Local, p.cfg.limits.MaxParameterValues)
					}
					setParam(strings.ToUpper(paramEl.name.Local), []string{strings.Join(pvals, ",")})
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
					setParam("VALUE", []string{"PERIOD"})
					valueType = "period"
					jsonVals = append(jsonVals, xmlPeriodToPair(vc))
				} else {
					if vc.name.Local == "date" {
						setParam("VALUE", []string{"DATE"})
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
				if !isSafeMimeToken(valueType) {
					return fmt.Errorf("%w: invalid XML value type %q", ErrParse, valueType)
				}
				if valueType == "date" {
					setParam("VALUE", []string{"DATE"})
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

		prop := p.root.CreateProperty(propName, "", nil, valueType)
		prop.Group = groupName
		for _, pm := range orderedParams {
			prop.SetParam(pm.name, pm.vals...)
		}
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

// renderForeignXMLElementBounded writes a foreign element as the value of an `XML` property: every
// attribute with a prefix gets one of its own, declared once for the namespace.
//
// Namespaces are compared by their number and never by the bytes of their names, which a document
// may make long.
func renderForeignXMLElementBounded(el *xmlNode, used *int, maxBytes int) (string, error) {
	var b strings.Builder
	write := func(s string) error {
		if maxBytes > 0 && *used+len(s) > maxBytes {
			return fmt.Errorf("%w: foreign XML fragment exceeds budget (%d bytes)", ErrLimitExceeded, maxBytes)
		}
		*used += len(s)
		b.WriteString(s)
		return nil
	}
	var walk func(n *xmlNode, parentNS int, nsCounter *int) error
	walk = func(n *xmlNode, parentNS int, nsCounter *int) error {
		if err := write("<"); err != nil {
			return err
		}
		if err := write(n.name.Local); err != nil {
			return err
		}
		if n.ns != parentNS {
			if err := write(` xmlns="`); err != nil {
				return err
			}
			if err := write(escapeXMLAttr(n.name.Space)); err != nil {
				return err
			}
			if err := write(`"`); err != nil {
				return err
			}
		}
		nsPrefixes := make(map[int]string)
		for _, a := range n.attrs {
			if (a.name.Local == "xmlns" && a.name.Space == "") || a.name.Space == "xmlns" {
				continue
			}
			attrName := a.name.Local
			if a.ns == xmlNamespaceID {
				attrName = "xml:" + a.name.Local
			} else if a.ns != noNamespace {
				prefix, ok := nsPrefixes[a.ns]
				if !ok {
					*nsCounter++
					prefix = "ns" + strconv.Itoa(*nsCounter)
					nsPrefixes[a.ns] = prefix
					if err := write(` xmlns:` + prefix + `="` + escapeXMLAttr(a.name.Space) + `"`); err != nil {
						return err
					}
				}
				attrName = prefix + ":" + a.name.Local
			}
			if err := write(" " + attrName + `="` + escapeXMLAttr(a.value) + `"`); err != nil {
				return err
			}
		}
		if err := write(">"); err != nil {
			return err
		}
		for _, it := range n.items {
			if it.child != nil {
				if err := walk(it.child, n.ns, nsCounter); err != nil {
					return err
				}
			} else if it.text != "" {
				if err := write(escapeXMLText(it.text)); err != nil {
					return err
				}
			}
		}
		return write("</" + n.name.Local + ">")
	}
	nsCounter := 0
	if err := walk(el, noNamespace, &nsCounter); err != nil {
		return "", err
	}
	return b.String(), nil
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

	limits := DefaultLimits()
	if comp.limits.MaxXMLTokens > 0 {
		limits = comp.limits
	}
	maxFragTotal := limits.MaxInputBytes * 2
	if maxFragTotal < limits.MaxInputBytes {
		maxFragTotal = limits.MaxInputBytes
	}
	w := &xmlWriter{limits: limits, maxXMLPropBytes: maxFragTotal}
	w.b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if comp.Name == "VCALENDAR" {
		w.openTag("icalendar", `xmlns="`+XCalNamespace+`"`)
		if err := w.writeXCalComponent(comp); err != nil {
			return "", err
		}
		w.closeTag("icalendar")
	} else {
		w.openTag("vcards", `xmlns="`+XCardNamespace+`"`)
		if err := w.writeXCard(comp); err != nil {
			return "", err
		}
		w.closeTag("vcards")
	}
	return w.b.String(), nil
}

type xmlWriter struct {
	b               strings.Builder
	depth           int
	limits          Limits
	xmlPropUsed     int
	maxXMLPropBytes int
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

func (w *xmlWriter) writeXCalComponent(c *Component) error {
	if !isSafeMimeToken(c.Name) {
		return fmt.Errorf("%w: invalid component name for xCal: %q", ErrInvalidData, c.Name)
	}
	props := c.Properties()
	comps := c.Components()
	tag := strings.ToLower(c.Name)
	if len(props) == 0 && len(comps) == 0 {
		w.emptyTag(tag)
		return nil
	}
	w.openTag(tag, "")
	if len(props) > 0 {
		w.openTag("properties", "")
		for _, prop := range props {
			if err := w.writeProperty(prop); err != nil {
				return err
			}
		}
		w.closeTag("properties")
	}
	if len(comps) > 0 {
		w.openTag("components", "")
		for _, sub := range comps {
			if err := w.writeXCalComponent(sub); err != nil {
				return err
			}
		}
		w.closeTag("components")
	}
	w.closeTag(tag)
	return nil
}

func (w *xmlWriter) writeXCard(c *Component) error {
	if !isSafeMimeToken(c.Name) {
		return fmt.Errorf("%w: invalid component name for xCard: %q", ErrInvalidData, c.Name)
	}
	// Group children by property.Group preserving first-seen group order.
	var groupOrder []string
	grouped := make(map[string][]*Property)
	for _, prop := range c.Properties() {
		if prop.Name == "VERSION" {
			continue
		}
		g := prop.Group
		if g != "" && !isSafeMimeToken(g) {
			return fmt.Errorf("%w: invalid group name for xCard: %q", ErrInvalidData, g)
		}
		if _, ok := grouped[g]; !ok {
			groupOrder = append(groupOrder, g)
		}
		grouped[g] = append(grouped[g], prop)
	}
	tag := strings.ToLower(c.Name)
	if len(groupOrder) == 0 {
		w.emptyTag(tag)
		return nil
	}
	w.openTag(tag, "")
	for _, g := range groupOrder {
		if g != "" {
			w.openTag("group", `name="`+escapeXMLAttr(strings.ToLower(g))+`"`)
		}
		for _, prop := range grouped[g] {
			if prop.Name == "XML" {
				// Validate and re-serialize foreign XML through parseSafeXMLTree
				// so raw untrusted markup from vCard/jCard can never inject XML/DTDs.
				frag := prop.Value()
				if len(frag) > w.limits.MaxUnfoldedPropertyBytes {
					return fmt.Errorf("%w: XML property value exceeds MaxUnfoldedPropertyBytes (%d)", ErrLimitExceeded, w.limits.MaxUnfoldedPropertyBytes)
				}
				el, err := parseSafeXMLTree([]byte(frag), w.limits)
				if err != nil || el == nil {
					return fmt.Errorf("%w: invalid XML property fragment", ErrInvalidData)
				}
				if el.name.Space == "" || el.name.Space == XCardNamespace || el.name.Space == XCalNamespace {
					return fmt.Errorf("%w: XML property must use a foreign namespace", ErrInvalidData)
				}
				perPropUsed := 0
				safeFrag, err := renderForeignXMLElementBounded(el, &perPropUsed, w.limits.MaxUnfoldedPropertyBytes)
				if err != nil {
					return err
				}
				w.xmlPropUsed += len(safeFrag)
				if w.maxXMLPropBytes > 0 && w.xmlPropUsed > w.maxXMLPropBytes {
					return fmt.Errorf("%w: total XML property output exceeds budget (%d bytes)", ErrLimitExceeded, w.maxXMLPropBytes)
				}
				w.indent()
				w.b.WriteString(safeFrag)
				w.b.WriteByte('\n')
				continue
			}
			if err := w.writeProperty(prop); err != nil {
				return err
			}
		}
		if g != "" {
			w.closeTag("group")
		}
	}
	w.closeTag(tag)
	return nil
}

func (w *xmlWriter) writeProperty(p *Property) error {
	if !isSafeMimeToken(p.Name) {
		return fmt.Errorf("%w: invalid property name for XML: %q", ErrInvalidData, p.Name)
	}
	tag := strings.ToLower(p.Name)
	w.openTag(tag, "")
	// Write parameters (excluding VALUE).
	var params []*Parameter
	for _, param := range p.rawParameters() {
		if param.Name == "VALUE" {
			continue
		}
		if !isSafeMimeToken(param.Name) {
			return fmt.Errorf("%w: invalid parameter name for XML: %q", ErrInvalidData, param.Name)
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
	if err := w.writePropertyValue(p); err != nil {
		return err
	}
	w.closeTag(tag)
	return nil
}

func (w *xmlWriter) writePropertyValue(p *Property) error {
	switch p.kind {
	case kindFloat:
		if p.Name == "GEO" && len(p.parts) >= 2 {
			w.leafTag("latitude", p.parts[0])
			w.leafTag("longitude", p.parts[1])
			return nil
		}
		for _, part := range p.parts {
			w.leafTag("float", part)
		}
		return nil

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
			return nil
		case "N":
			writeStructuredXMLElements(w, p, []string{"surname", "given", "additional", "prefix", "suffix"})
			return nil
		case "GENDER":
			writeStructuredXMLElements(w, p, []string{"sex", "text"})
			return nil
		case "ADR":
			writeStructuredXMLElements(w, p, []string{"pobox", "ext", "street", "locality", "region", "code", "country"})
			return nil
		case "CLIENTPIDMAP":
			writeStructuredXMLElements(w, p, []string{"sourceid", "uri"})
			return nil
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
		return nil

	case kindICalRecur:
		w.openTag("recur", "")
		for _, k := range p.recurOrder {
			if !isSafeMimeToken(k) {
				return fmt.Errorf("%w: invalid RRULE key for XML: %q", ErrInvalidData, k)
			}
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
		return nil

	case kindVCardDateAndOrTime, kindVCardDate, kindVCardDateTime:
		vt := strings.ToLower(p.ValueType())
		val := p.Value()
		if parts, err := ParseVCardDateAndOrTime(val); err == nil {
			w.leafTag(vt, formatVCardCompactXML(parts))
		} else {
			w.leafTag(vt, val)
		}
		return nil

	case kindVCardTimeStamp:
		w.leafTag("timestamp", p.Value())
		return nil
	}

	vt := strings.ToLower(p.ValueType())
	if !isSafeMimeToken(vt) {
		return fmt.Errorf("%w: invalid value type for XML: %q", ErrInvalidData, vt)
	}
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
	return nil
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
