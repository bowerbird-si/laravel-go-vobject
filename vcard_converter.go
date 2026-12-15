// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

// Convert converts this vCard to targetVersion (VCard30 or VCard40) and returns
// a new *VCard. When the input version already equals targetVersion, a deep
// clone is returned.
//
// PHP equivalent: Sabre\VObject\Component\VCard::convert / Sabre\VObject\VCardConverter::convert.
func (card *VCard) Convert(targetVersion DocumentType) (*VCard, error) {
	if card == nil || card.Component == nil {
		return nil, fmt.Errorf("%w: nil vCard", ErrInvalidArgument)
	}
	return ConvertVCard(card, targetVersion)
}

// ConvertVCard converts input from vCard 2.1, 3.0, or 4.0 to vCard 3.0 or 4.0.
//
// PHP equivalent: Sabre\VObject\VCardConverter::convert.
func ConvertVCard(input *VCard, targetVersion DocumentType) (*VCard, error) {
	if input == nil || input.Component == nil {
		return nil, fmt.Errorf("%w: nil vCard", ErrInvalidArgument)
	}
	inputVersion := input.DocumentType()
	if inputVersion == targetVersion {
		return &VCard{Component: input.Clone()}, nil
	}
	if inputVersion != VCard21 && inputVersion != VCard30 && inputVersion != VCard40 {
		return nil, fmt.Errorf("%w: Only vCard 2.1, 3.0 and 4.0 are supported for the input data", ErrInvalidArgument)
	}
	if targetVersion != VCard30 && targetVersion != VCard40 {
		return nil, fmt.Errorf("%w: You can only use vCard 3.0 or 4.0 for the target version", ErrInvalidArgument)
	}

	newVer := "3.0"
	if targetVersion == VCard40 {
		newVer = "4.0"
	}

	output := NewVCard(
		WithLimits(input.limits),
		WithClock(input.clock),
		WithUUIDGenerator(input.uuidGen),
		WithDefaultLocation(input.defaultLoc),
	)
	output.SetProperty("VERSION", newVer)
	output.cachedVCardVersion = targetVersion
	output.cachedVCardVersionSet = true
	// Match Sabre: remove default generated UID so only input UID carries over.
	output.Remove("UID")

	state := &vcardConvertState{
		usedItemGroups:       make(map[int]struct{}),
		nextItemGroup:        1,
		maxProps:             input.limits.MaxProperties,
		propCount:            len(output.Properties()),
		abLabels:             make(map[string]string),
		emittedAnniversaries: make(map[string]struct{}),
	}
	if state.maxProps <= 0 {
		state.maxProps = DefaultMaxProperties
	}
	for _, prop := range input.Properties() {
		state.recordGroup(prop.Group)
		if prop.Name == "X-ABLABEL" && prop.Group != "" {
			key := strings.ToUpper(prop.Group)
			if _, exists := state.abLabels[key]; !exists {
				state.abLabels[key] = prop.Value()
			}
		}
	}

	for _, prop := range input.Properties() {
		if err := convertVCardProperty(input, output, prop, targetVersion, state); err != nil {
			return nil, err
		}
	}
	return output, nil
}

type vcardConvertState struct {
	usedItemGroups       map[int]struct{}
	nextItemGroup        int
	maxProps             int
	propCount            int
	abLabels             map[string]string
	emittedAnniversaries map[string]struct{}
}

func (s *vcardConvertState) recordGroup(group string) {
	if len(group) > 4 && strings.EqualFold(group[:4], "ITEM") {
		if n, err := strconv.Atoi(group[4:]); err == nil && n > 0 {
			s.usedItemGroups[n] = struct{}{}
		}
	}
}

func (s *vcardConvertState) allocItemGroup() string {
	for {
		if _, used := s.usedItemGroups[s.nextItemGroup]; !used {
			n := s.nextItemGroup
			s.usedItemGroups[n] = struct{}{}
			s.nextItemGroup++
			return "ITEM" + strconv.Itoa(n)
		}
		s.nextItemGroup++
	}
}

func (s *vcardConvertState) addProps(delta int) error {
	s.propCount += delta
	if s.propCount > s.maxProps {
		return fmt.Errorf("%w: converted vCard exceeds MaxProperties (%d)", ErrLimitExceeded, s.maxProps)
	}
	return nil
}

func convertVCardProperty(input, output *VCard, prop *Property, targetVersion DocumentType, state *vcardConvertState) error {
	if prop.Name == "VERSION" || prop.Name == "PRODID" {
		return nil
	}

	// Copy parameters, separating explicit VALUE.
	var params []*Parameter
	valueType := ""
	for _, pm := range prop.rawParameters() {
		if pm.Name == "VALUE" {
			valueType = pm.Value()
			continue
		}
		params = append(params, pm.Clone())
	}
	if valueType == "" {
		valueType = prop.ValueType()
	}
	if targetVersion != VCard30 && strings.EqualFold(valueType, "PHONE-NUMBER") {
		valueType = ""
	}

	newProp := output.CreateProperty(prop.Name, "", nil, valueType)
	if prop.kind == kindBinary && newProp.kind == kindBinary {
		newProp.SetBinary(prop.Binary())
	} else {
		newProp.SetParts(prop.Parts())
		if len(prop.subParts) > 0 {
			newProp.subParts = make(map[int][]string, len(prop.subParts))
			for idx, subs := range prop.subParts {
				newProp.subParts[idx] = append([]string(nil), subs...)
			}
		}
	}

	switch targetVersion {
	case VCard30:
		if prop.kind == kindUri && (prop.Name == "PHOTO" || prop.Name == "LOGO" || prop.Name == "SOUND") {
			converted, err := convertURIToBinary(output, newProp)
			if err != nil {
				return err
			}
			newProp = converted
		} else if isVCardDateProp(prop.kind) {
			parts, err := ParseVCardDateTime(prop.Value())
			if err != nil {
				return err
			}
			if parts.Year == "" {
				newProp.SetValue("1604-" + parts.Month + "-" + parts.Date)
				newProp.SetParam("X-APPLE-OMIT-YEAR", "1604")
			}
			if newProp.Name == "ANNIVERSARY" {
				newProp.Name = "X-ANNIVERSARY"
				if err := state.addProps(2); err != nil {
					return err
				}
				grp := state.allocItemGroup()
				abDate := output.CreateProperty(grp+".X-ABDATE", newProp.Value(), map[string][]string{"VALUE": {"DATE-AND-OR-TIME"}}, "DATE-AND-OR-TIME")
				output.Add(abDate)
				output.AddProperty(grp+".X-ABLABEL", "_$!<Anniversary>!$_")
			}
		} else if prop.Name == "KIND" {
			switch strings.ToLower(prop.Value()) {
			case "org":
				newProp = output.CreateProperty("X-ABSHOWAS", "COMPANY", nil, "")
			case "individual":
				return nil
			case "group":
				newProp = output.CreateProperty("X-ADDRESSBOOKSERVER-KIND", "GROUP", nil, "")
			}
		} else if prop.Name == "MEMBER" {
			newProp = output.CreateProperty("X-ADDRESSBOOKSERVER-MEMBER", prop.Value(), nil, "")
		}

	case VCard40:
		if prop.Name == "NAME" || prop.Name == "MAILER" || prop.Name == "LABEL" || prop.Name == "CLASS" {
			return nil
		}
		if prop.kind == kindBinary {
			newProp, params = convertBinaryToURI(output, prop, params)
		} else if isVCardDateProp(prop.kind) && prop.HasParam("X-APPLE-OMIT-YEAR") {
			parts, err := ParseVCardDateTime(prop.Value())
			if err != nil {
				return err
			}
			if parts.Year == prop.Param("X-APPLE-OMIT-YEAR").Value() {
				newProp.SetValue("--" + parts.Month + "-" + parts.Date)
			}
			params = filterOutParam(params, "X-APPLE-OMIT-YEAR")
		}
		switch prop.Name {
		case "X-ABSHOWAS":
			if strings.EqualFold(prop.Value(), "COMPANY") {
				newProp = output.CreateProperty("KIND", "ORG", nil, "")
			}
		case "X-ADDRESSBOOKSERVER-KIND":
			if strings.EqualFold(prop.Value(), "GROUP") {
				newProp = output.CreateProperty("KIND", "GROUP", nil, "")
			}
		case "X-ADDRESSBOOKSERVER-MEMBER":
			newProp = output.CreateProperty("MEMBER", prop.Value(), nil, "")
		case "X-ANNIVERSARY":
			newProp.Name = "ANNIVERSARY"
			val := newProp.Value()
			if _, seen := state.emittedAnniversaries[val]; seen {
				return nil
			}
			state.emittedAnniversaries[val] = struct{}{}
		case "X-ABDATE":
			if prop.Group != "" {
				if state.abLabels[strings.ToUpper(prop.Group)] == "_$!<Anniversary>!$_" {
					val := newProp.Value()
					if _, seen := state.emittedAnniversaries[val]; seen {
						return nil
					}
					state.emittedAnniversaries[val] = struct{}{}
					newProp.Name = "ANNIVERSARY"
				}
			}
		case "X-ABLABEL":
			if newProp.Value() == "_$!<Anniversary>!$_" {
				return nil
			}
		}
	}

	newProp.Group = prop.Group

	if targetVersion == VCard40 {
		convertParameters40(newProp, params)
	} else {
		convertParameters30(newProp, params)
	}

	// Add explicit VALUE parameter if resolved value type differs from default for this property name.
	tempProp := output.CreateProperty(newProp.Name, "", nil, "")
	if tempProp.ValueType() != newProp.ValueType() {
		newProp.SetParam("VALUE", newProp.ValueType())
	}

	if err := state.addProps(1); err != nil {
		return err
	}
	state.recordGroup(newProp.Group)
	output.Add(newProp)
	return nil
}

func isVCardDateProp(k propKind) bool {
	return k == kindVCardDateAndOrTime || k == kindVCardDate || k == kindVCardDateTime
}

func filterOutParam(params []*Parameter, name string) []*Parameter {
	out := make([]*Parameter, 0, len(params))
	for _, p := range params {
		if !strings.EqualFold(p.Name, name) {
			out = append(out, p)
		}
	}
	return out
}

func convertBinaryToURI(output *VCard, prop *Property, params []*Parameter) (*Property, []*Parameter) {
	newProp := output.CreateProperty(prop.Name, "", nil, "URI")
	mimeType := "application/octet-stream"

	filtered := make([]*Parameter, 0, len(params))
	for _, pm := range params {
		if pm.Name != "TYPE" {
			filtered = append(filtered, pm)
			continue
		}
		var keptTypes []string
		for _, tp := range pm.Parts() {
			switch strings.ToUpper(tp) {
			case "JPEG", "PNG", "GIF":
				mimeType = "image/" + strings.ToLower(tp)
			default:
				keptTypes = append(keptTypes, tp)
			}
		}
		if len(keptTypes) > 0 {
			cp := pm.Clone()
			cp.SetParts(keptTypes)
			filtered = append(filtered, cp)
		}
	}

	newProp.SetValue("data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(prop.Binary()))
	return newProp, filtered
}

func convertURIToBinary(output *VCard, prop *Property) (*Property, error) {
	val := prop.Value()
	if !strings.HasPrefix(val, "data:") {
		return prop, nil
	}
	comma := strings.IndexByte(val, ',')
	if comma < 0 {
		return prop, nil
	}
	newProp := output.CreateProperty(prop.Name, "", nil, "BINARY")
	meta := val[5:comma]
	payload := val[comma+1:]

	maxBin := DefaultMaxBinaryBytes
	if output.limits.MaxBinaryBytes > 0 {
		maxBin = output.limits.MaxBinaryBytes
	}

	if semi := strings.IndexByte(meta, ';'); semi >= 0 {
		meta = meta[:semi]
		if exactBase64DecodedLen(payload) > maxBin {
			return nil, fmt.Errorf("%w: data URI payload exceeds MaxBinaryBytes (%d)", ErrLimitExceeded, maxBin)
		}
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			newProp.SetBinary(nil)
		} else if len(decoded) > maxBin {
			return nil, fmt.Errorf("%w: data URI payload exceeds MaxBinaryBytes (%d)", ErrLimitExceeded, maxBin)
		} else {
			newProp.SetBinary(decoded)
		}
	} else {
		if len(payload) > maxBin {
			return nil, fmt.Errorf("%w: data URI payload exceeds MaxBinaryBytes (%d)", ErrLimitExceeded, maxBin)
		}
		newProp.SetBinary([]byte(payload))
	}

	newProp.SetParam("ENCODING", "b")
	switch strings.ToLower(meta) {
	case "image/jpeg":
		newProp.SetParam("TYPE", "JPEG")
	case "image/png":
		newProp.SetParam("TYPE", "PNG")
	case "image/gif":
		newProp.SetParam("TYPE", "GIF")
	}
	return newProp, nil
}

func convertParameters40(newProp *Property, params []*Parameter) {
	for _, param := range params {
		switch param.Name {
		case "TYPE":
			for _, part := range param.Parts() {
				if strings.EqualFold(part, "PREF") {
					newProp.AddParam("PREF", "1")
				} else {
					newProp.AddParam("TYPE", part)
				}
			}
		case "ENCODING", "CHARSET":
			// Removed in vCard 4.0.
		default:
			newProp.AddParam(param.Name, param.Parts()...)
		}
	}
}

func convertParameters30(newProp *Property, params []*Parameter) {
	for _, param := range params {
		switch param.Name {
		case "ENCODING":
			if !strings.EqualFold(param.Value(), "QUOTED-PRINTABLE") {
				newProp.AddParam(param.Name, param.Parts()...)
			}
		case "PREF":
			if param.Value() == "1" {
				newProp.AddParam("TYPE", "PREF")
			}
		default:
			newProp.AddParam(param.Name, param.Parts()...)
		}
	}
}
