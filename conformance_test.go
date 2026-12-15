package vobject_test

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

type caseFile struct {
	Group string           `json:"group"`
	Cases []map[string]any `json:"cases"`
}

type fixtureFile struct {
	Group string `json:"group"`
	Cases map[string]struct {
		Ability  string         `json:"ability"`
		Expected map[string]any `json:"expected"`
	} `json:"cases"`
}

var (
	reNormDTStamp = regexp.MustCompile(`(?m)^DTSTAMP:\d{8}T\d{6}Z\r\n`)
	reNormUID     = regexp.MustCompile(`(?mi)^UID:(?:sabre-vobject-)?[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\r\n`)
)

func normalizeDynamic(s string, normDTStamp, normUID bool) string {
	if normDTStamp {
		s = reNormDTStamp.ReplaceAllString(s, "DTSTAMP:<DYNAMIC_DTSTAMP>\r\n")
	}
	if normUID {
		s = reNormUID.ReplaceAllString(s, "UID:<DYNAMIC_UID>\r\n")
	}
	return s
}

func loadConformanceGroup(t *testing.T, group string) (caseFile, fixtureFile) {
	t.Helper()
	caseBytes, err := os.ReadFile(filepath.Join("testdata", "conformance", "cases", group+".json"))
	if err != nil {
		t.Fatalf("read cases/%s.json: %v", group, err)
	}
	fixBytes, err := os.ReadFile(filepath.Join("testdata", "conformance", "fixtures", group+".json"))
	if err != nil {
		t.Fatalf("read fixtures/%s.json: %v", group, err)
	}
	var cf caseFile
	if err := json.Unmarshal(caseBytes, &cf); err != nil {
		t.Fatalf("unmarshal cases/%s.json: %v", group, err)
	}
	var ff fixtureFile
	if err := json.Unmarshal(fixBytes, &ff); err != nil {
		t.Fatalf("unmarshal fixtures/%s.json: %v", group, err)
	}
	return cf, ff
}

func decodeCaseInput(t *testing.T, c map[string]any) string {
	t.Helper()
	if h, ok := c["input_hex"].(string); ok && h != "" {
		b, err := hex.DecodeString(h)
		if err != nil {
			t.Fatalf("hex decode: %v", err)
		}
		return string(b)
	}
	s, _ := c["input"].(string)
	if bom, _ := c["input_utf8_bom"].(bool); bom {
		s = "\xEF\xBB\xBF" + s
	}
	return s
}

func intField(m map[string]any, key string) int {
	if v, ok := m[key].(float64); ok {
		return int(v)
	}
	return 0
}

func strField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func strSliceField(m map[string]any, key string) []string {
	arr, _ := m[key].([]any)
	out := make([]string, len(arr))
	for i, v := range arr {
		out[i], _ = v.(string)
	}
	return out
}

func formatFixtureDT(dt time.Time) string {
	tzName := dt.Location().String()
	if tzName == "Z" || tzName == "GMT" || tzName == "+00:00" {
		tzName = "UTC"
	}
	return dt.Format("2006-01-02T15:04:05-07:00") + "[" + tzName + "]"
}

func parseFixtureTime(t *testing.T, s string, loc *time.Location) time.Time {
	t.Helper()
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		var parsed time.Time
		var err error
		if layout == time.RFC3339 {
			parsed, err = time.Parse(layout, s)
			if err == nil && loc != nil && !strings.HasSuffix(s, "Z") && !strings.ContainsAny(s[10:], "+-") {
				parsed = parsed.In(loc)
			}
		} else {
			if loc == nil {
				loc = time.UTC
			}
			parsed, err = time.ParseInLocation(layout, s, loc)
		}
		if err == nil {
			if loc != nil && layout == time.RFC3339 && strings.HasSuffix(s, "Z") {
				return parsed.UTC()
			}
			return parsed
		}
	}
	t.Fatalf("could not parse fixture datetime %q", s)
	return time.Time{}
}

func assertJSONEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	gb, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: marshal got: %v", label, err)
	}
	wb, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("%s: marshal want: %v", label, err)
	}
	var gv, wv any
	_ = json.Unmarshal(gb, &gv)
	_ = json.Unmarshal(wb, &wv)
	if !reflect.DeepEqual(gv, wv) {
		t.Errorf("%s mismatch:\ngot:  %s\nwant: %s", label, string(gb), string(wb))
	}
}

func runConformanceGroup(t *testing.T, group string) {
	cf, ff := loadConformanceGroup(t, group)
	seen := make(map[string]bool, len(cf.Cases))
	for _, tc := range cf.Cases {
		id := strField(tc, "id")
		if id == "" {
			t.Fatalf("empty case id in %s", group)
		}
		if seen[id] {
			t.Fatalf("duplicate case id %q in %s", id, group)
		}
		seen[id] = true
		expEntry, ok := ff.Cases[id]
		if !ok {
			t.Fatalf("missing fixture entry for case %s in %s", id, group)
		}
		caseAbility := strField(tc, "ability")
		if caseAbility == "" || caseAbility != expEntry.Ability {
			t.Fatalf("case %s ability mismatch: case=%q fixture=%q", id, caseAbility, expEntry.Ability)
		}
		t.Run(id, func(t *testing.T) {
			runConformanceCase(t, tc, expEntry.Expected)
		})
	}
	if len(seen) != len(ff.Cases) {
		t.Fatalf("group %s has %d cases but %d fixture entries", group, len(seen), len(ff.Cases))
	}
}

func TestConformanceManifestIntegrity(t *testing.T) {
	rawParity, err := os.ReadFile("parity.toml")
	if err != nil {
		t.Fatalf("read parity.toml: %v", err)
	}
	reBlock := regexp.MustCompile(`(?s)\[\[ability\]\]\s*\nid\s*=\s*"([^"]+)".*?status\s*=\s*"([^"]+)"`)
	declared := make(map[string]string)
	for _, m := range reBlock.FindAllStringSubmatch(string(rawParity), -1) {
		declared[m[1]] = m[2]
	}
	if len(declared) == 0 {
		t.Fatalf("no abilities parsed from parity.toml")
	}

	caseFiles, err := filepath.Glob(filepath.Join("testdata", "conformance", "cases", "*.json"))
	if err != nil || len(caseFiles) == 0 {
		t.Fatalf("glob cases: %v (count=%d)", err, len(caseFiles))
	}
	seenIDs := make(map[string]string)
	coveredAbilities := make(map[string]int)
	totalCases := 0
	for _, path := range caseFiles {
		group := strings.TrimSuffix(filepath.Base(path), ".json")
		cf, ff := loadConformanceGroup(t, group)
		if len(cf.Cases) != len(ff.Cases) {
			t.Fatalf("group %s case/fixture count mismatch: %d vs %d", group, len(cf.Cases), len(ff.Cases))
		}
		for _, tc := range cf.Cases {
			id := strField(tc, "id")
			ab := strField(tc, "ability")
			if prev, dup := seenIDs[id]; dup {
				t.Fatalf("duplicate case id %q across %s and %s", id, prev, group)
			}
			seenIDs[id] = group
			if _, ok := declared[ab]; !ok {
				t.Fatalf("case %s references undeclared ability %q", id, ab)
			}
			fx, ok := ff.Cases[id]
			if !ok {
				t.Fatalf("missing fixture for case %s", id)
			}
			if fx.Ability != ab {
				t.Fatalf("ability mismatch on %s: case=%q fixture=%q", id, ab, fx.Ability)
			}
			coveredAbilities[ab]++
			totalCases++
		}
	}
	reCount := regexp.MustCompile(`(?m)^count\s*=\s*(\d+)\s*$`)
	cm := reCount.FindStringSubmatch(string(rawParity))
	if cm == nil {
		t.Fatalf("missing [fixtures] count in parity.toml")
	}
	wantCount := 0
	for i := 0; i < len(cm[1]); i++ {
		wantCount = wantCount*10 + int(cm[1][i]-'0')
	}
	if totalCases != wantCount {
		t.Fatalf("total conformance cases = %d, want %d (from parity.toml)", totalCases, wantCount)
	}
	for id, status := range declared {
		if status == "covered" && coveredAbilities[id] == 0 {
			t.Errorf("covered ability %q has 0 conformance fixtures", id)
		}
	}
}

func runConformanceCase(t *testing.T, tc, exp map[string]any) {
	op := strField(tc, "op")
	switch op {
	case "read_serialize":
		input := decodeCaseInput(t, tc)
		opts := vobject.ParseOption(intField(tc, "options"))
		doc, err := vobject.ReadString(input, vobject.WithParseOptions(opts))
		if err != nil {
			t.Fatalf("ReadString failed: %v", err)
		}
		if got, want := int(doc.DocumentType()), intField(exp, "document_type"); got != want {
			t.Errorf("document_type = %d, want %d", got, want)
		}
		if got, want := vobject.Write(doc), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}

	case "read_serialize_inspect":
		input := decodeCaseInput(t, tc)
		opts := vobject.ParseOption(intField(tc, "options"))
		doc, err := vobject.ReadString(input, vobject.WithParseOptions(opts))
		if err != nil {
			t.Fatalf("ReadString failed: %v", err)
		}
		target := doc
		if ic := strField(tc, "inspect_component"); ic != "" {
			target = doc.GetComponent(ic)
		}
		prop := target.GetProperty(strField(tc, "inspect_property"))
		if prop == nil {
			t.Fatalf("missing inspect_property %q", strField(tc, "inspect_property"))
		}
		if got, want := int(doc.DocumentType()), intField(exp, "document_type"); got != want {
			t.Errorf("document_type = %d, want %d", got, want)
		}
		if got, want := vobject.Write(doc), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}
		if got, want := prop.Value(), strField(exp, "property_value"); got != want {
			t.Errorf("property_value = %q, want %q", got, want)
		}
		assertJSONEqual(t, "property_parts", prop.Parts(), exp["property_parts"])
		if got, want := prop.ValueType(), strField(exp, "property_value_type"); got != want {
			t.Errorf("property_value_type = %q, want %q", got, want)
		}
		gotParams := make(map[string]any)
		for _, pm := range prop.Parameters() {
			gotParams[pm.Name] = map[string]any{
				"value":   pm.Value(),
				"parts":   pm.Parts(),
				"no_name": pm.NoName,
			}
		}
		assertJSONEqual(t, "parameters", gotParams, exp["parameters"])

	case "select_test":
		doc, err := vobject.ReadString(decodeCaseInput(t, tc))
		if err != nil {
			t.Fatalf("ReadString: %v", err)
		}
		if got, want := vobject.Write(doc), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}
		gotSel := make(map[string][]string)
		for _, q := range strSliceField(tc, "queries") {
			matches := []string{}
			for _, node := range doc.Select(q) {
				if p, ok := node.(*vobject.Property); ok {
					prefix := ""
					if p.Group != "" {
						prefix = p.Group + "."
					}
					matches = append(matches, prefix+p.Name+":"+p.Value())
				}
			}
			gotSel[q] = matches
		}
		assertJSONEqual(t, "select", gotSel, exp["select"])

	case "read_error":
		_, err := vobject.ReadString(decodeCaseInput(t, tc), vobject.WithParseOptions(vobject.ParseOption(intField(tc, "options"))))
		wantErr, _ := exp["error"].(bool)
		if (err != nil) != wantErr {
			t.Errorf("ReadString err=%v, wantErr=%v", err, wantErr)
		}

	case "unescape_value":
		res := vobject.UnescapeMimeDirValue(strField(tc, "input"), strField(tc, "delimiter"))
		if strField(tc, "delimiter") == "" {
			if got, want := res[0], strField(exp, "result"); got != want {
				t.Errorf("unescape_value = %q, want %q", got, want)
			}
		} else {
			assertJSONEqual(t, "unescape_value", res, exp["result"])
		}

	case "inspect_value_types":
		doc, err := vobject.ReadString(decodeCaseInput(t, tc))
		if err != nil {
			t.Fatalf("ReadString: %v", err)
		}
		var out []map[string]any
		for _, prop := range doc.GetComponent("VEVENT").Properties() {
			var typedVal any = prop.Value()
			switch prop.ValueType() {
			case "INTEGER":
				typedVal = prop.Int()
			case "BOOLEAN":
				typedVal = prop.Bool()
			}
			entry := map[string]any{
				"name":       prop.Name,
				"value_type": prop.ValueType(),
				"raw":        prop.RawMimeDirValue(),
				"value":      typedVal,
			}
			if prop.Name == "ORGANIZER" {
				entry["normalized"] = prop.NormalizedCalAddress()
			}
			if prop.Name == "ATTACH" {
				entry["binary_hex"] = hex.EncodeToString(prop.Binary())
				entry["value"] = "<binary>"
			}
			if prop.Name == "RRULE" {
				recMap := make(map[string]any)
				for k, v := range prop.RecurParts() {
					if len(v) == 1 {
						recMap[k] = v[0]
					} else {
						recMap[k] = v
					}
				}
				entry["parts"] = recMap
			}
			out = append(out, entry)
		}
		assertJSONEqual(t, "event_props", out, exp["event_props"])
		if got, want := vobject.Write(doc), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}

	case "inspect_vcard_types":
		doc, err := vobject.ReadString(decodeCaseInput(t, tc))
		if err != nil {
			t.Fatalf("ReadString: %v", err)
		}
		if got, want := int(doc.DocumentType()), intField(exp, "document_type"); got != want {
			t.Errorf("document_type = %d, want %d", got, want)
		}
		var out []map[string]any
		for _, prop := range doc.Properties() {
			out = append(out, map[string]any{
				"name":       prop.Name,
				"value_type": prop.ValueType(),
				"raw":        prop.RawMimeDirValue(),
			})
		}
		assertJSONEqual(t, "props", out, exp["props"])
		if got, want := vobject.Write(doc), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}

	case "guess_param_names":
		out := make(map[string]string)
		for _, v := range strSliceField(tc, "values") {
			out[v] = vobject.GuessParameterNameByValue(v)
		}
		assertJSONEqual(t, "guessed", out, exp["guessed"])

	case "mimedir_to_json":
		doc, err := vobject.ReadString(decodeCaseInput(t, tc))
		if err != nil {
			t.Fatalf("ReadString: %v", err)
		}
		jb, err := vobject.WriteJSON(doc)
		if err != nil {
			t.Fatalf("WriteJSON: %v", err)
		}
		var got any
		if err := json.Unmarshal(jb, &got); err != nil {
			t.Fatalf("Unmarshal got json: %v", err)
		}
		assertJSONEqual(t, "json", got, exp["json"])

	case "json_to_mimedir":
		doc, err := vobject.ReadJSONString(strField(tc, "input"))
		if err != nil {
			t.Fatalf("ReadJSONString: %v", err)
		}
		if got, want := int(doc.DocumentType()), intField(exp, "document_type"); got != want {
			t.Errorf("document_type = %d, want %d", got, want)
		}
		if got, want := vobject.Write(doc), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}
		jb, err := vobject.WriteJSON(doc)
		if err != nil {
			t.Fatalf("WriteJSON: %v", err)
		}
		var got any
		_ = json.Unmarshal(jb, &got)
		assertJSONEqual(t, "json", got, exp["json"])

	case "json_read_error":
		_, err := vobject.ReadJSONString(strField(tc, "input"))
		wantErr, _ := exp["error"].(bool)
		if (err != nil) != wantErr {
			t.Errorf("ReadJSONString err=%v, wantErr=%v", err, wantErr)
		}

	case "mimedir_to_xml":
		doc, err := vobject.ReadString(decodeCaseInput(t, tc))
		if err != nil {
			t.Fatalf("ReadString: %v", err)
		}
		got, err := vobject.WriteXML(doc)
		if err != nil {
			t.Fatalf("WriteXML: %v", err)
		}
		if want := strField(exp, "xml"); got != want {
			t.Errorf("xml mismatch:\ngot:\n%s\nwant:\n%s", got, want)
		}

	case "xml_to_mimedir":
		doc, err := vobject.ReadXMLString(strField(tc, "input"))
		if err != nil {
			t.Fatalf("ReadXMLString: %v", err)
		}
		if got, want := int(doc.DocumentType()), intField(exp, "document_type"); got != want {
			t.Errorf("document_type = %d, want %d", got, want)
		}
		if got, want := vobject.Write(doc), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}

	case "xml_read_error":
		_, err := vobject.ReadXMLString(strField(tc, "input"))
		wantErr, _ := exp["error"].(bool)
		if (err != nil) != wantErr {
			t.Errorf("ReadXMLString err=%v, wantErr=%v", err, wantErr)
		}

	case "validate":
		readOpts := vobject.ParseOption(intField(tc, "read_options"))
		doc, err := vobject.ReadString(decodeCaseInput(t, tc), vobject.WithParseOptions(readOpts))
		if err != nil {
			t.Fatalf("ReadString: %v", err)
		}
		valOpts := vobject.ValidateOption(intField(tc, "options"))
		warnings := doc.Validate(valOpts)
		gotWarns := make([]map[string]any, 0, len(warnings))
		for _, w := range warnings {
			nodeName := ""
			switch n := w.Node.(type) {
			case *vobject.Component:
				nodeName = n.Name
			case *vobject.Property:
				nodeName = n.Name
			case *vobject.Parameter:
				nodeName = n.Name
			}
			gotWarns = append(gotWarns, map[string]any{
				"level":     int(w.Level),
				"message":   w.Message,
				"node_name": nodeName,
			})
		}
		assertJSONEqual(t, "warnings", gotWarns, exp["warnings"])
		isRepair := (valOpts & vobject.ValidateRepair) != 0
		gotSer := normalizeDynamic(vobject.Write(doc), isRepair, isRepair)
		if wantSer := strField(exp, "serialized"); gotSer != wantSer {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", gotSer, wantSer)
		}

	case "vcard_convert":
		card, err := vobject.ReadVCard(strings.NewReader(decodeCaseInput(t, tc)))
		if err != nil {
			t.Fatalf("ReadVCard: %v", err)
		}
		converted, err := card.Convert(vobject.DocumentType(intField(tc, "target")))
		if err != nil {
			t.Fatalf("Convert: %v", err)
		}
		if got, want := int(converted.DocumentType()), intField(exp, "document_type"); got != want {
			t.Errorf("document_type = %d, want %d", got, want)
		}
		if got, want := vobject.Write(converted), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}

	case "vcard_convert_error":
		card, err := vobject.ReadVCard(strings.NewReader(decodeCaseInput(t, tc)))
		if err != nil {
			t.Fatalf("ReadVCard: %v", err)
		}
		_, err = card.Convert(vobject.DocumentType(intField(tc, "target")))
		wantErr, _ := exp["error"].(bool)
		if (err != nil) != wantErr {
			t.Errorf("Convert err=%v, wantErr=%v", err, wantErr)
		}

	case "vcard_lookup":
		card, err := vobject.ReadVCard(strings.NewReader(decodeCaseInput(t, tc)))
		if err != nil {
			t.Fatalf("ReadVCard: %v", err)
		}
		pref := make(map[string]any)
		for _, p := range strSliceField(tc, "preferred") {
			if node := card.Preferred(p); node != nil {
				pref[p] = node.Value()
			} else {
				pref[p] = nil
			}
		}
		byType := make(map[string]any)
		for _, item := range tc["by_type"].([]any) {
			pair := item.([]any)
			p, typ := pair[0].(string), pair[1].(string)
			if node := card.GetByType(p, typ); node != nil {
				byType[p+":"+typ] = node.Value()
			} else {
				byType[p+":"+typ] = nil
			}
		}
		byTypes := make(map[string]any)
		for _, item := range tc["by_types"].([]any) {
			pair := item.([]any)
			p := pair[0].(string)
			rawTs := pair[1].([]any)
			ts := make([]string, len(rawTs))
			for i, v := range rawTs {
				ts[i] = v.(string)
			}
			key := p + ":" + strings.Join(ts, ",")
			if node := card.GetByTypes(p, ts); node != nil {
				byTypes[key] = node.Value()
			} else {
				byTypes[key] = nil
			}
		}
		assertJSONEqual(t, "preferred", pref, exp["preferred"])
		assertJSONEqual(t, "by_type", byType, exp["by_type"])
		assertJSONEqual(t, "by_types", byTypes, exp["by_types"])

	case "dt_parse_datetime":
		var loc *time.Location
		if tzName, ok := tc["tz"].(string); ok && tzName != "" {
			loc, _ = time.LoadLocation(tzName)
		}
		dt, err := vobject.ParseDateTime(strField(tc, "input"), loc)
		if err != nil {
			t.Fatalf("ParseDateTime: %v", err)
		}
		if got, want := formatFixtureDT(dt), strField(exp, "formatted"); got != want {
			t.Errorf("formatted = %q, want %q", got, want)
		}
		if got, want := dt.Unix(), int64(intField(exp, "timestamp")); got != want {
			t.Errorf("timestamp = %d, want %d", got, want)
		}

	case "dt_parse_date":
		var loc *time.Location
		if tzName, ok := tc["tz"].(string); ok && tzName != "" {
			loc, _ = time.LoadLocation(tzName)
		}
		dt, err := vobject.ParseDate(strField(tc, "input"), loc)
		if err != nil {
			t.Fatalf("ParseDate: %v", err)
		}
		if got, want := formatFixtureDT(dt), strField(exp, "formatted"); got != want {
			t.Errorf("formatted = %q, want %q", got, want)
		}
		if got, want := dt.Unix(), int64(intField(exp, "timestamp")); got != want {
			t.Errorf("timestamp = %d, want %d", got, want)
		}

	case "dt_parse_duration":
		dur, err := vobject.ParseDuration(strField(tc, "input"))
		if err != nil {
			t.Fatalf("ParseDuration: %v", err)
		}
		asStr, err := vobject.ParseDurationAsString(strField(tc, "input"))
		if err != nil {
			t.Fatalf("ParseDurationAsString: %v", err)
		}
		got := map[string]any{
			"days":      dur.TotalDays(),
			"hours":     dur.Hours,
			"minutes":   dur.Minutes,
			"seconds":   dur.Seconds,
			"invert":    dur.Invert,
			"as_string": asStr,
		}
		assertJSONEqual(t, "duration", got, exp)

	case "dt_parse_error":
		in := strField(tc, "input")
		var err error
		switch strField(tc, "method") {
		case "parseDateTime":
			_, err = vobject.ParseDateTime(in, nil)
		case "parseDate":
			_, err = vobject.ParseDate(in, nil)
		case "parseDuration":
			_, err = vobject.ParseDuration(in)
		case "parse":
			_, _, _, err = vobject.ParseICalDateOrDuration(in, nil)
		case "parseVCardDateTime":
			_, err = vobject.ParseVCardDateTime(in)
		case "parseVCardTime":
			_, err = vobject.ParseVCardTime(in)
		case "parseVCardDateAndOrTime":
			_, err = vobject.ParseVCardDateAndOrTime(in)
		default:
			t.Fatalf("unknown dt_parse_error method %q", strField(tc, "method"))
		}
		wantErr, _ := exp["error"].(bool)
		if (err != nil) != wantErr {
			t.Errorf("err=%v, wantErr=%v", err, wantErr)
		}

	case "dt_parse_vcard_datetime":
		out := make(map[string]any)
		for _, in := range strSliceField(tc, "inputs") {
			p, err := vobject.ParseVCardDateTime(in)
			if err != nil {
				t.Fatalf("ParseVCardDateTime(%q): %v", in, err)
			}
			out[in] = vcardDatePartsMap(p)
		}
		assertJSONEqual(t, "parsed", out, exp["parsed"])

	case "dt_parse_vcard_time":
		out := make(map[string]any)
		for _, in := range strSliceField(tc, "inputs") {
			p, err := vobject.ParseVCardTime(in)
			if err != nil {
				t.Fatalf("ParseVCardTime(%q): %v", in, err)
			}
			out[in] = map[string]any{
				"hour":     nullableStr(p.Hour),
				"minute":   nullableStr(p.Minute),
				"second":   nullableStr(p.Second),
				"timezone": nullableStr(p.Timezone),
			}
		}
		assertJSONEqual(t, "parsed", out, exp["parsed"])

	case "dt_parse_vcard_date_and_or_time":
		out := make(map[string]any)
		for _, in := range strSliceField(tc, "inputs") {
			p, err := vobject.ParseVCardDateAndOrTime(in)
			if err != nil {
				t.Fatalf("ParseVCardDateAndOrTime(%q): %v", in, err)
			}
			out[in] = vcardDatePartsMap(p)
		}
		assertJSONEqual(t, "parsed", out, exp["parsed"])

	case "tz_resolve":
		out := make(map[string]string)
		for _, raw := range tc["cases"].([]any) {
			c := raw.(map[string]any)
			tzid := strField(c, "tzid")
			fail, _ := c["fail"].(bool)
			loc, err := vobject.GetTimeZone(tzid, nil, fail)
			if err != nil {
				t.Fatalf("GetTimeZone(%q): %v", tzid, err)
			}
			out[tzid] = loc.String()
		}
		assertJSONEqual(t, "resolved", out, exp["resolved"])

	case "tz_resolve_vcal":
		doc, err := vobject.ReadString(decodeCaseInput(t, tc))
		if err != nil {
			t.Fatalf("ReadString: %v", err)
		}
		out := make(map[string]string)
		for _, tzid := range strSliceField(tc, "tzids") {
			loc, err := vobject.GetTimeZone(tzid, doc, true)
			if err != nil {
				t.Fatalf("GetTimeZone(%q, doc): %v", tzid, err)
			}
			out[tzid] = loc.String()
		}
		assertJSONEqual(t, "resolved", out, exp["resolved"])

	case "tz_resolve_error":
		_, err := vobject.GetTimeZone(strField(tc, "tzid"), nil, true)
		wantErr, _ := exp["error"].(bool)
		if (err != nil) != wantErr {
			t.Errorf("GetTimeZone err=%v, wantErr=%v", err, wantErr)
		}

	case "rrule_iter":
		loc, err := time.LoadLocation(strField(tc, "tz"))
		if err != nil {
			t.Fatalf("LoadLocation: %v", err)
		}
		start := parseFixtureTime(t, strField(tc, "start"), loc)
		it, err := vobject.NewRRuleIterator(strField(tc, "rrule"), start)
		if err != nil {
			t.Fatalf("NewRRuleIterator: %v", err)
		}
		if ff := strField(tc, "fast_forward"); ff != "" {
			it.FastForward(parseFixtureTime(t, ff, loc))
		}
		limit := intField(tc, "limit")
		dates := []string{}
		for it.Valid() && len(dates) < limit {
			dates = append(dates, formatFixtureDT(it.Current()))
			it.Next()
		}
		assertJSONEqual(t, "rrule_iter", map[string]any{
			"is_infinite": it.IsInfinite(),
			"occurrences": dates,
		}, exp)

	case "rrule_errors":
		start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		out := make(map[string]bool)
		for _, rr := range strSliceField(tc, "rrules") {
			_, err := vobject.NewRRuleIterator(rr, start)
			out[rr] = err != nil
		}
		assertJSONEqual(t, "errors", out, exp["errors"])

	case "rdate_iter":
		loc, _ := time.LoadLocation(strField(tc, "tz"))
		start := parseFixtureTime(t, strField(tc, "start"), loc)
		it := vobject.NewRDateIterator(strSliceField(tc, "rdates"), start)
		all := []string{}
		for ; it.Valid(); it.Next() {
			all = append(all, formatFixtureDT(it.Current()))
		}
		it.Rewind()
		it.FastForward(parseFixtureTime(t, strField(tc, "fast_forward"), loc))
		afterFF := []string{}
		for ; it.Valid(); it.Next() {
			afterFF = append(afterFF, formatFixtureDT(it.Current()))
		}
		assertJSONEqual(t, "rdate_iter", map[string]any{
			"is_infinite":        it.IsInfinite(),
			"all":                all,
			"after_fast_forward": afterFF,
		}, exp)

	case "event_iter":
		cal, err := vobject.ReadVCalendar(strings.NewReader(decodeCaseInput(t, tc)))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		loc, _ := time.LoadLocation(strField(tc, "tz"))
		it, err := vobject.NewEventIterator(cal, strField(tc, "uid"), loc)
		if err != nil {
			t.Fatalf("NewEventIterator: %v", err)
		}
		limit := intField(tc, "limit")
		items := []map[string]any{}
		for it.Valid() && len(items) < limit {
			ev := it.EventObject()
			var recID any
			if p := ev.GetProperty("RECURRENCE-ID"); p != nil {
				recID = p.Value()
			}
			items = append(items, map[string]any{
				"start":         formatFixtureDT(it.DTStart()),
				"end":           formatFixtureDT(it.DTEnd()),
				"summary":       ev.GetString("SUMMARY"),
				"recurrence_id": recID,
			})
			it.Next()
		}
		assertJSONEqual(t, "event_iter", map[string]any{
			"is_infinite": it.IsInfinite(),
			"instances":   items,
		}, exp)

	case "event_iter_error":
		cal, err := vobject.ReadVCalendar(strings.NewReader(decodeCaseInput(t, tc)))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		_, err = vobject.NewEventIterator(cal, strField(tc, "uid"), nil)
		wantErr, _ := exp["error"].(bool)
		if (err != nil) != wantErr {
			t.Errorf("NewEventIterator err=%v, wantErr=%v", err, wantErr)
		}

	case "vcalendar_expand":
		cal, err := vobject.ReadVCalendar(strings.NewReader(decodeCaseInput(t, tc)))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		loc, _ := time.LoadLocation(strField(tc, "tz"))
		expanded, err := cal.Expand(
			parseFixtureTime(t, strField(tc, "start"), loc),
			parseFixtureTime(t, strField(tc, "end"), loc),
			loc,
		)
		if err != nil {
			t.Fatalf("Expand: %v", err)
		}
		if got, want := vobject.Write(expanded), strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}

	case "component_queries":
		cal, err := vobject.ReadVCalendar(strings.NewReader(decodeCaseInput(t, tc)))
		if err != nil {
			t.Fatalf("ReadVCalendar: %v", err)
		}
		start := parseFixtureTime(t, strField(tc, "range_start"), time.UTC)
		end := parseFixtureTime(t, strField(tc, "range_end"), time.UTC)
		var baseNames []string
		for _, c := range cal.GetBaseComponents("") {
			baseNames = append(baseNames, c.Name+":"+c.GetString("UID"))
		}
		vevent := cal.GetBaseComponent("VEVENT")
		valarm := vevent.GetComponent("VALARM")
		vtodo := cal.GetBaseComponent("VTODO")
		vjournal := cal.GetBaseComponent("VJOURNAL")
		vfb := cal.GetBaseComponent("VFREEBUSY")
		vavail := cal.GetBaseComponent("VAVAILABILITY")
		avail := vavail.GetComponent("AVAILABLE")

		evIn, _ := vevent.IsInTimeRange(start, end)
		trig, _ := valarm.EffectiveTriggerTime()
		alIn, _ := valarm.IsInTimeRange(start, end)
		tdIn, _ := vtodo.IsInTimeRange(start, end)
		jnIn, _ := vjournal.IsInTimeRange(start, end)
		fbBusy, _ := vfb.IsFree(time.Date(2026, 1, 10, 10, 0, 0, 0, time.UTC), time.Date(2026, 1, 10, 11, 0, 0, 0, time.UTC))
		fbOpen, _ := vfb.IsFree(time.Date(2026, 1, 10, 13, 0, 0, 0, time.UTC), time.Date(2026, 1, 10, 14, 0, 0, 0, time.UTC))
		vaIn, _ := vavail.IsInTimeRange(start, end)
		vaStart, vaEnd, _ := vavail.EffectiveStartEnd()
		aStart, aEnd, _ := avail.EffectiveStartEnd()

		got := map[string]any{
			"base_components":    baseNames,
			"by_uid_count":       len(cal.GetByUID("q-evt@example.test")),
			"vevent_in_range":    evIn,
			"valarm_trigger":     formatFixtureDT(trig),
			"valarm_in_range":    alIn,
			"vtodo_in_range":     tdIn,
			"vjournal_in_range":  jnIn,
			"vfb_free_busy_slot": fbBusy,
			"vfb_free_open_slot": fbOpen,
			"vavail_in_range":    vaIn,
			"vavail_effective":   []string{formatFixtureDT(*vaStart), formatFixtureDT(*vaEnd)},
			"avail_effective":    []string{formatFixtureDT(*aStart), formatFixtureDT(*aEnd)},
		}
		assertJSONEqual(t, "component_queries", got, exp)

	case "freebusy_data":
		fb := vobject.NewFreeBusyData(int64(intField(tc, "start")), int64(intField(tc, "end")))
		for _, item := range tc["adds"].([]any) {
			a := item.([]any)
			fb.Add(int64(a[0].(float64)), int64(a[1].(float64)), a[2].(string))
		}
		var out []map[string]any
		for _, iv := range fb.Data() {
			out = append(out, map[string]any{"start": iv.Start, "end": iv.End, "type": iv.Type})
		}
		assertJSONEqual(t, "data", out, exp["data"])

	case "freebusy_generate":
		loc, _ := time.LoadLocation(strField(tc, "tz"))
		gen, err := vobject.NewFreeBusyGenerator(
			parseFixtureTime(t, strField(tc, "start"), loc),
			parseFixtureTime(t, strField(tc, "end"), loc),
			loc,
		)
		if err != nil {
			t.Fatalf("NewFreeBusyGenerator: %v", err)
		}
		if err := gen.AddObjectStrings(strSliceField(tc, "objects")...); err != nil {
			t.Fatalf("AddObjectStrings: %v", err)
		}
		if va := strField(tc, "vavailability"); va != "" {
			vaCal, err := vobject.ReadVCalendar(strings.NewReader(va))
			if err != nil {
				t.Fatalf("ReadVCalendar vavailability: %v", err)
			}
			gen.SetVAvailability(vaCal)
		}
		res, err := gen.Result()
		if err != nil {
			t.Fatalf("Result: %v", err)
		}
		got := normalizeDynamic(vobject.Write(res), true, false)
		if want := strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}

	case "birthday_generate":
		gen := vobject.NewBirthdayCalendarGenerator(nil)
		if err := gen.AddObjectStrings(strSliceField(tc, "cards")...); err != nil {
			t.Fatalf("AddObjectStrings: %v", err)
		}
		if f := strField(tc, "format"); f != "" {
			gen.SetFormat(f)
		}
		res, err := gen.Result()
		if err != nil {
			t.Fatalf("Result: %v", err)
		}
		got := normalizeDynamic(vobject.Write(res), true, true)
		if want := strField(exp, "serialized"); got != want {
			t.Errorf("serialized mismatch:\ngot:\n%q\nwant:\n%q", got, want)
		}

	case "split_ical":
		sp, err := vobject.NewICalendarSplitterString(strField(tc, "input"))
		if err != nil {
			t.Fatalf("NewICalendarSplitterString: %v", err)
		}
		parts := []string{}
		for obj := sp.Next(); obj != nil; obj = sp.Next() {
			parts = append(parts, vobject.Write(obj))
		}
		assertJSONEqual(t, "parts", parts, exp["parts"])

	case "split_vcard":
		sp, err := vobject.NewVCardSplitterString(strField(tc, "input"))
		if err != nil {
			t.Fatalf("NewVCardSplitterString: %v", err)
		}
		parts := []string{}
		for {
			obj, err := sp.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if obj == nil {
				break
			}
			parts = append(parts, vobject.Write(obj))
		}
		assertJSONEqual(t, "parts", parts, exp["parts"])

	case "string_uuid":
		utf8Out := make(map[string]any)
		for _, h := range strSliceField(tc, "utf8_hex_inputs") {
			raw, _ := hex.DecodeString(h)
			s := string(raw)
			utf8Out[h] = map[string]any{
				"is_utf8":   vobject.IsUTF8(s),
				"converted": vobject.ConvertToUTF8(s),
			}
		}
		uuidsOut := make(map[string]bool)
		for _, u := range strSliceField(tc, "uuids") {
			uuidsOut[u] = vobject.ValidateUUID(u)
		}
		assertJSONEqual(t, "utf8", utf8Out, exp["utf8"])
		assertJSONEqual(t, "uuids", uuidsOut, exp["uuids"])

	case "itip_parse_event":
		var newCal, oldCal *vobject.VCalendar
		var err error
		if s, ok := tc["new_calendar"].(string); ok && s != "" {
			newCal, err = vobject.ReadVCalendar(strings.NewReader(s))
			if err != nil {
				t.Fatalf("ReadVCalendar new: %v", err)
			}
		}
		if s, ok := tc["old_calendar"].(string); ok && s != "" {
			oldCal, err = vobject.ReadVCalendar(strings.NewReader(s))
			if err != nil {
				t.Fatalf("ReadVCalendar old: %v", err)
			}
		}
		var users []string
		switch u := tc["user"].(type) {
		case string:
			users = []string{u}
		case []any:
			for _, item := range u {
				users = append(users, item.(string))
			}
		}
		broker := vobject.NewITipBroker()
		msgs, err := broker.ParseEvent(newCal, users, oldCal)
		if err != nil {
			t.Fatalf("ParseEvent: %v", err)
		}
		out := []map[string]any{}
		for _, m := range msgs {
			var seq any
			if m.HasSequence {
				seq = m.Sequence
			}
			out = append(out, map[string]any{
				"uid":                m.UID,
				"component":          m.Component,
				"method":             m.Method,
				"sequence":           seq,
				"sender":             m.Sender,
				"sender_name":        nullableStr(m.SenderName),
				"recipient":          m.Recipient,
				"recipient_name":     nullableStr(m.RecipientName),
				"significant_change": m.SignificantChange,
				"serialized":         normalizeDynamic(vobject.Write(m.Message), true, false),
			})
		}
		assertJSONEqual(t, "messages", out, exp["messages"])

	case "itip_process_message":
		broker := vobject.NewITipBroker()
		invCal, err := vobject.ReadVCalendar(strings.NewReader(strField(tc, "invite")))
		if err != nil {
			t.Fatalf("ReadVCalendar invite: %v", err)
		}
		reqMsg := &vobject.ITipMessage{
			UID:            "itip-proc@example.test",
			Component:      "VEVENT",
			Method:         "REQUEST",
			Sequence:       1,
			HasSequence:    true,
			Sender:         strField(tc, "organizer"),
			Recipient:      strField(tc, "attendee"),
			Message:        invCal,
			ScheduleStatus: "1.2;Delivered",
		}
		afterReq, err := broker.ProcessMessage(reqMsg, nil)
		if err != nil {
			t.Fatalf("ProcessMessage REQUEST: %v", err)
		}

		repCal, err := vobject.ReadVCalendar(strings.NewReader(strField(tc, "reply")))
		if err != nil {
			t.Fatalf("ReadVCalendar reply: %v", err)
		}
		repMsg := &vobject.ITipMessage{
			UID:         "itip-proc@example.test",
			Component:   "VEVENT",
			Method:      "REPLY",
			Sequence:    1,
			HasSequence: true,
			Sender:      strField(tc, "attendee"),
			Recipient:   strField(tc, "organizer"),
			Message:     repCal,
		}
		afterRep, err := broker.ProcessMessage(repMsg, &vobject.VCalendar{Component: afterReq.Clone()})
		if err != nil {
			t.Fatalf("ProcessMessage REPLY: %v", err)
		}

		cancelMsg := &vobject.ITipMessage{
			UID:         "itip-proc@example.test",
			Component:   "VEVENT",
			Method:      "CANCEL",
			Sequence:    2,
			HasSequence: true,
			Sender:      strField(tc, "organizer"),
			Recipient:   strField(tc, "attendee"),
		}
		afterCancel, err := broker.ProcessMessage(cancelMsg, &vobject.VCalendar{Component: afterReq.Clone()})
		if err != nil {
			t.Fatalf("ProcessMessage CANCEL: %v", err)
		}

		got := map[string]any{
			"schedule_status_code": reqMsg.GetScheduleStatus(),
			"after_request":        vobject.Write(afterReq),
			"after_reply":          vobject.Write(afterRep),
			"after_cancel":         vobject.Write(afterCancel),
		}
		assertJSONEqual(t, "itip_process_message", got, exp)

	default:
		t.Fatalf("unhandled conformance op %q", op)
	}
}

func nullableStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func vcardDatePartsMap(p vobject.VCardDateParts) map[string]any {
	return map[string]any{
		"year":     nullableStr(p.Year),
		"month":    nullableStr(p.Month),
		"date":     nullableStr(p.Date),
		"hour":     nullableStr(p.Hour),
		"minute":   nullableStr(p.Minute),
		"second":   nullableStr(p.Second),
		"timezone": nullableStr(p.Timezone),
	}
}

func TestConformanceMimeDir(t *testing.T)      { runConformanceGroup(t, "mimedir") }
func TestConformanceJCalJCard(t *testing.T)    { runConformanceGroup(t, "jcal_jcard") }
func TestConformanceXCalXCard(t *testing.T)    { runConformanceGroup(t, "xcal_xcard") }
func TestConformanceValidate(t *testing.T)     { runConformanceGroup(t, "validate") }
func TestConformanceVCardConvert(t *testing.T) { runConformanceGroup(t, "vcard_convert") }
func TestConformanceDateTimeTZ(t *testing.T)   { runConformanceGroup(t, "datetime_tz") }
func TestConformanceRecur(t *testing.T)        { runConformanceGroup(t, "recur") }
func TestConformanceGeneratorsSplittersITip(t *testing.T) {
	runConformanceGroup(t, "generators_splitters_itip")
}
