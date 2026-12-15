// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"fmt"
	"strings"
	"time"
)

// DocumentType identifies the iCalendar or vCard specification version of a Document.
//
// PHP equivalent: Sabre\VObject\Document::UNKNOWN .. VCARD40.
type DocumentType int

const (
	// DocumentUnknown indicates an unrecognized or unversioned document.
	DocumentUnknown DocumentType = 1
	// VCalendar10 represents legacy vCalendar 1.0.
	VCalendar10 DocumentType = 2
	// ICalendar20 represents RFC 5545 iCalendar 2.0.
	ICalendar20 DocumentType = 3
	// VCard21 represents vCard 2.1.
	VCard21 DocumentType = 4
	// VCard30 represents RFC 2426 vCard 3.0.
	VCard30 DocumentType = 5
	// VCard40 represents RFC 6350 vCard 4.0.
	VCard40 DocumentType = 6
)

// String returns a human-readable document type label.
func (d DocumentType) String() string {
	switch d {
	case VCalendar10:
		return "VCALENDAR 1.0"
	case ICalendar20:
		return "ICALENDAR 2.0"
	case VCard21:
		return "VCARD 2.1"
	case VCard30:
		return "VCARD 3.0"
	case VCard40:
		return "VCARD 4.0"
	default:
		return "UNKNOWN"
	}
}

// ValidateOption controls validation profiles and automatic repair.
//
// PHP equivalent: Sabre\VObject\Node::REPAIR, PROFILE_CARDDAV, PROFILE_CALDAV.
type ValidateOption uint

const (
	// ValidateRepair attempts automatic repair of supported validation problems.
	ValidateRepair ValidateOption = 1
	// ValidateProfileCardDAV applies RFC 6352 CardDAV validation rules.
	ValidateProfileCardDAV ValidateOption = 2
	// ValidateProfileCalDAV applies RFC 4791 CalDAV validation rules.
	ValidateProfileCalDAV ValidateOption = 4
)

// ValidationLevel indicates the severity of a validation finding.
type ValidationLevel int

const (
	// LevelRepaired means the issue was automatically repaired (ValidateRepair enabled).
	LevelRepaired ValidationLevel = 1
	// LevelWarning means an inconsequential issue or recommendation.
	LevelWarning ValidationLevel = 2
	// LevelError means a severe specification violation.
	LevelError ValidationLevel = 3
)

// ValidationMessage describes a single finding returned by Validate.
//
// PHP equivalent: ['level' => int, 'message' => string, 'node' => Node].
type ValidationMessage struct {
	Level   ValidationLevel
	Message string
	Node    Node
}

// Node is implemented by Component, VCalendar, VCard, Property, and Parameter.
//
// PHP equivalent: Sabre\VObject\Node.
type Node interface {
	Serialize() string
	Validate(options ValidateOption) []ValidationMessage
	nodeMarker()
}

// Parameter represents a property parameter (such as TYPE=WORK,CELL or TZID=Europe/Berlin).
//
// PHP equivalent: Sabre\VObject\Parameter.
type Parameter struct {
	Name      string
	NoName    bool
	values    []string
	valueless bool
	root      *Component
	parent    *Property
}

func (*Parameter) nodeMarker() {}

// NewParameter constructs a parameter attached to root. If name is empty, the
// parameter name is inferred via [GuessParameterNameByValue] (matching vCard 2.1
// bare parameters) and NoName is set to true.
func NewParameter(root *Component, name string, values ...string) *Parameter {
	p := &Parameter{root: root}
	if name == "" {
		p.NoName = true
		if len(values) > 0 {
			guessed := GuessParameterNameByValue(values[0])
			if guessed == "" {
				p.NoName = false
				p.Name = strings.ToUpper(values[0])
				p.valueless = true
				return p
			}
			p.Name = guessed
			p.values = append([]string(nil), values...)
		}
		return p
	}
	p.Name = strings.ToUpper(name)
	if len(values) == 0 {
		p.valueless = true
	} else {
		p.values = append([]string(nil), values...)
	}
	return p
}

// GuessParameterNameByValue infers a vCard 2.1 parameter name from a bare value.
// Returns "ENCODING", "TYPE", "VALUE", or "" when unrecognized.
//
// PHP equivalent: Sabre\VObject\Parameter::guessParameterNameByValue.
func GuessParameterNameByValue(value string) string {
	switch strings.ToUpper(value) {
	case "7-BIT", "QUOTED-PRINTABLE", "BASE64":
		return "ENCODING"
	case "WORK", "HOME", "PREF", "DOM", "INTL", "POSTAL", "PARCEL",
		"VOICE", "FAX", "MSG", "CELL", "PAGER", "BBS", "MODEM", "CAR",
		"ISDN", "VIDEO", "AOL", "APPLELINK", "ATTMAIL", "CIS", "EWORLD",
		"INTERNET", "IBMMAIL", "MCIMAIL", "POWERSHARE", "PRODIGY", "TLX",
		"X400", "GIF", "CGM", "WMF", "BMP", "DIB", "PICT", "TIFF", "PDF",
		"PS", "JPEG", "MPEG", "MPEG2", "AVI", "QTIME", "WAVE", "PCM",
		"AIFF", "X509", "PGP":
		return "TYPE"
	case "INLINE", "URL", "CONTENT-ID", "CID":
		return "VALUE"
	default:
		return ""
	}
}

// Value returns the parameter value, comma-joining multiple parts.
func (p *Parameter) Value() string {
	if p == nil || p.valueless || len(p.values) == 0 {
		return ""
	}
	if len(p.values) == 1 {
		return p.values[0]
	}
	return strings.Join(p.values, ",")
}

// String returns Value().
func (p *Parameter) String() string {
	return p.Value()
}

// Parts returns a copy of all parameter value parts.
func (p *Parameter) Parts() []string {
	if p == nil || p.valueless || len(p.values) == 0 {
		return nil
	}
	out := make([]string, len(p.values))
	copy(out, p.values)
	return out
}

// SetValue replaces the parameter's value with a single string.
func (p *Parameter) SetValue(v string) {
	p.valueless = false
	p.values = []string{v}
}

// SetParts replaces the parameter's parts.
func (p *Parameter) SetParts(parts []string) {
	if len(parts) == 0 {
		p.valueless = true
		p.values = nil
		return
	}
	p.valueless = false
	p.values = append([]string(nil), parts...)
}

// AddValue appends one or more values to the parameter.
func (p *Parameter) AddValue(parts ...string) {
	if len(parts) == 0 {
		return
	}
	p.valueless = false
	p.values = append(p.values, parts...)
}

// Has reports whether value appears among the parameter's parts (case-insensitive).
//
// PHP equivalent: Sabre\VObject\Parameter::has.
func (p *Parameter) Has(value string) bool {
	if p == nil || p.valueless {
		return false
	}
	for _, v := range p.values {
		if strings.EqualFold(v, value) {
			return true
		}
	}
	return false
}

// Clone returns a deep copy of the parameter.
func (p *Parameter) Clone() *Parameter {
	if p == nil {
		return nil
	}
	cp := &Parameter{
		Name:      p.Name,
		NoName:    p.NoName,
		valueless: p.valueless,
		root:      p.root,
	}
	if len(p.values) > 0 {
		cp.values = append([]string(nil), p.values...)
	}
	return cp
}

// Validate returns validation findings for this parameter (none in sabre/vobject 5.0.0).
func (p *Parameter) Validate(_ ValidateOption) []ValidationMessage {
	return nil
}

// Component represents a VCALENDAR, VCARD, VEVENT, VTODO, VJOURNAL, VFREEBUSY,
// VTIMEZONE, VALARM, VAVAILABILITY, AVAILABLE, or custom component.
//
// PHP equivalent: Sabre\VObject\Component and Sabre\VObject\Document.
type Component struct {
	Name       string
	parent     *Component
	root       *Component
	childOrder []string
	children   map[string][]Node

	cachedVCardVersion    DocumentType
	cachedVCardVersionSet bool
	limits                Limits
	clock                 func() time.Time
	uuidGen               func() string
	defaultLoc            *time.Location
}

func (*Component) nodeMarker() {}

// VCalendar wraps a root VCALENDAR Component with calendar-specific helpers.
//
// PHP equivalent: Sabre\VObject\Component\VCalendar.
type VCalendar struct {
	*Component
}

// VCard wraps a root VCARD Component with vCard-specific helpers.
//
// PHP equivalent: Sabre\VObject\Component\VCard.
type VCard struct {
	*Component
}

// NewVCalendar creates a new VCALENDAR document populated with default VERSION,
// PRODID, and CALSCALE properties unless [WithoutDefaults] is passed.
//
// PHP equivalent: new Sabre\VObject\Component\VCalendar().
func NewVCalendar(opts ...Option) *VCalendar {
	cfg, err := resolveOptions(opts)
	if err != nil {
		cfg = options{
			limits:          DefaultLimits(),
			clock:           func() time.Time { return time.Now().UTC() },
			uuidGen:         GenerateUUID,
			defaultLocation: time.UTC,
		}
	}
	c := newComponentInternal(nil, "VCALENDAR", cfg)
	c.root = c
	withDefaults := cfg.defaults == nil || *cfg.defaults
	if withDefaults {
		c.applyDefaults()
	}
	return &VCalendar{Component: c}
}

// NewVCard creates a new VCARD document populated with default VERSION (4.0),
// PRODID, and UID properties unless [WithoutDefaults] is passed.
//
// PHP equivalent: new Sabre\VObject\Component\VCard().
func NewVCard(opts ...Option) *VCard {
	cfg, err := resolveOptions(opts)
	if err != nil {
		cfg = options{
			limits:          DefaultLimits(),
			clock:           func() time.Time { return time.Now().UTC() },
			uuidGen:         GenerateUUID,
			defaultLocation: time.UTC,
		}
	}
	c := newComponentInternal(nil, "VCARD", cfg)
	c.root = c
	withDefaults := cfg.defaults == nil || *cfg.defaults
	if withDefaults {
		c.applyDefaults()
	}
	return &VCard{Component: c}
}

func newComponentInternal(root *Component, name string, cfg options) *Component {
	c := &Component{
		Name:       strings.ToUpper(name),
		root:       root,
		children:   make(map[string][]Node),
		limits:     cfg.limits,
		clock:      cfg.clock,
		uuidGen:    cfg.uuidGen,
		defaultLoc: cfg.defaultLocation,
	}
	if root != nil {
		c.limits = root.limits
		c.clock = root.clock
		c.uuidGen = root.uuidGen
		c.defaultLoc = root.defaultLoc
	}
	if c.clock == nil {
		c.clock = func() time.Time { return time.Now().UTC() }
	}
	if c.uuidGen == nil {
		c.uuidGen = GenerateUUID
	}
	if c.defaultLoc == nil {
		c.defaultLoc = time.UTC
	}
	if c.limits.MaxInputBytes == 0 {
		c.limits = DefaultLimits()
	}
	return c
}

func (c *Component) docRoot() *Component {
	if c == nil {
		return nil
	}
	if c.root != nil {
		return c.root
	}
	return c
}

func (c *Component) nowUTC() time.Time {
	r := c.docRoot()
	if r != nil && r.clock != nil {
		return r.clock().UTC()
	}
	return time.Now().UTC()
}

func (c *Component) nextUUID() string {
	r := c.docRoot()
	if r != nil && r.uuidGen != nil {
		return r.uuidGen()
	}
	return GenerateUUID()
}

func (c *Component) getDefaults() []struct{ k, v string } {
	switch c.Name {
	case "VCALENDAR":
		return []struct{ k, v string }{
			{"VERSION", "2.0"},
			{"PRODID", DefaultProdID},
			{"CALSCALE", "GREGORIAN"},
		}
	case "VCARD":
		return []struct{ k, v string }{
			{"VERSION", "4.0"},
			{"PRODID", DefaultProdID},
			{"UID", "sabre-vobject-" + c.nextUUID()},
		}
	case "VEVENT", "VTODO", "VJOURNAL":
		return []struct{ k, v string }{
			{"UID", "sabre-vobject-" + c.nextUUID()},
			{"DTSTAMP", c.nowUTC().Format("20060102T150405Z")},
		}
	default:
		return nil
	}
}

func (c *Component) applyDefaults() {
	for _, kv := range c.getDefaults() {
		if len(c.children[kv.k]) == 0 {
			c.AddProperty(kv.k, kv.v)
		}
	}
}

// DocumentType returns the iCalendar or vCard specification version of this
// document (determined from the root component).
//
// PHP equivalent: Sabre\VObject\Document::getDocumentType.
func (c *Component) DocumentType() DocumentType {
	r := c.docRoot()
	if r == nil {
		return DocumentUnknown
	}
	switch r.Name {
	case "VCALENDAR":
		return ICalendar20
	case "VCARD":
		if r.cachedVCardVersionSet {
			return r.cachedVCardVersion
		}
		ver := r.GetString("VERSION")
		switch ver {
		case "2.1":
			r.cachedVCardVersion = VCard21
		case "3.0":
			r.cachedVCardVersion = VCard30
		case "4.0":
			r.cachedVCardVersion = VCard40
		default:
			r.cachedVCardVersion = DocumentUnknown
		}
		r.cachedVCardVersionSet = true
		return r.cachedVCardVersion
	default:
		return DocumentUnknown
	}
}

// AsVCalendar returns a *VCalendar wrapper if c is a VCALENDAR component.
func (c *Component) AsVCalendar() (*VCalendar, bool) {
	if c == nil || c.Name != "VCALENDAR" {
		return nil, false
	}
	return &VCalendar{Component: c}, true
}

// AsVCard returns a *VCard wrapper if c is a VCARD component.
func (c *Component) AsVCard() (*VCard, bool) {
	if c == nil || c.Name != "VCARD" {
		return nil, false
	}
	return &VCard{Component: c}, true
}

// Parent returns the enclosing component, or nil for the document root.
func (c *Component) Parent() *Component {
	if c == nil {
		return nil
	}
	return c.parent
}

// Root returns the document root component.
func (c *Component) Root() *Component {
	return c.docRoot()
}

// CreateComponent creates a child component bound to this document's root without
// attaching it to c.
//
// PHP equivalent: Sabre\VObject\Document::createComponent.
func (c *Component) CreateComponent(name string, withDefaults bool) *Component {
	r := c.docRoot()
	comp := newComponentInternal(r, name, options{
		limits:          r.limits,
		clock:           r.clock,
		uuidGen:         r.uuidGen,
		defaultLocation: r.defaultLoc,
	})
	if withDefaults {
		comp.applyDefaults()
	}
	return comp
}

// AddComponent creates a sub-component (with default properties unless
// WithoutDefaults is given), attaches it to c, and returns it.
func (c *Component) AddComponent(name string, opts ...Option) *Component {
	cfg, _ := resolveOptions(opts)
	withDefaults := cfg.defaults == nil || *cfg.defaults
	comp := c.CreateComponent(name, withDefaults)
	c.Add(comp)
	return comp
}

// Add attaches a *Component or *Property child to c.
//
// PHP equivalent: Sabre\VObject\Component::add.
func (c *Component) Add(node Node) {
	if c == nil || node == nil {
		return
	}
	var key string
	switch n := node.(type) {
	case *Component:
		n.parent = c
		n.setRootRecursive(c.docRoot())
		key = n.Name
	case *VCalendar:
		if n == nil || n.Component == nil {
			return
		}
		n.Component.parent = c
		n.Component.setRootRecursive(c.docRoot())
		key = n.Component.Name
		node = n.Component
	case *VCard:
		if n == nil || n.Component == nil {
			return
		}
		n.Component.parent = c
		n.Component.setRootRecursive(c.docRoot())
		key = n.Component.Name
		node = n.Component
	case *Property:
		n.parent = c
		n.root = c.docRoot()
		for _, p := range n.params {
			p.root = n.root
		}
		key = n.Name
	default:
		return
	}
	if _, exists := c.children[key]; !exists {
		c.childOrder = append(c.childOrder, key)
	}
	c.children[key] = append(c.children[key], node)
	if c.Name == "VCARD" && key == "VERSION" {
		c.cachedVCardVersion = 0
		c.cachedVCardVersionSet = false
	}
}

func (c *Component) setRootRecursive(root *Component) {
	c.root = root
	for _, k := range c.childOrder {
		for _, child := range c.children[k] {
			switch ch := child.(type) {
			case *Component:
				ch.setRootRecursive(root)
			case *Property:
				ch.root = root
				for _, p := range ch.params {
					p.root = root
				}
			}
		}
	}
}

// AddProperty creates a property on c and returns it.
//
// PHP equivalent: $component->add($name, $value, $parameters).
func (c *Component) AddProperty(name, value string, params ...map[string][]string) *Property {
	var pm map[string][]string
	if len(params) > 0 {
		pm = params[0]
	}
	p := c.CreateProperty(name, value, pm, "")
	c.Add(p)
	return p
}

// SetProperty removes all existing children with name and adds a single new property.
//
// PHP equivalent: $component->$name = $value.
func (c *Component) SetProperty(name, value string, params ...map[string][]string) *Property {
	c.Remove(name)
	return c.AddProperty(name, value, params...)
}

// Remove deletes all children matching name (supporting "GROUP.NAME", "GROUP.",
// ".NAME", and plain "NAME").
//
// PHP equivalent: Sabre\VObject\Component::remove(string).
func (c *Component) Remove(name string) {
	if c == nil {
		return
	}
	upper := strings.ToUpper(name)
	if !strings.Contains(upper, ".") {
		delete(c.children, upper)
		for i, k := range c.childOrder {
			if k == upper {
				c.childOrder = append(c.childOrder[:i], c.childOrder[i+1:]...)
				break
			}
		}
		if c.Name == "VCARD" && upper == "VERSION" {
			c.cachedVCardVersion = 0
			c.cachedVCardVersionSet = false
		}
		return
	}
	matches := c.Select(name)
	for _, m := range matches {
		c.RemoveNode(m)
	}
}

// RemoveNode removes a specific child node by pointer identity.
//
// PHP equivalent: Sabre\VObject\Component::remove(Node).
func (c *Component) RemoveNode(target Node) bool {
	if c == nil || target == nil {
		return false
	}
	var key string
	switch n := target.(type) {
	case *Component:
		key = n.Name
	case *Property:
		key = n.Name
	default:
		return false
	}
	list := c.children[key]
	for i, item := range list {
		if item == target {
			list = append(list[:i], list[i+1:]...)
			if len(list) == 0 {
				delete(c.children, key)
				for j, k := range c.childOrder {
					if k == key {
						c.childOrder = append(c.childOrder[:j], c.childOrder[j+1:]...)
						break
					}
				}
			} else {
				c.children[key] = list
			}
			if c.Name == "VCARD" && key == "VERSION" {
				c.cachedVCardVersion = 0
				c.cachedVCardVersionSet = false
			}
			return true
		}
	}
	return false
}

// Select returns all direct children matching name (case-insensitive).
// Supports group selectors: "ITEM1.EMAIL", "ITEM1." (all properties in group
// ITEM1), and ".EMAIL" (only ungrouped EMAIL properties).
//
// PHP equivalent: Sabre\VObject\Component::select.
func (c *Component) Select(name string) []Node {
	if c == nil {
		return nil
	}
	upper := strings.ToUpper(name)
	hasGroup := false
	group := ""
	propName := upper
	if idx := strings.IndexByte(upper, '.'); idx >= 0 {
		hasGroup = true
		group = upper[:idx]
		propName = upper[idx+1:]
	}

	if propName != "" {
		list := c.children[propName]
		if !hasGroup {
			out := make([]Node, len(list))
			copy(out, list)
			return out
		}
		var out []Node
		for _, item := range list {
			prop, ok := item.(*Property)
			if !ok {
				continue
			}
			if strings.ToUpper(prop.Group) == group {
				out = append(out, prop)
			}
		}
		return out
	}

	// Group-only search (e.g. "ITEM1.")
	var out []Node
	for _, k := range c.childOrder {
		for _, item := range c.children[k] {
			prop, ok := item.(*Property)
			if !ok {
				continue
			}
			if strings.ToUpper(prop.Group) == group {
				out = append(out, prop)
			}
		}
	}
	return out
}

// SelectProperties returns all direct *Property children matching name.
func (c *Component) SelectProperties(name string) []*Property {
	nodes := c.Select(name)
	var out []*Property
	for _, n := range nodes {
		if p, ok := n.(*Property); ok {
			out = append(out, p)
		}
	}
	return out
}

// SelectComponents returns all direct *Component children matching name.
func (c *Component) SelectComponents(name string) []*Component {
	nodes := c.Select(name)
	var out []*Component
	for _, n := range nodes {
		if comp, ok := n.(*Component); ok {
			out = append(out, comp)
		}
	}
	return out
}

// Get returns the first matching child node, or nil.
func (c *Component) Get(name string) Node {
	if c == nil || name == "" {
		return nil
	}
	upper := strings.ToUpper(name)
	if idx := strings.IndexByte(upper, '.'); idx < 0 {
		list := c.children[upper]
		if len(list) == 0 {
			return nil
		}
		return list[0]
	}
	matches := c.Select(name)
	if len(matches) == 0 {
		return nil
	}
	return matches[0]
}

// GetProperty returns the first matching *Property child, or nil.
func (c *Component) GetProperty(name string) *Property {
	if c == nil || name == "" {
		return nil
	}
	upper := strings.ToUpper(name)
	if idx := strings.IndexByte(upper, '.'); idx < 0 {
		for _, n := range c.children[upper] {
			if p, ok := n.(*Property); ok {
				return p
			}
		}
		return nil
	}
	for _, n := range c.Select(name) {
		if p, ok := n.(*Property); ok {
			return p
		}
	}
	return nil
}

// GetComponent returns the first matching *Component child, or nil.
func (c *Component) GetComponent(name string) *Component {
	if c == nil || name == "" {
		return nil
	}
	upper := strings.ToUpper(name)
	if idx := strings.IndexByte(upper, '.'); idx < 0 {
		for _, n := range c.children[upper] {
			if comp, ok := n.(*Component); ok {
				return comp
			}
		}
		return nil
	}
	for _, n := range c.Select(name) {
		if comp, ok := n.(*Component); ok {
			return comp
		}
	}
	return nil
}

// GetString returns the Value() of the first matching property, or "".
func (c *Component) GetString(name string) string {
	p := c.GetProperty(name)
	if p == nil {
		return ""
	}
	return p.Value()
}

// Has reports whether at least one child matches name.
func (c *Component) Has(name string) bool {
	return len(c.Select(name)) > 0
}

// Children returns all direct children flattened in insertion order of their names.
//
// PHP equivalent: Sabre\VObject\Component::children.
func (c *Component) Children() []Node {
	if c == nil {
		return nil
	}
	var out []Node
	for _, k := range c.childOrder {
		out = append(out, c.children[k]...)
	}
	return out
}

// Components returns all direct sub-components.
//
// PHP equivalent: Sabre\VObject\Component::getComponents.
func (c *Component) Components() []*Component {
	if c == nil {
		return nil
	}
	var out []*Component
	for _, k := range c.childOrder {
		for _, n := range c.children[k] {
			if comp, ok := n.(*Component); ok {
				out = append(out, comp)
			}
		}
	}
	return out
}

// Properties returns all direct properties.
func (c *Component) Properties() []*Property {
	if c == nil {
		return nil
	}
	var out []*Property
	for _, k := range c.childOrder {
		for _, n := range c.children[k] {
			if p, ok := n.(*Property); ok {
				out = append(out, p)
			}
		}
	}
	return out
}

// Clone returns a deep copy of c and all descendants.
func (c *Component) Clone() *Component {
	if c == nil {
		return nil
	}
	return c.cloneWithRoot(nil)
}

func (c *Component) cloneWithRoot(newRoot *Component) *Component {
	cp := &Component{
		Name:               c.Name,
		children:           make(map[string][]Node, len(c.children)),
		cachedVCardVersion: c.cachedVCardVersion,
		limits:             c.limits,
		clock:              c.clock,
		uuidGen:            c.uuidGen,
		defaultLoc:         c.defaultLoc,
	}
	if newRoot == nil {
		cp.root = cp
	} else {
		cp.root = newRoot
	}
	cp.childOrder = append([]string(nil), c.childOrder...)
	for _, k := range c.childOrder {
		orig := c.children[k]
		clonedList := make([]Node, 0, len(orig))
		for _, item := range orig {
			switch ch := item.(type) {
			case *Component:
				sub := ch.cloneWithRoot(cp.root)
				sub.parent = cp
				clonedList = append(clonedList, sub)
			case *Property:
				sub := ch.Clone()
				sub.parent = cp
				sub.root = cp.root
				for _, p := range sub.params {
					p.root = cp.root
				}
				clonedList = append(clonedList, sub)
			}
		}
		cp.children[k] = clonedList
	}
	return cp
}

// --- VCalendar-specific helpers ---

// GetBaseComponents returns all direct sub-components excluding VTIMEZONE and
// any component carrying a RECURRENCE-ID property. If componentName is non-empty,
// only components with that name are returned.
//
// PHP equivalent: Sabre\VObject\Component\VCalendar::getBaseComponents.
func (cal *VCalendar) GetBaseComponents(componentName string) []*Component {
	if cal == nil || cal.Component == nil {
		return nil
	}
	isBase := func(comp *Component) bool {
		if comp.Name == "VTIMEZONE" {
			return false
		}
		if comp.Has("RECURRENCE-ID") {
			return false
		}
		return true
	}
	var out []*Component
	if componentName != "" {
		for _, comp := range cal.SelectComponents(componentName) {
			if isBase(comp) {
				out = append(out, comp)
			}
		}
		return out
	}
	for _, comp := range cal.Components() {
		if isBase(comp) {
			out = append(out, comp)
		}
	}
	return out
}

// GetBaseComponent returns the first base component (optionally filtered by
// componentName), or nil if none exists.
//
// PHP equivalent: Sabre\VObject\Component\VCalendar::getBaseComponent.
func (cal *VCalendar) GetBaseComponent(componentName string) *Component {
	list := cal.GetBaseComponents(componentName)
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// GetByUID returns all direct sub-components whose first UID property equals uid.
//
// PHP equivalent: Sabre\VObject\Component\VCalendar::getByUID.
func (cal *VCalendar) GetByUID(uid string) []*Component {
	if cal == nil || cal.Component == nil {
		return nil
	}
	var out []*Component
	for _, comp := range cal.Components() {
		uidProps := comp.SelectProperties("UID")
		if len(uidProps) > 0 && uidProps[0].Value() == uid {
			out = append(out, comp)
		}
	}
	return out
}

// --- VCard-specific helpers ---

// Preferred returns the preferred property matching propertyName based on
// TYPE=PREF (vCard 2.1/3.0, priority 1) or PREF=1..100 (vCard 4.0). If none
// specifies a preference, the first matching property is returned.
//
// PHP equivalent: Sabre\VObject\Component\VCard::preferred.
func (card *VCard) Preferred(propertyName string) *Property {
	if card == nil || card.Component == nil {
		return nil
	}
	var preferred *Property
	lastPref := 101
	for _, field := range card.SelectProperties(propertyName) {
		pref := 101
		if tp := field.Param("TYPE"); tp != nil && tp.Has("PREF") {
			pref = 1
		} else if pp := field.Param("PREF"); pp != nil {
			var n int
			if _, err := fmt.Sscanf(pp.Value(), "%d", &n); err == nil {
				pref = n
			}
		}
		if pref < lastPref || preferred == nil {
			preferred = field
			lastPref = pref
		}
	}
	return preferred
}

// GetByType returns the first property matching propertyName whose TYPE
// parameter contains typ (case-insensitive), or nil.
//
// PHP equivalent: Sabre\VObject\Component\VCard::getByType.
func (card *VCard) GetByType(propertyName, typ string) *Property {
	if card == nil || card.Component == nil {
		return nil
	}
	for _, field := range card.SelectProperties(propertyName) {
		if tp := field.Param("TYPE"); tp != nil && tp.Has(typ) {
			return field
		}
	}
	return nil
}

// GetByTypes returns the first property matching propertyName whose TYPE
// parameter values equal types as a case-insensitive set, or nil.
//
// PHP equivalent: Sabre\VObject\Component\VCard::getByTypes.
func (card *VCard) GetByTypes(propertyName string, types []string) *Property {
	if card == nil || card.Component == nil {
		return nil
	}
	want := make(map[string]struct{}, len(types))
	for _, t := range types {
		want[strings.ToLower(t)] = struct{}{}
	}
	for _, field := range card.SelectProperties(propertyName) {
		tp := field.Param("TYPE")
		if tp == nil {
			continue
		}
		got := make(map[string]struct{})
		for _, p := range tp.Parts() {
			got[strings.ToLower(p)] = struct{}{}
		}
		if len(got) != len(want) {
			continue
		}
		match := true
		for k := range want {
			if _, ok := got[k]; !ok {
				match = false
				break
			}
		}
		if match {
			return field
		}
	}
	return nil
}

// TimeZone resolves the VTIMEZONE component's TZID to a *time.Location.
//
// PHP equivalent: Sabre\VObject\Component\VTimeZone::getTimeZone.
func (c *Component) TimeZone() *time.Location {
	if c == nil {
		return time.UTC
	}
	loc, err := GetTimeZone(c.GetString("TZID"), c.docRoot(), false)
	if err != nil || loc == nil {
		return time.UTC
	}
	return loc
}
