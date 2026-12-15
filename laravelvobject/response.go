package laravelvobject

import (
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/bowerbird-si/laravel-go-vobject"
	"go.laravel.com/web"
)

const (
	// ContentTypeICalendar is the MIME type for RFC 5545 iCalendar files.
	ContentTypeICalendar = "text/calendar; charset=utf-8"
	// ContentTypeVCard is the MIME type for RFC 6350 vCard files.
	ContentTypeVCard = "text/vcard; charset=utf-8"
	// ContentTypeJCal is the MIME type for RFC 7265 jCal JSON.
	ContentTypeJCal = "application/calendar+json; charset=utf-8"
	// ContentTypeJCard is the MIME type for RFC 7095 jCard JSON.
	ContentTypeJCard = "application/vcard+json; charset=utf-8"
	// ContentTypeXCal is the MIME type for RFC 6321 xCal XML.
	ContentTypeXCal = "application/calendar+xml; charset=utf-8"
	// ContentTypeXCard is the MIME type for RFC 6351 xCard XML.
	ContentTypeXCard = "application/vcard+xml; charset=utf-8"

	defaultCalendarFilename = "calendar.ics"
	defaultVCardFilename    = "contact.vcf"
)

// ResponseOption configures [CalendarResponse], [CalendarDownload],
// [VCardResponse], [VCardDownload], [JSONResponse], and [XMLResponse].
type ResponseOption func(*responseConfig)

type responseConfig struct {
	method      string
	disposition string
	filename    string
}

// WithMethod sets a validated RFC 5546 method parameter (for example "PUBLISH"
// or "REQUEST") on the text/calendar Content-Type header and ensures the
// VCALENDAR METHOD property matches without conflicting.
func WithMethod(method string) ResponseOption {
	return func(c *responseConfig) {
		c.method = method
	}
}

// WithFilename sets Content-Disposition to attachment with filename.
func WithFilename(filename string) ResponseOption {
	return func(c *responseConfig) {
		c.disposition = "attachment"
		c.filename = filename
	}
}

// WithInlineDisposition sets Content-Disposition to inline with filename.
func WithInlineDisposition(filename string) ResponseOption {
	return func(c *responseConfig) {
		c.disposition = "inline"
		c.filename = filename
	}
}

// CalendarResponse renders cal into a 200 OK [*web.Response] with Content-Type
// "text/calendar; charset=utf-8" and "X-Content-Type-Options: nosniff".
func CalendarResponse(cal *vobject.VCalendar, opts ...ResponseOption) (*web.Response, error) {
	return (&Service{config: DefaultConfig()}).CalendarResponse(cal, opts...)
}

// CalendarDownload renders cal as an attachment download with a safe RFC 6266
// Content-Disposition header.
func CalendarDownload(cal *vobject.VCalendar, filename string, opts ...ResponseOption) (*web.Response, error) {
	return (&Service{config: DefaultConfig()}).CalendarDownload(cal, filename, opts...)
}

// VCardResponse renders card into a 200 OK [*web.Response] with Content-Type
// "text/vcard; charset=utf-8" and "X-Content-Type-Options: nosniff".
func VCardResponse(card *vobject.VCard, opts ...ResponseOption) (*web.Response, error) {
	return (&Service{config: DefaultConfig()}).VCardResponse(card, opts...)
}

// VCardDownload renders card as an attachment download with a safe RFC 6266
// Content-Disposition header.
func VCardDownload(card *vobject.VCard, filename string, opts ...ResponseOption) (*web.Response, error) {
	return (&Service{config: DefaultConfig()}).VCardDownload(card, filename, opts...)
}

// JSONResponse renders doc into a jCal ("application/calendar+json; charset=utf-8")
// or jCard ("application/vcard+json; charset=utf-8") [*web.Response].
func JSONResponse(doc *vobject.Component, opts ...ResponseOption) (*web.Response, error) {
	return (&Service{config: DefaultConfig()}).JSONResponse(doc, opts...)
}

// XMLResponse renders doc into an xCal ("application/calendar+xml; charset=utf-8")
// or xCard ("application/vcard+xml; charset=utf-8") [*web.Response].
func XMLResponse(doc *vobject.Component, opts ...ResponseOption) (*web.Response, error) {
	return (&Service{config: DefaultConfig()}).XMLResponse(doc, opts...)
}

// CalendarResponse renders cal using the service's defaults and opts.
func (s *Service) CalendarResponse(cal *vobject.VCalendar, opts ...ResponseOption) (*web.Response, error) {
	if cal == nil || cal.Component == nil {
		return nil, fmt.Errorf("%w: nil calendar", vobject.ErrInvalidArgument)
	}
	cfg, err := s.resolveResponseConfig(opts, true)
	if err != nil {
		return nil, err
	}
	target := cal.Clone()
	if s.config.ProductIdentifier != "" && target.GetString("PRODID") == vobject.DefaultProdID {
		target.SetProperty("PRODID", s.config.ProductIdentifier)
	}
	if cfg.method != "" {
		if err := syncMethodProperty(target, cfg.method); err != nil {
			return nil, err
		}
	} else {
		derived, err := deriveMethodProperty(target)
		if err != nil {
			return nil, err
		}
		cfg.method = derived
	}
	ct := ContentTypeICalendar
	if cfg.method != "" {
		ct += "; method=" + cfg.method
	}
	return buildResponse([]byte(target.Serialize()), ct, cfg, defaultCalendarFilename), nil
}

func deriveMethodProperty(comp *vobject.Component) (string, error) {
	methods := comp.SelectProperties("METHOD")
	if len(methods) == 0 {
		return "", nil
	}
	if len(methods) > 1 {
		return "", fmt.Errorf("%w: calendar contains multiple METHOD properties", vobject.ErrInvalidArgument)
	}
	norm, err := normalizeMethod(methods[0].Value())
	if err != nil {
		return "", err
	}
	// Canonicalize the cloned calendar's METHOD value so header and body match.
	methods[0].SetValue(norm)
	return norm, nil
}

// CalendarDownload renders cal as a file download using the service's defaults.
func (s *Service) CalendarDownload(cal *vobject.VCalendar, filename string, opts ...ResponseOption) (*web.Response, error) {
	if filename == "" {
		return nil, fmt.Errorf("%w: empty download filename", vobject.ErrInvalidArgument)
	}
	all := append([]ResponseOption{WithFilename(filename)}, opts...)
	return s.CalendarResponse(cal, all...)
}

// VCardResponse renders card using the service's defaults and opts.
func (s *Service) VCardResponse(card *vobject.VCard, opts ...ResponseOption) (*web.Response, error) {
	if card == nil || card.Component == nil {
		return nil, fmt.Errorf("%w: nil vCard", vobject.ErrInvalidArgument)
	}
	cfg, err := s.resolveResponseConfig(opts, false)
	if err != nil {
		return nil, err
	}
	target := card.Clone()
	if s.config.ProductIdentifier != "" && target.GetString("PRODID") == vobject.DefaultProdID {
		target.SetProperty("PRODID", s.config.ProductIdentifier)
	}
	return buildResponse([]byte(target.Serialize()), ContentTypeVCard, cfg, defaultVCardFilename), nil
}

// VCardDownload renders card as a file download using the service's defaults.
func (s *Service) VCardDownload(card *vobject.VCard, filename string, opts ...ResponseOption) (*web.Response, error) {
	if filename == "" {
		return nil, fmt.Errorf("%w: empty download filename", vobject.ErrInvalidArgument)
	}
	all := append([]ResponseOption{WithFilename(filename)}, opts...)
	return s.VCardResponse(card, all...)
}

// JSONResponse renders doc as jCal or jCard JSON.
func (s *Service) JSONResponse(doc *vobject.Component, opts ...ResponseOption) (*web.Response, error) {
	if doc == nil {
		return nil, fmt.Errorf("%w: nil document", vobject.ErrInvalidArgument)
	}
	cfg, err := s.resolveResponseConfig(opts, false)
	if err != nil {
		return nil, err
	}
	body, err := vobject.WriteJSON(doc)
	if err != nil {
		return nil, err
	}
	ct := ContentTypeJCal
	fallback := "calendar.json"
	if doc.Name == "VCARD" {
		ct = ContentTypeJCard
		fallback = "contact.json"
	}
	return buildResponse(body, ct, cfg, fallback), nil
}

// XMLResponse renders doc as xCal or xCard XML.
func (s *Service) XMLResponse(doc *vobject.Component, opts ...ResponseOption) (*web.Response, error) {
	if doc == nil {
		return nil, fmt.Errorf("%w: nil document", vobject.ErrInvalidArgument)
	}
	cfg, err := s.resolveResponseConfig(opts, false)
	if err != nil {
		return nil, err
	}
	body, err := vobject.WriteXML(doc)
	if err != nil {
		return nil, err
	}
	ct := ContentTypeXCal
	fallback := "calendar.xml"
	if doc.Name == "VCARD" {
		ct = ContentTypeXCard
		fallback = "contact.xml"
	}
	return buildResponse([]byte(body), ct, cfg, fallback), nil
}

func (s *Service) resolveResponseConfig(opts []ResponseOption, allowMethod bool) (responseConfig, error) {
	var cfg responseConfig
	if allowMethod {
		cfg.method = s.config.DefaultMethod
	}
	for _, opt := range opts {
		if opt == nil {
			return responseConfig{}, fmt.Errorf("%w: nil response option", vobject.ErrInvalidArgument)
		}
		opt(&cfg)
	}
	if cfg.method != "" {
		norm, err := normalizeMethod(cfg.method)
		if err != nil {
			return responseConfig{}, err
		}
		cfg.method = norm
	}
	if cfg.filename != "" {
		clean, err := validateFilename(cfg.filename)
		if err != nil {
			return responseConfig{}, err
		}
		cfg.filename = clean
	}
	return cfg, nil
}

func syncMethodProperty(comp *vobject.Component, method string) error {
	methods := comp.SelectProperties("METHOD")
	if len(methods) > 1 {
		return fmt.Errorf("%w: calendar contains multiple METHOD properties", vobject.ErrInvalidArgument)
	}
	if len(methods) == 1 {
		existing := strings.ToUpper(strings.TrimSpace(methods[0].Value()))
		if existing != method {
			return fmt.Errorf("%w: calendar METHOD %q conflicts with requested method %q", vobject.ErrInvalidArgument, existing, method)
		}
		return nil
	}
	comp.AddProperty("METHOD", method)
	return nil
}

func buildResponse(body []byte, contentType string, cfg responseConfig, fallbackName string) *web.Response {
	res := &web.Response{
		Status: http.StatusOK,
		Header: http.Header{
			"Content-Type":           []string{contentType},
			"X-Content-Type-Options": []string{"nosniff"},
		},
		Body: body,
	}
	if cfg.disposition != "" && cfg.filename != "" {
		res.Header.Set("Content-Disposition", formatContentDisposition(cfg.disposition, cfg.filename, fallbackName))
	}
	return res
}

func normalizeMethod(method string) (string, error) {
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == "" {
		return "", fmt.Errorf("%w: empty iCalendar method", vobject.ErrInvalidArgument)
	}
	for i := 0; i < len(m); i++ {
		b := m[i]
		ok := (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '-'
		if !ok {
			return "", fmt.Errorf("%w: invalid iCalendar method %q", vobject.ErrInvalidArgument, method)
		}
	}
	return m, nil
}

func validateFilename(name string) (string, error) {
	if name == "" || name == "." || name == ".." {
		return "", fmt.Errorf("%w: invalid filename %q", vobject.ErrInvalidArgument, name)
	}
	if !utf8.ValidString(name) {
		return "", fmt.Errorf("%w: filename is not valid UTF-8", vobject.ErrInvalidArgument)
	}
	for i := 0; i < len(name); i++ {
		b := name[i]
		if b < 0x20 || b == 0x7f || b == '/' || b == '\\' || b == '"' {
			return "", fmt.Errorf("%w: invalid character in filename %q", vobject.ErrInvalidArgument, name)
		}
	}
	return name, nil
}

func formatContentDisposition(disposition, filename, fallbackDefault string) string {
	asciiFallback := make([]byte, 0, len(filename))
	needsExt := false
	for i := 0; i < len(filename); i++ {
		b := filename[i]
		if b >= 0x20 && b <= 0x7e && b != '"' && b != '\\' && b != ';' {
			asciiFallback = append(asciiFallback, b)
		} else {
			needsExt = true
			if b == ';' || b >= 0x80 {
				asciiFallback = append(asciiFallback, '_')
			}
		}
	}
	fallback := string(asciiFallback)
	if strings.Trim(fallback, "_") == "" {
		fallback = fallbackDefault
	}
	if !needsExt {
		return fmt.Sprintf(`%s; filename="%s"`, disposition, fallback)
	}
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, disposition, fallback, encodeRFC5987(filename))
}

func encodeRFC5987(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s) * 2)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isRFC5987AttrChar(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&0x0f])
	}
	return b.String()
}

func isRFC5987AttrChar(c byte) bool {
	if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
		return true
	}
	switch c {
	case '!', '#', '$', '&', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	default:
		return false
	}
}
