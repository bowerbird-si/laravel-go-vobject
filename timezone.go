// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reGMTOffset     = regexp.MustCompile(`^GMT([+\-])([0-9]{2})([0-9]{2})$`)
	reColonOffset   = regexp.MustCompile(`^([+\-])([0-9]{2}):([0-9]{2})$`)
	reMSPrefixColon = regexp.MustCompile(`^\((?:UTC|GMT)[+\-]\d{2}:\d{2}\) (.*)$`)
	reMSPrefixDot   = regexp.MustCompile(`^\((?:UTC|GMT)[+\-]\d{2}\.\d{2}\) (.*)$`)
)

// GetTimeZone resolves an iCalendar TZID string to a *time.Location using
// sabre/vobject's exact lookup chain:
//  1. Standard IANA identifiers, GMT±HHMM fixed offsets, and PHP BC timezone names.
//  2. Merged Windows (CLDR), Lotus/Domino, Exchange, and PHP-workaround maps
//     (including Microsoft "(UTC±HH:MM) ..." and "(GMT±HH.MM) ..." prefixes).
//  3. Matching VTIMEZONE components in cal via X-LIC-LOCATION (stripping
//     "SystemV/") and X-MICROSOFT-CDO-TZID (with Sarajevo special case for ID 2).
//
// When failIfUncertain is false and no timezone can be resolved, UTC (or the
// calendar's configured default location) is returned. When failIfUncertain is
// true, ErrInvalidArgument is returned instead.
//
// PHP equivalent: Sabre\VObject\TimeZoneUtil::getTimeZone.
func GetTimeZone(tzid string, cal *Component, failIfUncertain bool) (*time.Location, error) {
	fallback := time.UTC
	if cal != nil && cal.defaultLoc != nil {
		fallback = cal.defaultLoc
	}
	return resolveTimeZone(tzid, cal, failIfUncertain, fallback, 0)
}

func resolveTimeZone(tzid string, cal *Component, failIfUncertain bool, fallback *time.Location, depth int) (*time.Location, error) {
	if depth > 4 {
		if failIfUncertain {
			return nil, fmt.Errorf("%w: We were unable to determine the correct timezone for tzid: %s", ErrInvalidArgument, tzid)
		}
		return fallback, nil
	}

	// 1. Direct timezone identifier finder (skip empty or leading '(').
	if tzid != "" && tzid[0] != '(' {
		if loc := findFromTimezoneIdentifier(tzid); loc != nil {
			return loc, nil
		}
	}

	// 2. Timezone map finder (windows, lotus, exchange, php-workaround).
	if loc := findFromTimezoneMap(tzid); loc != nil {
		return loc, nil
	}

	// 3. VTIMEZONE guessers when a VCALENDAR is supplied.
	if cal != nil {
		for _, vt := range cal.SelectComponents("VTIMEZONE") {
			if vt.GetString("TZID") != tzid {
				continue
			}
			// GuessFromLicEntry
			if licProp := vt.GetProperty("X-LIC-LOCATION"); licProp != nil {
				lic := licProp.Value()
				lic = strings.TrimPrefix(lic, "SystemV/")
				// In sabre/vobject, GuessFromLicEntry calls getTimeZone($lic, null, $failIfUncertain).
				// When failIfUncertain is false, that call always returns a timezone (falling back to default).
				loc, err := resolveTimeZone(lic, nil, failIfUncertain, fallback, depth+1)
				if err == nil && loc != nil {
					return loc, nil
				}
			}
			// GuessFromMsTzId
			if cdoProp := vt.GetProperty("X-MICROSOFT-CDO-TZID"); cdoProp != nil {
				if cdoID, err := strconv.Atoi(strings.TrimSpace(cdoProp.Value())); err == nil {
					if cdoID == 2 && strings.Contains(tzid, "Sarajevo") {
						if loc := loadSafeLocation("Europe/Sarajevo"); loc != nil {
							return loc, nil
						}
					}
					if mapped, ok := msExchangeCDOTimezones[cdoID]; ok {
						if loc := loadSafeLocation(mapped); loc != nil {
							return loc, nil
						}
					}
				}
			}
		}
	}

	if failIfUncertain {
		return nil, fmt.Errorf("%w: We were unable to determine the correct timezone for tzid: %s", ErrInvalidArgument, tzid)
	}
	return fallback, nil
}

func findFromTimezoneIdentifier(tzid string) *time.Location {
	if m := reGMTOffset.FindStringSubmatch(tzid); m != nil {
		hours, _ := strconv.Atoi(m[2])
		mins, _ := strconv.Atoi(m[3])
		if hours <= 23 && mins <= 59 {
			offset := hours*3600 + mins*60
			if m[1] == "-" {
				offset = -offset
			}
			// Match PHP's DateTimeZone("GMT+0200")->getName() == "+02:00".
			zoneName := fmt.Sprintf("%s%s:%s", m[1], m[2], m[3])
			return time.FixedZone(zoneName, offset)
		}
		return nil
	}
	if m := reColonOffset.FindStringSubmatch(tzid); m != nil {
		hours, _ := strconv.Atoi(m[2])
		mins, _ := strconv.Atoi(m[3])
		if hours <= 23 && mins <= 59 {
			offset := hours*3600 + mins*60
			if m[1] == "-" {
				offset = -offset
			}
			return time.FixedZone(tzid, offset)
		}
		return nil
	}
	if _, isWorkaround := phpWorkaroundTimezones[tzid]; isWorkaround {
		return nil
	}
	if loc := loadSafeLocation(tzid); loc != nil {
		return loc
	}
	if _, ok := phpBCTimezones[tzid]; ok {
		if loc := loadSafeLocation(tzid); loc != nil {
			return loc
		}
	}
	return nil
}

func findFromTimezoneMap(tzid string) *time.Location {
	if mapped, ok := timezoneMap[tzid]; ok {
		if loc := loadSafeLocation(mapped); loc != nil {
			return loc
		}
	}
	if m := reMSPrefixColon.FindStringSubmatch(tzid); m != nil {
		if mapped, ok := timezoneMap[m[1]]; ok {
			if loc := loadSafeLocation(mapped); loc != nil {
				return loc
			}
		}
	}
	if m := reMSPrefixDot.FindStringSubmatch(tzid); m != nil {
		if mapped, ok := timezoneMap[m[1]]; ok {
			if loc := loadSafeLocation(mapped); loc != nil {
				return loc
			}
		}
	}
	return nil
}

// loadSafeLocation validates that name is a safe IANA timezone identifier
// (rejecting host-local aliases such as "Local", "localtime", and "posixrules",
// empty strings, path traversal, and non-IANA bytes) before delegating to
// time.LoadLocation.
func loadSafeLocation(name string) *time.Location {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
		return nil
	}
	if strings.EqualFold(name, "local") || strings.EqualFold(name, "localtime") || strings.EqualFold(name, "posixrules") {
		return nil
	}
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "posix/") || strings.HasPrefix(lower, "right/") {
		return nil
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '/' || c == '_' || c == '-' || c == '+'
		if !ok {
			return nil
		}
	}
	if name == "UTC" || name == "Z" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	return loc
}

func isUTCLocation(loc *time.Location) bool {
	if loc == nil {
		return true
	}
	switch loc.String() {
	case "UTC", "GMT", "Z", "+00:00", "Etc/UTC", "Etc/GMT":
		return true
	}
	return false
}
