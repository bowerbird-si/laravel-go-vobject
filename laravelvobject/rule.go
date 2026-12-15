package laravelvobject

import (
	"context"
	"io"
	"reflect"
	"strings"

	"github.com/bowerbird-si/laravel-go-vobject"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

type ruleKind int

const (
	ruleICalendarFile ruleKind = iota
	ruleVCardFile
	ruleVObjectFile
	ruleICalendarString
	ruleVCardString
)

// ValidationRule validates uploaded .ics / .vcf files (or raw iCalendar/vCard
// string fields) using go.laravel.com/validation.
//
// File rules ([ICalendarRule], [VCardRule], [VObjectRule]) accept a single
// uploaded file ([validation.File] or [*web.Upload]) or a slice of uploaded
// files. Non-file values such as raw string file paths fail validation without
// opening any path on disk.
type ValidationRule struct {
	kind          ruleKind
	validateDoc   bool
	profile       vobject.ValidateOption
	forgiving     bool
	vcardVersions []vobject.DocumentType
	message       string
	limits        *vobject.Limits
}

// ICalendarRule returns a [ValidationRule] that validates uploaded .ics files
// as RFC 5545 VCALENDAR documents.
func ICalendarRule() ValidationRule {
	return ValidationRule{kind: ruleICalendarFile}
}

// VCardRule returns a [ValidationRule] that validates uploaded .vcf files as
// vCard documents.
func VCardRule() ValidationRule {
	return ValidationRule{kind: ruleVCardFile}
}

// VObjectRule returns a [ValidationRule] that validates uploaded .ics or .vcf
// files as either VCALENDAR or VCARD documents.
func VObjectRule() ValidationRule {
	return ValidationRule{kind: ruleVObjectFile}
}

// ICalendarStringRule returns a [ValidationRule] that validates a string field
// containing raw iCalendar text.
func ICalendarStringRule() ValidationRule {
	return ValidationRule{kind: ruleICalendarString}
}

// VCardStringRule returns a [ValidationRule] that validates a string field
// containing raw vCard text.
func VCardStringRule() ValidationRule {
	return ValidationRule{kind: ruleVCardString}
}

// Strict runs doc.Validate(0) after parsing and rejects documents with any
// LevelError finding.
func (r ValidationRule) Strict() ValidationRule {
	r.validateDoc = true
	return r
}

// Profile runs doc.Validate(profile) (for example vobject.ValidateProfileCalDAV
// or vobject.ValidateProfileCardDAV) after parsing and rejects documents with
// any LevelError finding. ValidateRepair is stripped because upload validation
// inspects the submitted bytes without rewriting the stored file.
func (r ValidationRule) Profile(profile vobject.ValidateOption) ValidationRule {
	r.validateDoc = true
	r.profile = profile &^ vobject.ValidateRepair
	return r
}

// Forgiving enables vobject.OptionForgiving when parsing the payload.
func (r ValidationRule) Forgiving() ValidationRule {
	r.forgiving = true
	return r
}

// VCardVersions restricts accepted vCard versions (for example vobject.VCard30,
// vobject.VCard40 to reject legacy vCard 2.1 uploads).
func (r ValidationRule) VCardVersions(versions ...vobject.DocumentType) ValidationRule {
	r.vcardVersions = append([]vobject.DocumentType(nil), versions...)
	return r
}

// Message overrides the validation failure message template (supports :attribute).
func (r ValidationRule) Message(message string) ValidationRule {
	r.message = message
	return r
}

// WithLimits configures explicit resource limits so the rule can run standalone
// without resolving [*Service] from ctx.
func (r ValidationRule) WithLimits(limits vobject.Limits) ValidationRule {
	cp := limits
	r.limits = &cp
	return r
}

// Implicit reports true so oversized blank strings are rejected while missing,
// nil, and empty optional fields remain skipped unless paired with rule.Required.
func (r ValidationRule) Implicit() bool {
	return true
}

// Validate checks field against the configured VObject parsing and validation rules.
func (r ValidationRule) Validate(ctx context.Context, field validation.Field) error {
	if !field.Present || field.Value == nil {
		return nil
	}

	limits, parseOpts, msg := r.resolveSettings(ctx)

	if r.kind == ruleICalendarString || r.kind == ruleVCardString {
		return r.validateStringField(field, limits, parseOpts, msg)
	}
	return r.validateFileField(field, limits, parseOpts, msg)
}

func (r ValidationRule) resolveSettings(ctx context.Context) (vobject.Limits, vobject.ParseOption, string) {
	msg := r.message
	var limits vobject.Limits
	var parseOpts vobject.ParseOption

	if r.limits != nil {
		limits = *r.limits
		if msg == "" {
			msg = r.defaultMessage(nil)
		}
	} else {
		svc := tryServiceFrom(ctx)
		if svc != nil {
			limits = svc.config.Limits
			parseOpts = svc.config.ParseOptions
		} else {
			limits = vobject.DefaultLimits()
		}
		if msg == "" {
			msg = r.defaultMessage(svc)
		}
	}
	if r.forgiving {
		parseOpts |= vobject.OptionForgiving
	}
	return limits, parseOpts, msg
}

func (r ValidationRule) defaultMessage(svc *Service) string {
	switch r.kind {
	case ruleICalendarFile, ruleICalendarString:
		if svc != nil && svc.config.CalendarMessage != "" {
			return svc.config.CalendarMessage
		}
		return DefaultCalendarMessage
	case ruleVCardFile, ruleVCardString:
		if svc != nil && svc.config.VCardMessage != "" {
			return svc.config.VCardMessage
		}
		return DefaultVCardMessage
	default:
		if svc != nil && svc.config.VObjectMessage != "" {
			return svc.config.VObjectMessage
		}
		return DefaultVObjectMessage
	}
}

func tryServiceFrom(ctx context.Context) (svc *Service) {
	defer func() {
		if recover() != nil {
			svc = nil
		}
	}()
	return From(ctx)
}

func (r ValidationRule) validateStringField(field validation.Field, limits vobject.Limits, parseOpts vobject.ParseOption, msg string) error {
	text, isNil, ok := extractStringValue(field.Value)
	if isNil {
		return nil
	}
	if !ok {
		return field.Fail(msg)
	}
	maxBytes := limits.MaxInputBytes
	if maxBytes <= 0 {
		maxBytes = vobject.DefaultMaxInputBytes
	}
	if len(text) > maxBytes {
		return field.Fail(msg)
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if !r.checkStream(strings.NewReader(text), limits, parseOpts) {
		return field.Fail(msg)
	}
	return nil
}

func (r ValidationRule) validateFileField(field validation.Field, limits vobject.Limits, parseOpts vobject.ParseOption, msg string) error {
	if file, ok := field.File(); ok {
		if isNilInterface(file) {
			return field.Fail(msg)
		}
		if !r.checkValidationFile(file, limits, parseOpts) {
			return field.Fail(msg)
		}
		return nil
	}
	if upload, ok := field.Value.(*web.Upload); ok {
		if upload == nil {
			return nil
		}
		if !r.checkUpload(upload, limits, parseOpts) {
			return field.Fail(msg)
		}
		return nil
	}
	switch items := field.Value.(type) {
	case []validation.File:
		for _, f := range items {
			if isNilInterface(f) || !r.checkValidationFile(f, limits, parseOpts) {
				return field.Fail(msg)
			}
		}
		return nil
	case []*web.Upload:
		for _, u := range items {
			if u == nil || !r.checkUpload(u, limits, parseOpts) {
				return field.Fail(msg)
			}
		}
		return nil
	case []any:
		for _, item := range items {
			switch tv := item.(type) {
			case validation.File:
				if isNilInterface(tv) || !r.checkValidationFile(tv, limits, parseOpts) {
					return field.Fail(msg)
				}
			case *web.Upload:
				if tv == nil || !r.checkUpload(tv, limits, parseOpts) {
					return field.Fail(msg)
				}
			default:
				return field.Fail(msg)
			}
		}
		return nil
	default:
		// Reject raw strings, paths, maps, or numbers without touching disk.
		return field.Fail(msg)
	}
}

func (r ValidationRule) checkValidationFile(f validation.File, limits vobject.Limits, parseOpts vobject.ParseOption) bool {
	maxBytes := limits.MaxInputBytes
	if maxBytes <= 0 {
		maxBytes = vobject.DefaultMaxInputBytes
	}
	if f.Size() > int64(maxBytes) {
		return false
	}
	rc, err := f.Open()
	if err != nil {
		return false
	}
	defer func() { _ = rc.Close() }()
	return r.checkStream(rc, limits, parseOpts)
}

func (r ValidationRule) checkUpload(u *web.Upload, limits vobject.Limits, parseOpts vobject.ParseOption) bool {
	maxBytes := limits.MaxInputBytes
	if maxBytes <= 0 {
		maxBytes = vobject.DefaultMaxInputBytes
	}
	if u.Size > int64(maxBytes) {
		return false
	}
	rc, err := u.Open()
	if err != nil {
		return false
	}
	defer func() { _ = rc.Close() }()
	return r.checkStream(rc, limits, parseOpts)
}

func (r ValidationRule) checkStream(src io.Reader, limits vobject.Limits, parseOpts vobject.ParseOption) bool {
	// Require one complete document with an explicit closing END: marker and no
	// trailing non-whitespace bytes, consuming up to MaxInputBytes+1 bytes.
	parseOpts |= vobject.OptionStrictSingle
	doc, err := vobject.Read(src, vobject.WithLimits(limits), vobject.WithParseOptions(parseOpts))
	if err != nil || doc == nil {
		return false
	}
	switch r.kind {
	case ruleICalendarFile, ruleICalendarString:
		if doc.Name != "VCALENDAR" {
			return false
		}
	case ruleVCardFile, ruleVCardString:
		if doc.Name != "VCARD" {
			return false
		}
	case ruleVObjectFile:
		if doc.Name != "VCALENDAR" && doc.Name != "VCARD" {
			return false
		}
	}

	if len(r.vcardVersions) > 0 && doc.Name == "VCARD" {
		dt := doc.DocumentType()
		allowed := false
		for _, v := range r.vcardVersions {
			if dt == v {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}

	if r.validateDoc {
		profile := r.profile &^ vobject.ValidateRepair
		for _, m := range doc.Validate(profile) {
			if m.Level == vobject.LevelError || m.Level == vobject.LevelRepaired {
				return false
			}
		}
	}
	return true
}

func extractStringValue(v any) (text string, isNil bool, ok bool) {
	if v == nil {
		return "", true, false
	}
	if s, isStr := v.(string); isStr {
		return s, false, true
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return "", true, false
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.String {
		return rv.String(), false, true
	}
	return "", false, false
}

func isNilInterface(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func:
		return rv.IsNil()
	default:
		return false
	}
}
