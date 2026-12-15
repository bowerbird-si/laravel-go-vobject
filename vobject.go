// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import "time"

// Version is the upstream sabre/vobject version whose behaviour and default
// PRODID string this package matches.
//
// PHP equivalent: Sabre\VObject\Version::VERSION.
const Version = "5.0.0"

// DefaultProdID is the default PRODID value written to generated VCALENDAR and
// VCARD documents.
const DefaultProdID = "-//Sabre//Sabre VObject " + Version + "//EN"

// DefaultMinDate returns the immutable default lower bound (1900-01-01T00:00:00Z)
// used by FreeBusyGenerator when no explicit start date is supplied.
//
// PHP equivalent: Sabre\VObject\Settings::$minDate.
func DefaultMinDate() time.Time {
	return time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
}

// DefaultMaxDate returns the immutable default upper bound (2100-01-01T00:00:00Z)
// used by FreeBusyGenerator when no explicit end date is supplied.
//
// PHP equivalent: Sabre\VObject\Settings::$maxDate.
func DefaultMaxDate() time.Time {
	return time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
}

// DateUpperLimit is the hard upper timestamp bound (9999-12-31 23:59:59 UTC)
// used by recurrence expansion to prevent unbounded future iteration.
//
// PHP equivalent: Sabre\VObject\Recur\RRuleIterator::dateUpperLimit.
const DateUpperLimit int64 = 253402300799
