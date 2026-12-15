# Formats, validation, and conversion

Parse and serialize MIME Dir (`.ics`/`.vcf`), jCal/jCard JSON, and xCal/xCard XML documents, validate and repair malformed properties, and convert between vCard versions.

## MIME Dir parsing and serialization

`Read`, `ReadString`, `ReadBytes`, `ReadVCalendar`, and `ReadVCard` parse RFC 5545 iCalendar 2.0 and RFC 6350 / RFC 2426 / vCard 2.1 documents.

- Line endings `\r\n`, `\n`, and `\r` are accepted; folded lines starting with space or tab are unfolded.
- Leading UTF-8 BOM bytes (`EF BB BF`) are stripped automatically.
- Parameter values unescape RFC 6868 caret sequences (`^^`, `^n`, `^'`).
- vCard 2.1 bare parameters (`EMAIL;WORK;PREF:...`), `ENCODING=QUOTED-PRINTABLE`, and `CHARSET` (`UTF-8`, `ISO-8859-1`, `Windows-1252`) are decoded.
- Pass `WithForgiving()` to allow non-standard property characters (`_`, `\`, `/`) and broken vCard 2.1 quoted-printable folding, and `WithIgnoreInvalidLines()` to skip malformed lines.

`Write(doc)` or `doc.Serialize()` emits canonical CRLF output with 75-octet UTF-8-aware line folding and `sabre/vobject` ordering (`VERSION`, other properties, `VTIMEZONE`, other sub-components).

## Selecting and mutating nodes

Every `Component` supports case-insensitive lookups and vCard group selectors:

```go
card, err := vobject.ReadVCard(strings.NewReader(vcf))
if err != nil {
	return err
}

workEmail := card.GetByType("EMAIL", "work")
preferredTel := card.Preferred("TEL")
item1Props := card.Select("ITEM1.")
ungroupedEmails := card.Select(".EMAIL")
```

## jCal / jCard (JSON) and xCal / xCard (XML)

Convert any parsed document between MIME Dir, JSON, and XML:

```go
jsonBytes, err := vobject.WriteJSON(doc)
fromJSON, err := vobject.ReadJSONString(string(jsonBytes))

xmlString, err := vobject.WriteXML(doc)
fromXML, err := vobject.ReadXMLString(xmlString)
```

`ReadXML` parses RFC 6321 xCal (`urn:ietf:params:xml:ns:icalendar-2.0`) and RFC 6351 xCard (`urn:ietf:params:xml:ns:vcard-4.0`) using Go's strict `encoding/xml` decoder without external entities and rejects any `<!DOCTYPE` or `<!ENTITY` directive.

## Validation and automatic repair

Call `doc.Validate(options)` to check RFC 5545 / RFC 6350 rules and optional server profiles:

| Option | Effect |
| --- | --- |
| `0` | Standard RFC 5545 / RFC 6350 validation |
| `vobject.ValidateRepair` | Repairs supported issues in place and reports them at `LevelRepaired` (`1`) |
| `vobject.ValidateProfileCalDAV` | Enforces single UID, single component type, and forbids `METHOD` |
| `vobject.ValidateProfileCardDAV` | Requires `UID` and rejects vCard 2.1 |

Supported repairs include generating missing default `VERSION`/`PRODID`/`UID`/`DTSTAMP` values, synthesizing missing vCard `FN` from `N`/`ORG`/`NICKNAME`/`EMAIL`, padding `N` to 5 parts and `ADR` to 7 parts, converting `ENCODING=BASE64` to `ENCODING=B` in vCard 3.0, cleaning invalid UTF-8 and control bytes, normalizing property names, deduplicating identical `?` properties, and pruning invalid `RRULE` parts.

## vCard version conversion

Convert vCard 2.1, 3.0, or 4.0 documents to vCard 3.0 or 4.0 with `card.Convert(target)` or `vobject.ConvertVCard(card, target)`:

```go
v4, err := card.Convert(vobject.VCard40)
v3, err := v4.Convert(vobject.VCard30)
```

Conversions handle binary `PHOTO`/`LOGO`/`SOUND` to and from `data:` URIs, `TYPE=PREF` to and from `PREF=1`, Apple's `X-APPLE-OMIT-YEAR` yearless birthdays, `ANNIVERSARY` / `X-ANNIVERSARY` / `X-ABDATE`, `KIND` / `X-ABSHOWAS` / `X-ADDRESSBOOKSERVER-KIND`, `MEMBER` / `X-ADDRESSBOOKSERVER-MEMBER`, and removing deprecated vCard 4.0 properties (`NAME`, `MAILER`, `LABEL`, `CLASS`, `ENCODING`, `CHARSET`).
