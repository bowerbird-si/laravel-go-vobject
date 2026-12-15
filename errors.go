// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"errors"
	"fmt"
)

var (
	// ErrParse reports a syntax or framing failure in MIME Dir, jCal/jCard, or
	// xCal/xCard input.
	//
	// PHP equivalent: Sabre\VObject\ParseException.
	ErrParse = errors.New("vobject: parse error")

	// ErrEOF reports reaching the end of input before a complete document or
	// component could be parsed.
	//
	// PHP equivalent: Sabre\VObject\EofException.
	ErrEOF = fmt.Errorf("%w: end of input", ErrParse)

	// ErrInvalidData reports semantically invalid date, duration, recurrence, or
	// property data.
	//
	// PHP equivalent: Sabre\VObject\InvalidDataException.
	ErrInvalidData = errors.New("vobject: invalid data")

	// ErrInvalidArgument reports an invalid caller argument or unsupported option.
	//
	// PHP equivalent: \InvalidArgumentException.
	ErrInvalidArgument = errors.New("vobject: invalid argument")

	// ErrLimitExceeded reports that untrusted input exceeded a configured safety
	// bound (input size, line length, nesting depth, component/property count, or
	// recurrence scan steps).
	ErrLimitExceeded = errors.New("vobject: resource limit exceeded")

	// ErrMaxInstancesExceeded reports that recurrence expansion exceeded
	// Limits.MaxRecurrences.
	//
	// PHP equivalent: Sabre\VObject\Recur\MaxInstancesExceededException.
	ErrMaxInstancesExceeded = fmt.Errorf("%w: maximum recurrence instances exceeded", ErrLimitExceeded)

	// ErrNoInstances reports that a recurring event produces zero occurrences
	// (for example when every occurrence is excluded by EXDATE).
	//
	// PHP equivalent: Sabre\VObject\Recur\NoInstancesException.
	ErrNoInstances = errors.New("vobject: recurrence has no instances")

	// ErrUnsupportedCharset reports an unsupported CHARSET parameter or parser
	// charset configuration.
	ErrUnsupportedCharset = fmt.Errorf("%w: unsupported charset", ErrParse)

	// ErrUnsupportedXML reports an XML root element or namespace outside xCal
	// and xCard.
	ErrUnsupportedXML = fmt.Errorf("%w: unsupported XML standard", ErrParse)

	// ErrITip reports an iTIP scheduling processing error.
	//
	// PHP equivalent: Sabre\VObject\ITip\ITipException.
	ErrITip = errors.New("vobject: iTIP error")

	// ErrSameOrganizer reports that components in a calendar disagree on their
	// ORGANIZER property during iTIP processing.
	//
	// PHP equivalent: Sabre\VObject\ITip\SameOrganizerForAllComponentsException.
	ErrSameOrganizer = fmt.Errorf("%w: components must share the same organizer", ErrITip)
)
