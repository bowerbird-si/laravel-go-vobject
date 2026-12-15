// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ReadJSON parses a jCal (RFC 7265) or jCard (RFC 7095) JSON document from r.
//
// PHP equivalent: Sabre\VObject\Reader::readJson.
func ReadJSON(r io.Reader, opts ...Option) (*Component, error) {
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
	if err := checkJSONDepth(raw, cfg.limits.MaxJSONDepth); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	maxTokens := cfg.limits.MaxProperties * 16
	if maxTokens < 65536 {
		maxTokens = 65536
	}
	if cfg.limits.MaxXMLTokens > 0 && cfg.limits.MaxXMLTokens < maxTokens {
		maxTokens = cfg.limits.MaxXMLTokens
	}
	tokenCount := 0
	val, err := decodeOrderedJSON(dec, &tokenCount, maxTokens)
	if err != nil {
		if strings.Contains(err.Error(), "JSON token count exceeds") {
			return nil, err
		}
		return nil, fmt.Errorf("%w: invalid JSON: %v", ErrParse, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("%w: invalid JSON: unexpected trailing data", ErrParse)
	}
	top, ok := val.([]any)
	if !ok || len(top) < 2 {
		return nil, fmt.Errorf("%w: The root component must either be a vcalendar, or a vcard", ErrParse)
	}
	p := &jsonParser{cfg: cfg}
	return p.parseDocument(top)
}

type orderedJSONObject struct {
	keys   []string
	values map[string]any
}

func decodeOrderedJSON(dec *json.Decoder, tokenCount *int, maxTokens int) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	*tokenCount++
	if *tokenCount > maxTokens {
		return nil, fmt.Errorf("%w: JSON token count exceeds limit (%d)", ErrLimitExceeded, maxTokens)
	}
	return decodeOrderedJSONToken(dec, tok, tokenCount, maxTokens)
}

func decodeOrderedJSONToken(dec *json.Decoder, tok json.Token, tokenCount *int, maxTokens int) (any, error) {
	d, isDelim := tok.(json.Delim)
	if !isDelim {
		return tok, nil
	}
	switch d {
	case '[':
		var arr []any
		for dec.More() {
			v, err := decodeOrderedJSON(dec, tokenCount, maxTokens)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		end, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if end != json.Delim(']') {
			return nil, fmt.Errorf("expected ']'")
		}
		if arr == nil {
			arr = []any{}
		}
		return arr, nil
	case '{':
		obj := &orderedJSONObject{values: make(map[string]any)}
		for dec.More() {
			kTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			*tokenCount++
			if *tokenCount > maxTokens {
				return nil, fmt.Errorf("%w: JSON token count exceeds limit (%d)", ErrLimitExceeded, maxTokens)
			}
			k, ok := kTok.(string)
			if !ok {
				return nil, fmt.Errorf("expected string key")
			}
			v, err := decodeOrderedJSON(dec, tokenCount, maxTokens)
			if err != nil {
				return nil, err
			}
			if _, exists := obj.values[k]; !exists {
				obj.keys = append(obj.keys, k)
			}
			obj.values[k] = v
		}
		end, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if end != json.Delim('}') {
			return nil, fmt.Errorf("expected '}'")
		}
		return obj, nil
	default:
		return nil, fmt.Errorf("unexpected delimiter %q", d)
	}
}

// ReadJSONString parses a jCal or jCard document from string s.
func ReadJSONString(s string, opts ...Option) (*Component, error) {
	return ReadJSON(strings.NewReader(s), opts...)
}

// WriteJSON serializes a VObject Node to jCal / jCard JSON.
//
// PHP equivalent: Sabre\VObject\Writer::writeJson.
func WriteJSON(node Node) ([]byte, error) {
	if node == nil {
		return []byte("null"), nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(node); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return out, nil
}

func readBounded(r io.Reader, maxBytes int) ([]byte, error) {
	limited := io.LimitReader(r, int64(maxBytes)+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("%w: input exceeds MaxInputBytes (%d)", ErrLimitExceeded, maxBytes)
	}
	return data, nil
}

func checkJSONDepth(data []byte, maxDepth int) error {
	depth := 0
	inString := false
	escaped := false
	for _, b := range data {
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if b == '\\' {
				escaped = true
			} else if b == '"' {
				inString = false
			}
			continue
		}
		switch b {
		case '"':
			inString = true
		case '[', '{':
			depth++
			if depth > maxDepth {
				return fmt.Errorf("%w: JSON nesting depth exceeds MaxJSONDepth (%d)", ErrLimitExceeded, maxDepth)
			}
		case ']', '}':
			if depth > 0 {
				depth--
			}
		}
	}
	return nil
}

type jsonParser struct {
	cfg            options
	root           *Component
	componentCount int
	propertyCount  int
}

func (p *jsonParser) parseDocument(top []any) (*Component, error) {
	name, ok := top[0].(string)
	if !ok {
		return nil, fmt.Errorf("%w: The root component must either be a vcalendar, or a vcard", ErrParse)
	}
	switch name {
	case "vcalendar":
		p.root = newComponentInternal(nil, "VCALENDAR", p.cfg)
		p.root.root = p.root
	case "vcard":
		p.root = newComponentInternal(nil, "VCARD", p.cfg)
		p.root.root = p.root
	default:
		return nil, fmt.Errorf("%w: The root component must either be a vcalendar, or a vcard", ErrParse)
	}
	p.componentCount = 1
	if err := p.populateComponent(p.root, top, 1); err != nil {
		return nil, err
	}
	return p.root, nil
}

func (p *jsonParser) populateComponent(comp *Component, arr []any, depth int) error {
	if len(arr) >= 2 && arr[1] != nil {
		props, ok := arr[1].([]any)
		if !ok {
			return fmt.Errorf("%w: expected properties array in %s", ErrParse, comp.Name)
		}
		for _, rawProp := range props {
			propArr, ok := rawProp.([]any)
			if !ok {
				return fmt.Errorf("%w: invalid property entry in %s", ErrParse, comp.Name)
			}
			prop, err := p.parseProperty(propArr)
			if err != nil {
				return err
			}
			comp.Add(prop)
		}
	}
	if len(arr) >= 3 && arr[2] != nil {
		subComps, ok := arr[2].([]any)
		if !ok {
			return fmt.Errorf("%w: expected components array in %s", ErrParse, comp.Name)
		}
		for _, rawSub := range subComps {
			subArr, ok := rawSub.([]any)
			if !ok || len(subArr) < 2 {
				return fmt.Errorf("%w: invalid sub-component in %s", ErrParse, comp.Name)
			}
			subName, ok := subArr[0].(string)
			if !ok || !isSafeMimeToken(subName) {
				return fmt.Errorf("%w: invalid sub-component name", ErrParse)
			}
			if depth >= p.cfg.limits.MaxNestingDepth {
				return fmt.Errorf("%w: component nesting depth exceeds MaxNestingDepth (%d)", ErrLimitExceeded, p.cfg.limits.MaxNestingDepth)
			}
			p.componentCount++
			if p.componentCount > p.cfg.limits.MaxComponents {
				return fmt.Errorf("%w: component count exceeds MaxComponents (%d)", ErrLimitExceeded, p.cfg.limits.MaxComponents)
			}
			sub := p.root.CreateComponent(subName, false)
			if err := p.populateComponent(sub, subArr, depth+1); err != nil {
				return err
			}
			comp.Add(sub)
		}
	}
	return nil
}

func (p *jsonParser) parseProperty(jProp []any) (*Property, error) {
	if len(jProp) < 3 {
		return nil, fmt.Errorf("%w: jCal/jCard property must have at least 3 elements", ErrParse)
	}
	rawName, ok := jProp[0].(string)
	if !ok {
		return nil, fmt.Errorf("%w: property name must be a string", ErrParse)
	}
	rawParams, ok := jProp[1].(*orderedJSONObject)
	if !ok {
		return nil, fmt.Errorf("%w: property parameters must be an object", ErrParse)
	}
	rawType, ok := jProp[2].(string)
	if !ok {
		return nil, fmt.Errorf("%w: property value type must be a string", ErrParse)
	}

	p.propertyCount++
	if p.propertyCount > p.cfg.limits.MaxProperties {
		return nil, fmt.Errorf("%w: property count exceeds MaxProperties (%d)", ErrLimitExceeded, p.cfg.limits.MaxProperties)
	}

	basePropName := strings.ToUpper(rawName)
	if !isSafeMimeToken(basePropName) || basePropName == "BEGIN" || basePropName == "END" {
		return nil, fmt.Errorf("%w: invalid property name %q", ErrParse, rawName)
	}
	fullPropName := basePropName
	valueType := strings.ToUpper(rawType)
	if !isSafeMimeToken(valueType) {
		return nil, fmt.Errorf("%w: invalid property value type %q", ErrParse, rawType)
	}

	if len(rawParams.keys) > p.cfg.limits.MaxParametersPerProperty {
		return nil, fmt.Errorf("%w: property %s exceeds MaxParametersPerProperty (%d)", ErrLimitExceeded, basePropName, p.cfg.limits.MaxParametersPerProperty)
	}

	type orderedParam struct {
		name string
		vals []string
	}
	orderedParams := make([]orderedParam, 0, len(rawParams.keys))
	for _, pk := range rawParams.keys {
		pv := rawParams.values[pk]
		if strings.EqualFold(pk, "group") {
			if gs, ok := pv.(string); ok && gs != "" {
				if !isSafeMimeToken(gs) {
					return nil, fmt.Errorf("%w: invalid property group %q", ErrParse, gs)
				}
				fullPropName = gs + "." + basePropName
			}
			continue
		}
		if !isSafeMimeToken(pk) {
			return nil, fmt.Errorf("%w: invalid parameter name %q", ErrParse, pk)
		}
		vals, err := jsonParamValues(pv, p.cfg.limits.MaxParameterValues)
		if err != nil {
			return nil, err
		}
		orderedParams = append(orderedParams, orderedParam{
			name: strings.ToUpper(pk),
			vals: vals,
		})
	}

	prop := p.root.CreateProperty(fullPropName, "", nil, valueType)
	for _, op := range orderedParams {
		prop.SetParam(op.name, op.vals...)
	}
	if err := prop.setJSONValues(jProp[3:]); err != nil {
		return nil, err
	}

	// Restore explicit VALUE parameter when resolved kind differs from default
	// property kind (normalizing FlatText -> Text), matching Parser\Json.
	defaultKind := p.root.resolvePropertyKind(basePropName, "")
	if defaultKind == kindFlatText {
		defaultKind = kindText
	}
	actualKind := prop.kind
	if actualKind == kindFlatText {
		actualKind = kindText
	}
	if defaultKind != actualKind {
		prop.SetParam("VALUE", valueType)
	}

	return prop, nil
}

func jsonParamValues(v any, maxValues int) ([]string, error) {
	switch tv := v.(type) {
	case nil:
		return nil, nil
	case string:
		return []string{tv}, nil
	case []any:
		if len(tv) > maxValues {
			return nil, fmt.Errorf("%w: parameter exceeds MaxParameterValues (%d)", ErrLimitExceeded, maxValues)
		}
		out := make([]string, len(tv))
		for i, item := range tv {
			out[i] = jsonScalarToString(item)
		}
		return out, nil
	default:
		return []string{jsonScalarToString(tv)}, nil
	}
}

func jsonScalarToString(v any) string {
	switch tv := v.(type) {
	case nil:
		return ""
	case string:
		return tv
	case json.Number:
		return tv.String()
	case bool:
		if tv {
			return "true"
		}
		return "false"
	case float64:
		return formatFloat(tv)
	default:
		return fmt.Sprint(tv)
	}
}

func (p *Property) setJSONValues(values []any) error {
	maxParts := DefaultMaxPropertyParts
	if p.root != nil && p.root.limits.MaxPropertyParts > 0 {
		maxParts = p.root.limits.MaxPropertyParts
	}
	if len(values) > maxParts {
		return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
	}
	if len(values) == 0 {
		p.hasValue = false
		p.parts = nil
		return nil
	}
	p.hasValue = true
	p.subParts = nil

	switch p.kind {
	case kindBinary:
		s := jsonScalarToString(values[0])
		maxBin := DefaultMaxBinaryBytes
		if p.root != nil && p.root.limits.MaxBinaryBytes > 0 {
			maxBin = p.root.limits.MaxBinaryBytes
		}
		if exactBase64DecodedLen(s) > maxBin {
			return fmt.Errorf("%w: binary value exceeds MaxBinaryBytes (%d)", ErrLimitExceeded, maxBin)
		}
		decoded, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			p.rawBinary = nil
			return nil
		}
		if len(decoded) > maxBin {
			return fmt.Errorf("%w: binary value exceeds MaxBinaryBytes (%d)", ErrLimitExceeded, maxBin)
		}
		p.rawBinary = decoded
		return nil

	case kindBoolean:
		if b, ok := values[0].(bool); ok {
			p.boolVal = b
		} else {
			p.boolVal = strings.EqualFold(jsonScalarToString(values[0]), "true")
		}
		return nil

	case kindInteger:
		n, _ := strconv.Atoi(jsonScalarToString(values[0]))
		p.parts = []string{strconv.Itoa(n)}
		return nil

	case kindFloat:
		var flat []any
		if len(values) == 1 {
			if arr, ok := values[0].([]any); ok {
				flat = arr
			} else {
				flat = values
			}
		} else {
			flat = values
		}
		if len(flat) > maxParts {
			return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
		}
		parts := make([]string, len(flat))
		for i, item := range flat {
			f, _ := strconv.ParseFloat(jsonScalarToString(item), 64)
			parts[i] = formatFloat(f)
		}
		p.parts = parts
		return nil

	case kindUtcOffset:
		s := strings.ReplaceAll(jsonScalarToString(values[0]), ":", "")
		if strings.ContainsAny(s, "\r\n") {
			return fmt.Errorf("%w: invalid newline in %s value", ErrParse, p.Name)
		}
		p.parts = []string{s}
		return nil

	case kindTime:
		s := strings.ReplaceAll(jsonScalarToString(values[0]), ":", "")
		if strings.ContainsAny(s, "\r\n") {
			return fmt.Errorf("%w: invalid newline in %s value", ErrParse, p.Name)
		}
		p.parts = []string{s}
		return nil

	case kindICalDateTime, kindICalDate:
		parts := make([]string, len(values))
		for i, item := range values {
			s := jsonScalarToString(item)
			if strings.ContainsAny(s, "\r\n") {
				return fmt.Errorf("%w: invalid newline in %s value", ErrParse, p.Name)
			}
			s = strings.ReplaceAll(s, ":", "")
			s = strings.ReplaceAll(s, "-", "")
			parts[i] = s
		}
		p.parts = parts
		return nil

	case kindICalPeriod:
		parts := make([]string, len(values))
		for i, item := range values {
			if pair, ok := item.([]any); ok {
				if len(pair) != 2 {
					return fmt.Errorf("%w: PERIOD tuple must have 2 elements", ErrParse)
				}
				elems := make([]string, 2)
				for j, e := range pair {
					s := jsonScalarToString(e)
					if strings.ContainsAny(s, "\r\n") {
						return fmt.Errorf("%w: invalid newline in PERIOD value", ErrParse)
					}
					s = strings.ReplaceAll(s, ":", "")
					s = strings.ReplaceAll(s, "-", "")
					elems[j] = s
				}
				parts[i] = elems[0] + "/" + elems[1]
			} else {
				s := jsonScalarToString(item)
				if strings.ContainsAny(s, "\r\n") {
					return fmt.Errorf("%w: invalid newline in PERIOD value", ErrParse)
				}
				s = strings.ReplaceAll(s, ":", "")
				s = strings.ReplaceAll(s, "-", "")
				parts[i] = s
			}
		}
		p.parts = parts
		return nil

	case kindICalRecur:
		var keys []string
		var objMap map[string]any
		switch ov := values[0].(type) {
		case *orderedJSONObject:
			keys = ov.keys
			objMap = ov.values
		case map[string]any:
			objMap = ov
			keys = make([]string, 0, len(ov))
			for k := range ov {
				keys = append(keys, k)
			}
			for i := 1; i < len(keys); i++ {
				for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
					keys[j], keys[j-1] = keys[j-1], keys[j]
				}
			}
		default:
			s := jsonScalarToString(values[0])
			if strings.ContainsAny(s, "\r\n") {
				return fmt.Errorf("%w: invalid newline in RRULE value", ErrParse)
			}
			return p.SetRawMimeDirValue(s)
		}
		if len(keys) > maxParts {
			return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
		}
		order := make([]string, 0, len(keys))
		rec := make(map[string][]string, len(keys))
		totalRecurParts := 0
		for _, k := range keys {
			if !isSafeMimeToken(k) {
				return fmt.Errorf("%w: invalid RRULE key %q", ErrParse, k)
			}
			ku := strings.ToUpper(k)
			if _, exists := rec[ku]; !exists {
				order = append(order, ku)
			}
			v := objMap[k]
			switch tv := v.(type) {
			case []any:
				if totalRecurParts+len(tv) > maxParts {
					return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
				}
				arr := make([]string, len(tv))
				for i, item := range tv {
					sv := strings.ToUpper(jsonScalarToString(item))
					if strings.ContainsAny(sv, "\r\n;:") {
						return fmt.Errorf("%w: invalid RRULE value in %s", ErrParse, ku)
					}
					arr[i] = sv
				}
				totalRecurParts += len(arr)
				rec[ku] = arr
			default:
				s := strings.ToUpper(jsonScalarToString(tv))
				if strings.ContainsAny(s, "\r\n;") {
					return fmt.Errorf("%w: invalid RRULE value in %s", ErrParse, ku)
				}
				if ku == "UNTIL" {
					s = strings.ReplaceAll(s, ":", "")
					s = strings.ReplaceAll(s, "-", "")
				}
				if strings.ContainsRune(s, ':') {
					return fmt.Errorf("%w: invalid RRULE value in %s", ErrParse, ku)
				}
				if strings.Contains(s, ",") {
					count := strings.Count(s, ",") + 1
					if totalRecurParts+count > maxParts {
						return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
					}
					split := strings.Split(s, ",")
					totalRecurParts += len(split)
					rec[ku] = split
				} else {
					totalRecurParts++
					if totalRecurParts > maxParts {
						return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
					}
					rec[ku] = []string{s}
				}
			}
		}
		p.recurOrder = order
		p.recurParts = rec
		return nil

	default:
		nonTextKind := p.kind != kindText && p.kind != kindFlatText && p.kind != kindUnknown && p.kind != kindVCardPhoneNumber
		// Structured text array (e.g. ["Doe", "John", "", "", ""]) or multi-value list.
		if len(values) == 1 {
			if arr, ok := values[0].([]any); ok {
				if len(arr) > maxParts {
					return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
				}
				totalParts := len(arr)
				parts := make([]string, len(arr))
				for i, item := range arr {
					if sub, isSub := item.([]any); isSub {
						totalParts += len(sub)
						if totalParts > maxParts {
							return fmt.Errorf("%w: property %s exceeds MaxPropertyParts (%d)", ErrLimitExceeded, p.Name, maxParts)
						}
						if p.subParts == nil {
							p.subParts = make(map[int][]string)
						}
						subStrs := make([]string, len(sub))
						for j, s := range sub {
							sv := jsonScalarToString(s)
							if nonTextKind && strings.ContainsAny(sv, "\r\n") {
								return fmt.Errorf("%w: invalid newline in %s value", ErrParse, p.Name)
							}
							subStrs[j] = sv
						}
						p.subParts[i] = subStrs
						parts[i] = strings.Join(subStrs, ",")
					} else {
						sv := jsonScalarToString(item)
						if nonTextKind && strings.ContainsAny(sv, "\r\n") {
							return fmt.Errorf("%w: invalid newline in %s value", ErrParse, p.Name)
						}
						parts[i] = sv
					}
				}
				p.parts = parts
				return nil
			}
		}
		parts := make([]string, len(values))
		for i, item := range values {
			sv := jsonScalarToString(item)
			if nonTextKind && strings.ContainsAny(sv, "\r\n") {
				return fmt.Errorf("%w: invalid newline in %s value", ErrParse, p.Name)
			}
			parts[i] = sv
		}
		p.parts = parts
		return nil
	}
}

// MarshalJSON encodes the component to jCal or jCard JSON.
//
// PHP equivalent: Component::jsonSerialize / VCard::jsonSerialize.
func (c *Component) MarshalJSON() ([]byte, error) {
	if c == nil {
		return []byte("null"), nil
	}
	var props []any
	var comps []any
	for _, child := range c.Children() {
		switch ch := child.(type) {
		case *Property:
			props = append(props, ch)
		case *Component:
			comps = append(comps, ch)
		}
	}
	if props == nil {
		props = []any{}
	}
	if comps == nil {
		comps = []any{}
	}
	if c.Name == "VCARD" {
		return marshalNoEscape([]any{strings.ToLower(c.Name), props})
	}
	return marshalNoEscape([]any{strings.ToLower(c.Name), props, comps})
}

// MarshalJSON encodes the parameter value for jCal/jCard.
func (p *Parameter) MarshalJSON() ([]byte, error) {
	if p == nil || p.valueless || len(p.values) == 0 {
		return []byte("null"), nil
	}
	if len(p.values) == 1 {
		return marshalNoEscape(p.values[0])
	}
	return marshalNoEscape(p.values)
}

// MarshalJSON encodes the property to a jCal/jCard 4+-element JSON array.
//
// PHP equivalent: Sabre\VObject\Property::jsonSerialize.
func (p *Property) MarshalJSON() ([]byte, error) {
	if p == nil {
		return []byte("null"), nil
	}
	params := make(map[string]any)
	for _, param := range p.rawParameters() {
		if param.Name == "VALUE" {
			continue
		}
		if param.valueless || len(param.values) == 0 {
			params[strings.ToLower(param.Name)] = nil
		} else if len(param.values) == 1 {
			params[strings.ToLower(param.Name)] = param.values[0]
		} else {
			params[strings.ToLower(param.Name)] = param.values
		}
	}
	if p.Group != "" {
		params["group"] = p.Group
	}

	vals := p.jsonValues()
	arr := make([]any, 0, 3+len(vals))
	arr = append(arr, strings.ToLower(p.Name), params, strings.ToLower(p.ValueType()))
	arr = append(arr, vals...)
	return marshalNoEscape(arr)
}

func (p *Property) jsonValues() []any {
	switch p.kind {
	case kindUnknown:
		return []any{p.RawMimeDirValue()}

	case kindBinary:
		return []any{base64.StdEncoding.EncodeToString(p.rawBinary)}

	case kindBoolean:
		return []any{p.boolVal}

	case kindInteger:
		n := 0
		if len(p.parts) > 0 {
			n, _ = strconv.Atoi(p.parts[0])
		}
		return []any{n}

	case kindFloat:
		nums := make([]float64, len(p.parts))
		for i, s := range p.parts {
			nums[i], _ = strconv.ParseFloat(s, 64)
		}
		if p.Name == "GEO" {
			return []any{nums}
		}
		out := make([]any, len(nums))
		for i, f := range nums {
			out[i] = f
		}
		return out

	case kindUtcOffset:
		val := p.Value()
		if len(val) >= 3 && !strings.Contains(val, ":") {
			val = val[:len(val)-2] + ":" + val[len(val)-2:]
		}
		return []any{val}

	case kindTime:
		val := p.Value()
		parts, err := ParseVCardTime(val)
		if err != nil {
			return []any{val}
		}
		return []any{formatExtendedTime(parts)}

	case kindICalDateTime, kindICalDate:
		dts, err := p.DateTimes(nil)
		if err != nil || len(dts) == 0 {
			return stringsToAny(p.parts)
		}
		hasTime := p.HasTime()
		isUTC := !p.IsFloating() && isUTCLocation(dts[0].Location())
		out := make([]any, len(dts))
		for i, dt := range dts {
			if hasTime {
				if isUTC {
					out[i] = dt.Format("2006-01-02T15:04:05Z")
				} else {
					out[i] = dt.Format("2006-01-02T15:04:05")
				}
			} else {
				out[i] = dt.Format("2006-01-02")
			}
		}
		return out

	case kindICalPeriod:
		out := make([]any, 0, len(p.parts))
		for _, part := range p.parts {
			startStr, endStr, found := strings.Cut(part, "/")
			if !found {
				out = append(out, []string{part, ""})
				continue
			}
			sFmt := formatICalPeriodPoint(startStr)
			var eFmt string
			if len(endStr) > 0 && (endStr[0] == 'P' || (len(endStr) > 1 && endStr[0] == '-' && endStr[1] == 'P')) {
				eFmt = endStr
			} else {
				eFmt = formatICalPeriodPoint(endStr)
			}
			out = append(out, []string{sFmt, eFmt})
		}
		return out

	case kindICalRecur:
		obj := make(map[string]any, len(p.recurParts))
		for _, k := range p.recurOrder {
			vals, ok := p.recurParts[k]
			if !ok {
				continue
			}
			kl := strings.ToLower(k)
			if kl == "count" && len(vals) > 0 {
				n, _ := strconv.Atoi(vals[0])
				obj[kl] = n
			} else if kl == "until" && len(vals) > 0 {
				obj[kl] = formatICalUntilJSON(vals[0])
			} else if len(vals) == 1 {
				obj[kl] = vals[0]
			} else {
				obj[kl] = vals
			}
		}
		return []any{obj}

	case kindVCardDateAndOrTime, kindVCardDate, kindVCardDateTime:
		val := p.Value()
		parts, err := ParseVCardDateTime(val)
		if err != nil {
			return []any{val}
		}
		return []any{formatVCardDateTimeJSON(parts)}

	case kindVCardTimeStamp:
		val := p.Value()
		parts, err := ParseVCardDateTime(val)
		if err != nil {
			return []any{val}
		}
		s := parts.Year + "-" + parts.Month + "-" + parts.Date + "T" + parts.Hour + ":" + parts.Minute + ":" + parts.Second
		if parts.Timezone != "" {
			s += parts.Timezone
		}
		return []any{s}

	case kindText:
		if structuredTextProperties[p.Name] {
			row := make([]any, len(p.parts))
			for i, item := range p.parts {
				if subs, ok := p.subParts[i]; ok && len(subs) > 0 {
					row[i] = subs
				} else {
					row[i] = item
				}
			}
			return []any{row}
		}
		return stringsToAny(p.parts)

	default:
		return stringsToAny(p.parts)
	}
}

func stringsToAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

func formatICalPeriodPoint(s string) string {
	isUTC := strings.HasSuffix(s, "Z")
	dt, err := ParseDateTime(s, nil)
	if err != nil {
		return s
	}
	if isUTC {
		return dt.Format("2006-01-02T15:04:05Z")
	}
	return dt.Format("2006-01-02T15:04:05")
}

func formatICalUntilJSON(s string) string {
	if len(s) == 8 {
		dt, err := ParseDate(s, nil)
		if err == nil {
			return dt.Format("2006-01-02")
		}
	}
	dt, err := ParseDateTime(s, nil)
	if err == nil {
		if strings.HasSuffix(s, "Z") {
			return dt.Format("2006-01-02T15:04:05Z")
		}
		return dt.Format("2006-01-02T15:04:05")
	}
	return s
}

func formatExtendedTime(parts VCardTimeParts) string {
	var b strings.Builder
	if parts.Hour != "" {
		b.WriteString(parts.Hour)
		if parts.Minute != "" {
			b.WriteByte(':')
			b.WriteString(parts.Minute)
			if parts.Second != "" {
				b.WriteByte(':')
				b.WriteString(parts.Second)
			}
		}
	} else if parts.Minute != "" {
		b.WriteByte('-')
		b.WriteString(parts.Minute)
		if parts.Second != "" {
			b.WriteByte(':')
			b.WriteString(parts.Second)
		}
	} else if parts.Second != "" {
		b.WriteString("--")
		b.WriteString(parts.Second)
	}
	if parts.Timezone != "" {
		tz := parts.Timezone
		if len(tz) == 5 && (tz[0] == '+' || tz[0] == '-') {
			tz = tz[:3] + ":" + tz[3:]
		}
		b.WriteString(tz)
	}
	return b.String()
}

func formatVCardDateTimeJSON(parts VCardDateParts) string {
	var b strings.Builder
	// Date portion
	if parts.Year != "" {
		b.WriteString(parts.Year)
		if parts.Month != "" {
			b.WriteByte('-')
			b.WriteString(parts.Month)
			if parts.Date != "" {
				b.WriteByte('-')
				b.WriteString(parts.Date)
			}
		}
	} else if parts.Month != "" {
		b.WriteString("--")
		b.WriteString(parts.Month)
		if parts.Date != "" {
			b.WriteByte('-')
			b.WriteString(parts.Date)
		}
	} else if parts.Date != "" {
		b.WriteString("---")
		b.WriteString(parts.Date)
	}

	// Time portion
	if parts.Hour != "" || parts.Minute != "" || parts.Second != "" {
		b.WriteByte('T')
		if parts.Hour != "" {
			b.WriteString(parts.Hour)
			if parts.Minute != "" {
				b.WriteByte(':')
				b.WriteString(parts.Minute)
				if parts.Second != "" {
					b.WriteByte(':')
					b.WriteString(parts.Second)
				}
			}
		} else if parts.Minute != "" {
			b.WriteByte('-')
			b.WriteString(parts.Minute)
			if parts.Second != "" {
				b.WriteByte(':')
				b.WriteString(parts.Second)
			}
		} else if parts.Second != "" {
			b.WriteString("--")
			b.WriteString(parts.Second)
		}
		if parts.Timezone != "" {
			b.WriteString(parts.Timezone)
		}
	}
	return b.String()
}

func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	if len(out) > 0 && out[len(out)-1] == '\n' {
		out = out[:len(out)-1]
	}
	return out, nil
}
