// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
)

// Read parses an iCalendar or vCard document in MIME Dir (.ics / .vcf) format
// from r with safety limits enforced.
//
// PHP equivalent: Sabre\VObject\Reader::read.
func Read(r io.Reader, opts ...Option) (*Component, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: No input provided to parse", ErrParse)
	}
	p, err := NewMimeDirParser(r, opts...)
	if err != nil {
		return nil, err
	}
	return p.Parse()
}

// ReadString parses an iCalendar or vCard document from string s.
//
// PHP equivalent: Sabre\VObject\Reader::read(string).
func ReadString(s string, opts ...Option) (*Component, error) {
	return Read(strings.NewReader(s), opts...)
}

// ReadBytes parses an iCalendar or vCard document from byte slice b.
func ReadBytes(b []byte, opts ...Option) (*Component, error) {
	return Read(bytes.NewReader(b), opts...)
}

// ReadVCalendar parses an iCalendar document and returns it wrapped as *VCalendar.
func ReadVCalendar(r io.Reader, opts ...Option) (*VCalendar, error) {
	doc, err := Read(r, opts...)
	if err != nil {
		return nil, err
	}
	cal, ok := doc.AsVCalendar()
	if !ok {
		return nil, fmt.Errorf("%w: supplied input could not be parsed as VCALENDAR", ErrParse)
	}
	return cal, nil
}

// ReadVCard parses a vCard document and returns it wrapped as *VCard.
func ReadVCard(r io.Reader, opts ...Option) (*VCard, error) {
	doc, err := Read(r, opts...)
	if err != nil {
		return nil, err
	}
	card, ok := doc.AsVCard()
	if !ok {
		return nil, fmt.Errorf("%w: supplied input could not be parsed as VCARD", ErrParse)
	}
	return card, nil
}

// MimeDirParser streams one or more RFC 5545 / RFC 6350 MIME Dir documents
// from an io.Reader while enforcing configured resource limits.
//
// PHP equivalent: Sabre\VObject\Parser\MimeDir.
type MimeDirParser struct {
	reader         *bufio.Reader
	cfg            options
	totalBytesRead int
	lineIndex      int
	startLine      int
	lineBuffer     string
	hasLineBuffer  bool
	rawLine        string
	eof            bool

	root           *Component
	componentCount int
	propertyCount  int
}

// NewMimeDirParser creates a streaming MIME Dir parser bound to r.
func NewMimeDirParser(r io.Reader, opts ...Option) (*MimeDirParser, error) {
	cfg, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	if !isSupportedParserCharset(cfg.charset) {
		return nil, fmt.Errorf("%w: %s", ErrInvalidArgument, cfg.charset)
	}
	return &MimeDirParser{
		reader: bufio.NewReaderSize(r, 16*1024),
		cfg:    cfg,
	}, nil
}

// Parse reads and returns the next VCALENDAR or VCARD document from the stream.
// Returns ErrEOF when no further document exists.
func (p *MimeDirParser) Parse() (*Component, error) {
	p.root = nil
	p.componentCount = 0
	p.propertyCount = 0

	line, err := p.readLine()
	if err != nil {
		return nil, err
	}
	// Strip UTF-8 BOM on the first line.
	line = strings.TrimPrefix(line, "\xEF\xBB\xBF")

	switch strings.ToUpper(line) {
	case "BEGIN:VCALENDAR":
		p.root = newComponentInternal(nil, "VCALENDAR", p.cfg)
		p.root.root = p.root
	case "BEGIN:VCARD":
		p.root = newComponentInternal(nil, "VCARD", p.cfg)
		p.root.root = p.root
	default:
		return nil, fmt.Errorf("%w: This parser only supports VCARD and VCALENDAR files", ErrParse)
	}
	p.componentCount = 1

	strictSingle := (p.cfg.parseOptions & OptionStrictSingle) != 0
	for {
		line, err = p.readLine()
		if err != nil {
			if err == ErrEOF {
				if strictSingle {
					return nil, fmt.Errorf("%w: unexpected EOF before END:%s", ErrParse, p.root.Name)
				}
				// Sabre tolerates premature EOF at root component level.
				line = "END:" + p.root.Name
			} else {
				return nil, err
			}
		}
		if len(line) >= 4 && strings.EqualFold(line[:4], "END:") {
			break
		}
		node, err := p.parseLine(line, 1)
		if err != nil {
			return nil, err
		}
		if node != nil {
			p.root.Add(node)
		}
	}

	endName := strings.ToUpper(line[4:])
	if endName != p.root.Name {
		return nil, fmt.Errorf("%w: Invalid MimeDir file. expected: \"END:%s\" got: \"END:%s\"", ErrParse, p.root.Name, endName)
	}
	if strictSingle {
		// Consume the rest of the stream under MaxInputBytes and reject any
		// trailing non-whitespace content (allowing empty and space/tab-only lines).
		if p.hasLineBuffer {
			if strings.TrimSpace(p.lineBuffer) != "" {
				return nil, fmt.Errorf("%w: unexpected trailing data after END:%s: %q", ErrParse, p.root.Name, p.lineBuffer)
			}
			p.lineBuffer = ""
			p.hasLineBuffer = false
		}
		for {
			raw, ok, err := p.readPhysicalLine()
			if err != nil {
				return nil, err
			}
			if !ok {
				break
			}
			if strings.TrimSpace(raw) != "" {
				return nil, fmt.Errorf("%w: unexpected trailing data after END:%s: %q", ErrParse, p.root.Name, raw)
			}
		}
	}
	return p.root, nil
}

func (p *MimeDirParser) parseLine(line string, depth int) (Node, error) {
	if len(line) >= 6 && strings.EqualFold(line[:6], "BEGIN:") {
		compRaw := line[6:]
		// Case-sensitive check against root name, matching sabre/vobject.
		if compRaw == p.root.Name {
			return nil, fmt.Errorf("%w: Invalid MimeDir file. Unexpected component: \"%s\" in document type %s", ErrParse, line, p.root.Name)
		}
		if depth >= p.cfg.limits.MaxNestingDepth {
			return nil, fmt.Errorf("%w: component nesting depth exceeds limit (%d)", ErrLimitExceeded, p.cfg.limits.MaxNestingDepth)
		}
		p.componentCount++
		if p.componentCount > p.cfg.limits.MaxComponents {
			return nil, fmt.Errorf("%w: component count exceeds limit (%d)", ErrLimitExceeded, p.cfg.limits.MaxComponents)
		}
		comp := p.root.CreateComponent(compRaw, false)
		for {
			subLine, err := p.readLine()
			if err != nil {
				if err == ErrEOF {
					return nil, fmt.Errorf("%w: unexpected EOF inside component %s", ErrParse, comp.Name)
				}
				return nil, err
			}
			if len(subLine) >= 4 && strings.EqualFold(subLine[:4], "END:") {
				endName := strings.ToUpper(subLine[4:])
				if endName != comp.Name {
					return nil, fmt.Errorf("%w: Invalid MimeDir file. expected: \"END:%s\" got: \"END:%s\"", ErrParse, comp.Name, endName)
				}
				return comp, nil
			}
			child, err := p.parseLine(subLine, depth+1)
			if err != nil {
				return nil, err
			}
			if child != nil {
				comp.Add(child)
			}
		}
	}
	prop, err := p.readProperty(line)
	if err != nil {
		return nil, err
	}
	if prop == nil {
		return nil, nil
	}
	return prop, nil
}

// readPhysicalLine reads one line delimited by \n or \r\n (or standalone \r),
// enforcing MaxLineBytes and MaxInputBytes.
func (p *MimeDirParser) readPhysicalLine() (string, bool, error) {
	if p.eof {
		return "", false, nil
	}
	var buf []byte
	maxLine := p.cfg.limits.MaxLineBytes
	maxInput := p.cfg.limits.MaxInputBytes
	for {
		b, err := p.reader.ReadByte()
		if err != nil {
			if err == io.EOF {
				p.eof = true
				if len(buf) == 0 {
					return "", false, nil
				}
				return string(buf), true, nil
			}
			return "", false, err
		}
		p.totalBytesRead++
		if p.totalBytesRead > maxInput {
			return "", false, fmt.Errorf("%w: input exceeds MaxInputBytes (%d)", ErrLimitExceeded, maxInput)
		}
		if b == '\n' {
			// Strip any trailing \r bytes (matching PHP rtrim($rawLine, "\r\n")).
			for len(buf) > 0 && buf[len(buf)-1] == '\r' {
				buf = buf[:len(buf)-1]
			}
			return string(buf), true, nil
		}
		if b == '\r' {
			// Peek next byte: if \n, consume it; otherwise treat bare \r as line ending.
			next, peekErr := p.reader.Peek(1)
			if peekErr == nil && len(next) == 1 && next[0] == '\n' {
				_, _ = p.reader.ReadByte()
				p.totalBytesRead++
				if p.totalBytesRead > maxInput {
					return "", false, fmt.Errorf("%w: input exceeds MaxInputBytes (%d)", ErrLimitExceeded, maxInput)
				}
			}
			for len(buf) > 0 && buf[len(buf)-1] == '\r' {
				buf = buf[:len(buf)-1]
			}
			return string(buf), true, nil
		}
		buf = append(buf, b)
		if len(buf) > maxLine {
			return "", false, fmt.Errorf("%w: line exceeds MaxLineBytes (%d)", ErrLimitExceeded, maxLine)
		}
	}
}

// readLine reads one logical (unfolded) non-empty line.
func (p *MimeDirParser) readLine() (string, error) {
	var line string
	if p.hasLineBuffer {
		line = p.lineBuffer
		p.lineBuffer = ""
		p.hasLineBuffer = false
	} else {
		for {
			raw, ok, err := p.readPhysicalLine()
			if err != nil {
				return "", err
			}
			if !ok {
				return "", ErrEOF
			}
			p.lineIndex++
			if raw != "" {
				line = raw
				break
			}
		}
	}

	p.startLine = p.lineIndex
	var unfolded strings.Builder
	unfolded.WriteString(line)
	var rawBuf strings.Builder
	rawBuf.WriteString(line)

	maxUnfolded := p.cfg.limits.MaxUnfoldedPropertyBytes
	if unfolded.Len() > maxUnfolded {
		return "", fmt.Errorf("%w: unfolded line exceeds MaxUnfoldedPropertyBytes (%d)", ErrLimitExceeded, maxUnfolded)
	}

	for {
		nextLine, ok, err := p.readPhysicalLine()
		if err != nil {
			return "", err
		}
		if !ok {
			break
		}
		p.lineIndex++
		if nextLine == "" {
			break
		}
		if nextLine[0] == ' ' || nextLine[0] == '\t' {
			// Under OptionStrictSingle, do not fold trailing whitespace-only
			// lines into the root END: terminator line.
			if (p.cfg.parseOptions&OptionStrictSingle) != 0 && p.root != nil &&
				strings.EqualFold(line, "END:"+p.root.Name) && strings.TrimSpace(nextLine) == "" {
				continue
			}
			cont := nextLine[1:]
			if unfolded.Len()+len(cont) > maxUnfolded {
				return "", fmt.Errorf("%w: unfolded line exceeds MaxUnfoldedPropertyBytes (%d)", ErrLimitExceeded, maxUnfolded)
			}
			unfolded.WriteString(cont)
			rawBuf.WriteString("\n ")
			rawBuf.WriteString(cont)
		} else {
			p.lineBuffer = nextLine
			p.hasLineBuffer = true
			break
		}
	}

	p.rawLine = rawBuf.String()
	return unfolded.String(), nil
}

type parsedParam struct {
	name      string
	valueless bool
	values    []string
}

func isPropNameChar(c byte, forgiving bool) bool {
	if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.' {
		return true
	}
	if forgiving && (c == '_' || c == '\\' || c == '/') {
		return true
	}
	return false
}

func isParamNameChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-'
}

func unescapeParam(s string) string {
	if !strings.ContainsRune(s, '^') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '^' && i+1 < len(s) {
			switch s[i+1] {
			case '^':
				b.WriteByte('^')
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case '\'':
				b.WriteByte('"')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (p *MimeDirParser) readProperty(line string) (*Property, error) {
	forgiving := (p.cfg.parseOptions & OptionForgiving) != 0
	ignoreInvalid := (p.cfg.parseOptions & OptionIgnoreInvalidLines) != 0

	// Scan property name up to ';' or ':'.
	i := 0
	for i < len(line) && isPropNameChar(line[i], forgiving) {
		i++
	}
	if i == 0 || i >= len(line) || (line[i] != ';' && line[i] != ':') {
		if ignoreInvalid {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d did not follow iCalendar/vCard conventions", ErrParse, p.startLine)
	}
	propName := strings.ToUpper(line[:i])

	var paramOrder []string
	paramMap := make(map[string]*parsedParam)
	var propValue string
	foundColon := false

	for i < len(line) {
		if line[i] == ':' {
			propValue = line[i+1:]
			foundColon = true
			break
		}
		if line[i] != ';' {
			if ignoreInvalid {
				return nil, nil
			}
			return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d did not follow iCalendar/vCard conventions", ErrParse, p.startLine)
		}
		i++ // consume ';'

		// Read parameter name.
		pStart := i
		for i < len(line) && isParamNameChar(line[i]) {
			i++
		}
		if i == pStart || i >= len(line) || (line[i] != '=' && line[i] != ';' && line[i] != ':') {
			// Check for missing parameter name before '=' (e.g., PROP;=val:x)
			if i == pStart && i < len(line) && line[i] == '=' {
				if ignoreInvalid {
					return nil, nil
				}
				return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d: Missing parameter name", ErrParse, p.startLine)
			}
			if ignoreInvalid {
				return nil, nil
			}
			return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d did not follow iCalendar/vCard conventions", ErrParse, p.startLine)
		}
		pName := strings.ToUpper(line[pStart:i])

		pp, exists := paramMap[pName]
		if !exists {
			if len(paramOrder) >= p.cfg.limits.MaxParametersPerProperty {
				return nil, fmt.Errorf("%w: property %s exceeds MaxParametersPerProperty (%d)", ErrLimitExceeded, propName, p.cfg.limits.MaxParametersPerProperty)
			}
			pp = &parsedParam{name: pName}
			paramMap[pName] = pp
			paramOrder = append(paramOrder, pName)
		}

		if line[i] == ';' || line[i] == ':' {
			// Bare / nameless vCard 2.1 parameter (e.g., ;WORK;PREF:)
			if !exists {
				pp.valueless = true
			}
			continue
		}

		// line[i] == '=': read one or more comma-separated parameter values.
		pp.valueless = false
		for i < len(line) && (line[i] == '=' || line[i] == ',') {
			sep := line[i]
			i++
			if sep == '=' && i < len(line) && line[i] == '=' {
				if ignoreInvalid {
					return nil, nil
				}
				return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d: Missing parameter name", ErrParse, p.startLine)
			}
			var val string
			if i < len(line) && line[i] == '"' {
				i++ // consume opening '"'
				vStart := i
				for i < len(line) && line[i] != '"' {
					i++
				}
				if i >= len(line) {
					if ignoreInvalid {
						return nil, nil
					}
					return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d has unterminated quoted parameter", ErrParse, p.startLine)
				}
				val = line[vStart:i]
				i++ // consume closing '"'
				if i < len(line) && line[i] != ';' && line[i] != ':' && line[i] != ',' {
					if ignoreInvalid {
						return nil, nil
					}
					return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d did not follow iCalendar/vCard conventions", ErrParse, p.startLine)
				}
			} else {
				vStart := i
				for i < len(line) && line[i] != ';' && line[i] != ':' && line[i] != ',' && line[i] != '"' {
					i++
				}
				if i < len(line) && line[i] == '"' {
					if ignoreInvalid {
						return nil, nil
					}
					return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d did not follow iCalendar/vCard conventions", ErrParse, p.startLine)
				}
				val = line[vStart:i]
			}
			val = unescapeParam(val)
			// Match PHP scalar deduplication: if currently single identical value, don't duplicate.
			if len(pp.values) == 1 && pp.values[0] == val {
				continue
			}
			if len(pp.values) >= p.cfg.limits.MaxParameterValues {
				return nil, fmt.Errorf("%w: parameter %s exceeds MaxParameterValues (%d)", ErrLimitExceeded, pName, p.cfg.limits.MaxParameterValues)
			}
			pp.values = append(pp.values, val)
		}
	}

	if !foundColon {
		if ignoreInvalid {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: Invalid Mimedir file. Line starting at %d did not follow iCalendar/vCard conventions", ErrParse, p.startLine)
	}

	p.propertyCount++
	if p.propertyCount > p.cfg.limits.MaxProperties {
		return nil, fmt.Errorf("%w: property count exceeds MaxProperties (%d)", ErrLimitExceeded, p.cfg.limits.MaxProperties)
	}

	// Split named vs nameless parameters, preserving exact order.
	var valueType string
	if vp, ok := paramMap["VALUE"]; ok && !vp.valueless && len(vp.values) > 0 {
		valueType = vp.values[0]
	}

	prop := p.root.CreateProperty(propName, "", nil, valueType)
	prop.LineIndex = p.startLine
	prop.LineString = line

	var nameless []string
	for _, pk := range paramOrder {
		pp := paramMap[pk]
		if pp.valueless {
			nameless = append(nameless, pp.name)
		} else {
			prop.AddParam(pp.name, pp.values...)
		}
	}
	for _, nl := range nameless {
		prop.AddParam("", nl)
	}

	// Check vCard 2.1 QUOTED-PRINTABLE.
	if enc := prop.Param("ENCODING"); enc != nil && strings.EqualFold(enc.Value(), "QUOTED-PRINTABLE") {
		qpVal, err := p.extractQuotedPrintableValue()
		if err != nil {
			return nil, err
		}
		if err := prop.setQuotedPrintableValueBounded(qpVal); err != nil {
			return nil, err
		}
		return prop, nil
	}

	// Charset decoding.
	charset := p.cfg.charset
	if p.root.DocumentType() == VCard21 {
		if cp := prop.Param("CHARSET"); cp != nil && cp.Value() != "" {
			charset = cp.Value()
		}
	}
	decodedVal, err := decodeCharset(propValue, charset)
	if err != nil {
		return nil, err
	}

	if err := prop.SetRawMimeDirValue(decodedVal); err != nil {
		return nil, err
	}
	return prop, nil
}

func (p *MimeDirParser) extractQuotedPrintableValue() (string, error) {
	// Extract everything after the property colon in rawLine (outside double quotes).
	inQuote := false
	colonIdx := -1
	for i := 0; i < len(p.rawLine); i++ {
		c := p.rawLine[i]
		if c == '"' {
			inQuote = !inQuote
		} else if c == ':' && !inQuote {
			colonIdx = i
			break
		}
	}
	val := ""
	if colonIdx >= 0 {
		val = p.rawLine[colonIdx+1:]
	}
	// Strip unfolding spaces after newlines while keeping newlines for soft break decoding.
	val = strings.ReplaceAll(val, "\n ", "\n")

	// Forgiving Microsoft vCard 2.1 broken quoted-printable folding (lines ending with '='
	// whose continuation lines do not start with space/tab).
	if (p.cfg.parseOptions & OptionForgiving) != 0 {
		maxUnfolded := p.cfg.limits.MaxUnfoldedPropertyBytes
		if strings.HasSuffix(val, "=") && p.hasLineBuffer {
			var b strings.Builder
			b.WriteString(val)
			endsWithEq := true
			for endsWithEq && p.hasLineBuffer {
				if _, err := p.readLine(); err != nil {
					if err == ErrEOF {
						break
					}
					return "", err
				}
				if b.Len()+1+len(p.rawLine) > maxUnfolded {
					return "", fmt.Errorf("%w: quoted-printable value exceeds MaxUnfoldedPropertyBytes (%d)", ErrLimitExceeded, maxUnfolded)
				}
				b.WriteByte('\n')
				b.WriteString(p.rawLine)
				endsWithEq = strings.HasSuffix(p.rawLine, "=")
			}
			return b.String(), nil
		}
	}
	return val, nil
}
