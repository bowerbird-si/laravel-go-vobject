# Migrating from PHP

Side-by-side mapping from `sabre/vobject` 5.0.0 PHP APIs to `laravel-go-vobject` in Go, plus every deliberate difference and migration note.

## API mapping

| PHP (`sabre/vobject` 5.0.0) | Go (`laravel-go-vobject`) |
| --- | --- |
| `Reader::read($data, $opts, $charset)` | `vobject.Read(r, opts...)` / `vobject.ReadString(s, opts...)` |
| `Reader::readJson($data)` | `vobject.ReadJSON(r, opts...)` / `vobject.ReadJSONString(s, opts...)` |
| `Reader::readXML($data)` | `vobject.ReadXML(r, opts...)` / `vobject.ReadXMLString(s, opts...)` |
| `Writer::write($doc)` | `vobject.Write(doc)` / `doc.Serialize()` |
| `Writer::writeJson($doc)` | `vobject.WriteJSON(doc)` |
| `Writer::writeXml($doc)` | `vobject.WriteXML(doc)` |
| `new VCalendar()` / `new VCard()` | `vobject.NewVCalendar(opts...)` / `vobject.NewVCard(opts...)` |
| `$comp->select('ITEM1.EMAIL')` | `comp.Select("ITEM1.EMAIL")` / `comp.SelectProperties(...)` |
| `$comp->add('VEVENT', ...)` | `comp.AddComponent("VEVENT")` / `comp.AddProperty(name, val, params)` |
| `$comp->remove($name)` | `comp.Remove(name)` / `comp.RemoveNode(node)` |
| `$doc->validate(Node::REPAIR)` | `doc.Validate(vobject.ValidateRepair)` |
| `$vcard->convert(Document::VCARD40)` | `card.Convert(vobject.VCard40)` |
| `$vcard->preferred('EMAIL')` | `card.Preferred("EMAIL")` |
| `$vcard->getByType('TEL', 'HOME')` | `card.GetByType("TEL", "HOME")` |
| `$vcard->getByTypes('TEL', ['HOME', 'CELL'])` | `card.GetByTypes("TEL", []string{"HOME", "CELL"})` |
| `DateTimeParser::parseDateTime($s, $tz)` | `vobject.ParseDateTime(s, loc)` |
| `DateTimeParser::parseDuration($s)` | `vobject.ParseDuration(s)` |
| `TimeZoneUtil::getTimeZone($tzid, $cal, $fail)` | `vobject.GetTimeZone(tzid, cal, failIfUncertain)` |
| `new RRuleIterator($rrule, $start)` | `vobject.NewRRuleIterator(rrule, start, opts...)` |
| `new RDateIterator($rdates, $start)` | `vobject.NewRDateIterator(rdates, start)` |
| `new EventIterator($cal, $uid, $tz)` | `vobject.NewEventIterator(cal, uid, loc, opts...)` |
| `$cal->expand($start, $end, $tz)` | `cal.Expand(start, end, loc, opts...)` |
| `new FreeBusyGenerator($s, $e, $objs, $tz)` | `vobject.NewFreeBusyGenerator(s, e, loc, opts...)` |
| `new BirthdayCalendarGenerator($cards)` | `vobject.NewBirthdayCalendarGenerator(cards, opts...)` |
| `new Splitter\ICalendar($in)` | `vobject.NewICalendarSplitter(r, opts...)` |
| `new Splitter\VCard($in)` | `vobject.NewVCardSplitter(r, opts...)` |
| `new ITip\Broker()` | `vobject.NewITipBroker(opts...)` |
| `StringUtil::isUTF8` / `convertToUTF8` | `vobject.IsUTF8` / `vobject.ConvertToUTF8` |
| `UUIDUtil::getUUID` / `validateUUID` | `vobject.GenerateUUID` / `vobject.ValidateUUID` |

## Before and after example

PHP (`sabre/vobject`):

```php
$vcal = Sabre\VObject\Reader::read($ics);
$warnings = $vcal->validate(Sabre\VObject\Node::REPAIR);
$expanded = $vcal->expand(
    new DateTimeImmutable('2026-01-01', new DateTimeZone('UTC')),
    new DateTimeImmutable('2026-02-01', new DateTimeZone('UTC')),
    new DateTimeZone('UTC')
);
echo $expanded->serialize();
```

Go (`laravel-go-vobject`):

```go
cal, err := vobject.ReadVCalendar(strings.NewReader(ics))
if err != nil {
	return err
}
warnings := cal.Validate(vobject.ValidateRepair)
_ = warnings
expanded, err := cal.Expand(
	time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
	time.UTC,
)
if err != nil {
	return err
}
fmt.Print(expanded.Serialize())
```

## Deliberate differences from PHP

- **No CLI binary (`cli.vobject`):** This module ships Go library packages (`vobject` and `laravelvobject`) rather than a `vobject` CLI executable. All underlying validate, repair, convert, and format operations are exposed through the library API.
- **No PHPUnit trait (`testing.phpunit_assertions`):** `PHPUnitAssertions::assertVObjectEqualsVObject` is PHPUnit-specific; Go tests compare serialized output or parsed structures using standard `testing` assertions.
- **Explicit typed methods instead of PHP magic access (`node.php_magic_access`):** `__get`/`__set`/`__isset`/`__unset`, `ArrayAccess`, `ElementList`, and manual cycle-breaking (`Node::destroy()`) are replaced by explicit methods (`Get`, `GetProperty`, `GetComponent`, `Select`, `SetProperty`, `Remove`, `Param`, `SetParam`) and Go's garbage collector.
- **Per-call `Limits` instead of mutable global `Settings` (`settings.global_state`):** Static globals (`Settings::$minDate`, `$maxDate`, `$maxRecurrences`, and global `TimeZoneUtil` registration) are replaced by explicit `Option` values (`WithLimits`, `WithDefaultLocation`, `WithClock`) so concurrent goroutines stay isolated.

## Migration traps

- **Errors instead of exceptions:** Every parser, converter, and iterator returns a Go `error` that matches sentinel errors via `errors.Is` (`ErrParse`, `ErrEOF`, `ErrInvalidData`, `ErrLimitExceeded`, `ErrMaxInstancesExceeded`, `ErrNoInstances`).
- **Default resource bounds:** Unlike PHP where unbounded inputs can exhaust memory or hang on pathological `RRULE`s, Go enforces `DefaultLimits()` by default. Raise specific fields via `WithLimits(...)` only when processing trusted large calendars.
- **XML directives rejected:** `ReadXML` rejects `<!DOCTYPE` and `<!ENTITY` declarations to block XXE and entity-expansion attacks.
