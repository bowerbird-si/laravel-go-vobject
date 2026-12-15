// Ported from sabre/vobject 5.0.0 (BSD-3-Clause); see NOTICE and LICENSES/BSD-3-Clause.txt.

package vobject

import (
	"fmt"
	"sort"
	"strings"
)

// Write serializes any VObject Node (Component, VCalendar, VCard, Property, or
// Parameter) to MIME Dir (.ics / .vcf) format.
//
// PHP equivalent: Sabre\VObject\Writer::write.
func Write(node Node) string {
	if node == nil {
		return ""
	}
	return node.Serialize()
}

// Serialize encodes the component and its children to MIME Dir format with
// CRLF line endings and sabre/vobject's canonical ordering:
// VERSION first, then all other properties, then VTIMEZONE components, then
// all other sub-components (preserving insertion order within each group).
//
// PHP equivalent: Sabre\VObject\Component::serialize.
func (c *Component) Serialize() string {
	if c == nil {
		return ""
	}
	children := c.Children()
	type indexed struct {
		score int
		node  Node
	}
	items := make([]indexed, len(children))
	for i, child := range children {
		var score int
		switch n := child.(type) {
		case *Property:
			if n.Name == "VERSION" {
				score = 100_000_000 + i
			} else {
				score = 200_000_000 + i
			}
		case *Component:
			if n.Name == "VTIMEZONE" {
				score = 300_000_000 + i
			} else {
				score = 400_000_000 + i
			}
		default:
			score = 500_000_000 + i
		}
		items[i] = indexed{score: score, node: child}
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].score < items[j].score
	})

	var b strings.Builder
	b.WriteString("BEGIN:")
	b.WriteString(c.Name)
	b.WriteString("\r\n")
	for _, it := range items {
		b.WriteString(it.node.Serialize())
	}
	b.WriteString("END:")
	b.WriteString(c.Name)
	b.WriteString("\r\n")
	return b.String()
}

// Serialize encodes the property into a folded MIME Dir line ending with CRLF.
//
// PHP equivalent: Sabre\VObject\Property::serialize and Property\Text::serialize.
func (p *Property) Serialize() string {
	if p == nil {
		return ""
	}
	// vCard 2.1 special Text/FlatText serialization.
	if p.root != nil && p.root.DocumentType() == VCard21 &&
		(p.kind == kindText || p.kind == kindFlatText || p.kind == kindUnknown || p.kind == kindVCardPhoneNumber) {
		return p.serializeVCard21Text()
	}

	var b strings.Builder
	if p.Group != "" {
		b.WriteString(sanitizeMimeToken(p.Group))
		b.WriteByte('.')
	}
	b.WriteString(sanitizeMimeToken(p.Name))
	for _, param := range p.Parameters() {
		b.WriteByte(';')
		b.WriteString(param.Serialize())
	}
	b.WriteByte(':')
	b.WriteString(p.RawMimeDirValue())
	return foldLine(b.String())
}

func (p *Property) serializeVCard21Text() string {
	parts := p.Parts()
	if minCount, ok := minimumPropertyValues[p.Name]; ok && p.kind == kindText && len(parts) < minCount {
		padded := make([]string, minCount)
		copy(padded, parts)
		parts = padded
	}

	var val string
	if len(parts) > 1 {
		escaped := make([]string, len(parts))
		for i, part := range parts {
			escaped[i] = strings.ReplaceAll(part, ";", `\;`)
		}
		val = strings.Join(escaped, ";")
	} else if len(parts) == 1 {
		val = parts[0]
	}

	var header strings.Builder
	if p.Group != "" {
		header.WriteString(sanitizeMimeToken(p.Group))
		header.WriteByte('.')
	}
	header.WriteString(sanitizeMimeToken(p.Name))
	for _, param := range p.Parameters() {
		if strings.EqualFold(param.Value(), "QUOTED-PRINTABLE") {
			continue
		}
		header.WriteByte(';')
		header.WriteString(param.Serialize())
	}

	if strings.ContainsAny(val, "\r\n") {
		header.WriteString(";ENCODING=QUOTED-PRINTABLE:")
		out := header.String()
		lastLine := out
		var b strings.Builder
		b.WriteString(out)
		for i := 0; i < len(val); i++ {
			c := val[i]
			var chunk string
			if c >= 32 && c <= 126 {
				chunk = string(c)
			} else {
				chunk = fmt.Sprintf("=%02X", c)
			}
			lastLine += chunk
			b.WriteString(chunk)
			if len(lastLine) >= 75 {
				b.WriteString("=\r\n ")
				lastLine = ""
			}
		}
		b.WriteString("\r\n")
		return b.String()
	}

	header.WriteByte(':')
	header.WriteString(val)
	return foldLine(header.String())
}

// Serialize encodes the parameter in MIME Dir format (handling vCard 2.1 bare
// parameters and RFC 6868 caret escaping for quoted parameter values).
//
// PHP equivalent: Sabre\VObject\Parameter::serialize.
func (p *Parameter) Serialize() string {
	if p == nil {
		return ""
	}
	parts := p.Parts()
	if len(parts) == 0 {
		return p.Name + "="
	}
	if p.root != nil && p.root.DocumentType() == VCard21 && p.NoName {
		return strings.Join(parts, ";")
	}
	var b strings.Builder
	b.WriteString(sanitizeMimeToken(p.Name))
	b.WriteByte('=')
	for i, item := range parts {
		if i > 0 {
			b.WriteByte(',')
		}
		if needsParamQuoting(item) {
			b.WriteByte('"')
			for j := 0; j < len(item); j++ {
				switch item[j] {
				case '^':
					b.WriteString("^^")
				case '\r':
					if j+1 < len(item) && item[j+1] == '\n' {
						j++
					}
					b.WriteString("^n")
				case '\n':
					b.WriteString("^n")
				case '"':
					b.WriteString("^'")
				default:
					b.WriteByte(item[j])
				}
			}
			b.WriteByte('"')
		} else {
			b.WriteString(item)
		}
	}
	return b.String()
}

func needsParamQuoting(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r', '\n', '"', ':', ';', '^', ',', '+':
			return true
		}
	}
	return false
}

func sanitizeMimeToken(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\r' || c == '\n' || c == ':' || c == ';' {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func stripCRLF(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' || s[i] == '\n' {
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
