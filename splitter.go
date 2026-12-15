// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// ICalendarSplitter splits a single VCALENDAR containing multiple events/todos
// into individual VCALENDAR documents grouped by UID, preserving all VTIMEZONE
// components on every yielded calendar.
//
// PHP equivalent: Sabre\VObject\Splitter\ICalendar.
type ICalendarSplitter struct {
	vtimezonesOrder []string
	vtimezones      map[string]*Component
	objectOrder     []string
	objects         map[string]*VCalendar
	index           int
	cfg             options
}

// NewICalendarSplitter parses r as a VCALENDAR and groups its sub-components by UID.
//
// PHP equivalent: new Sabre\VObject\Splitter\ICalendar($input, $options).
func NewICalendarSplitter(r io.Reader, opts ...Option) (*ICalendarSplitter, error) {
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	doc, err := Read(r, opts...)
	if err != nil {
		return nil, err
	}
	cal, ok := doc.AsVCalendar()
	if !ok {
		return nil, fmt.Errorf("%w: Supplied input could not be parsed as VCALENDAR.", ErrParse)
	}

	s := &ICalendarSplitter{
		vtimezones: make(map[string]*Component),
		objects:    make(map[string]*VCalendar),
		cfg:        cfg,
	}

	for _, comp := range cal.Components() {
		if comp.Name == "VTIMEZONE" {
			tzid := comp.GetString("TZID")
			if _, exists := s.vtimezones[tzid]; !exists {
				s.vtimezonesOrder = append(s.vtimezonesOrder, tzid)
			}
			s.vtimezones[tzid] = comp
			continue
		}
		cloned := comp.Clone()
		uid := cloned.GetString("UID")
		if uid == "" {
			uid = cal.nextUUID() + "-vobjectimport"
			cloned.SetProperty("UID", uid)
		}
		if _, exists := s.objects[uid]; !exists {
			s.objectOrder = append(s.objectOrder, uid)
			s.objects[uid] = NewVCalendar(
				WithLimits(cfg.limits),
				WithClock(cfg.clock),
				WithUUIDGenerator(cfg.uuidGen),
				WithDefaultLocation(cfg.defaultLocation),
			)
		}
		s.objects[uid].Add(cloned)
	}
	return s, nil
}

// NewICalendarSplitterString is a convenience wrapper over NewICalendarSplitter.
func NewICalendarSplitterString(input string, opts ...Option) (*ICalendarSplitter, error) {
	return NewICalendarSplitter(strings.NewReader(input), opts...)
}

// Next returns the next grouped *VCalendar, or nil when exhausted.
//
// PHP equivalent: Sabre\VObject\Splitter\ICalendar::getNext.
func (s *ICalendarSplitter) Next() *VCalendar {
	if s == nil || s.index >= len(s.objectOrder) {
		return nil
	}
	uid := s.objectOrder[s.index]
	s.index++
	obj := s.objects[uid]
	obj.SetProperty("VERSION", "2.0")
	obj.SetProperty("PRODID", DefaultProdID)
	obj.SetProperty("CALSCALE", "GREGORIAN")
	for _, tzid := range s.vtimezonesOrder {
		obj.Add(s.vtimezones[tzid].Clone())
	}
	return obj
}

// VCardSplitter streams individual VCARD documents from an input stream
// containing one or more concatenated vCards.
//
// PHP equivalent: Sabre\VObject\Splitter\VCard.
type VCardSplitter struct {
	parser *MimeDirParser
}

// NewVCardSplitter creates a streaming VCardSplitter reading from r.
//
// PHP equivalent: new Sabre\VObject\Splitter\VCard($input, $options).
func NewVCardSplitter(r io.Reader, opts ...Option) (*VCardSplitter, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: No input provided to parse", ErrParse)
	}
	p, err := NewMimeDirParser(r, opts...)
	if err != nil {
		return nil, err
	}
	return &VCardSplitter{parser: p}, nil
}

// NewVCardSplitterString is a convenience wrapper over NewVCardSplitter.
func NewVCardSplitterString(input string, opts ...Option) (*VCardSplitter, error) {
	return NewVCardSplitter(strings.NewReader(input), opts...)
}

// Next parses and returns the next *VCard from the stream, returning (nil, nil)
// at clean end-of-stream.
//
// PHP equivalent: Sabre\VObject\Splitter\VCard::getNext.
func (s *VCardSplitter) Next() (*VCard, error) {
	if s == nil || s.parser == nil {
		return nil, nil
	}
	doc, err := s.parser.Parse()
	if err != nil {
		if errors.Is(err, ErrEOF) {
			return nil, nil
		}
		return nil, err
	}
	card, ok := doc.AsVCard()
	if !ok {
		return nil, fmt.Errorf("%w: The supplied input contained non-VCARD data.", ErrParse)
	}
	return card, nil
}
