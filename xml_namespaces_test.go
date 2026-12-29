package vobject_test

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-vobject"
)

const (
	xcalNs  = vobject.XCalNamespace
	xcardNs = vobject.XCardNamespace

	xmlNs = "http://www.w3.org/XML/1998/namespace"

	undeclaredPrefix   = "an element or an attribute uses a namespace prefix that is not declared"
	reservedPrefix     = "a namespace declaration binds a prefix or a namespace name that XML reserves"
	emptyNamespace     = "a namespace prefix is declared with an empty namespace name"
	duplicateAttribute = "an element has the same attribute more than once"
)

// readXCal reads a document and gives it as MimeDir.
func readXMimeDir(t *testing.T, xml string) string {
	t.Helper()
	root, err := vobject.ReadXMLString(xml)
	if err != nil {
		t.Fatalf("ReadXMLString: %v\n%s", err, xml)
	}
	return root.Serialize()
}

// refusedXML gives the error of a document that is refused.
func refusedXML(t *testing.T, xml string) error {
	t.Helper()
	_, err := vobject.ReadXMLString(xml)
	if err == nil {
		t.Fatalf("the document is read: %s", xml)
	}
	if !errors.Is(err, vobject.ErrParse) {
		t.Fatalf("not a parse error: %v", err)
	}
	return err
}

// namespaceName gives a name of n bytes.
func namespaceName(n int) string {
	var b strings.Builder
	b.WriteString("urn:x-test:")
	for b.Len() < n {
		b.WriteString("abcdefghijklmnopqrstuvwxyz0123456789")
	}
	return b.String()[:n]
}

// bestRead gives the shortest of three readings of `read`, with the garbage collected before each.
func bestRead(read func() time.Duration) time.Duration {
	best := time.Hour
	for range 3 {
		runtime.GC()
		if d := read(); d < best {
			best = d
		}
	}
	return best
}

func TestANamespaceNameWrittenWithReferencesIsThatName(t *testing.T) {
	const calendar = "BEGIN:VCALENDAR\r\nSUMMARY:x\r\nEND:VCALENDAR\r\n"
	// The default namespace and a prefix, each written with a reference for one character.
	for _, name := range []string{
		"urn:ietf:params:xml:ns:icalendar&#45;2.0",
		"urn:ietf:params:xml:ns:icalendar&#x2D;2.0",
		"urn:ietf:params:xml:ns:icalendar&#x2d;2.0",
		"urn&#58;ietf:params:xml:ns:icalendar-2.0",
	} {
		for _, xml := range []string{
			fmt.Sprintf(`<icalendar xmlns="%s"><vcalendar><properties><summary><text>x</text></summary></properties></vcalendar></icalendar>`, name),
			fmt.Sprintf(`<p:icalendar xmlns:p="%s"><p:vcalendar><p:properties><p:summary><p:text>x</p:text></p:summary></p:properties></p:vcalendar></p:icalendar>`, name),
			// A second prefix for the namespace the root already declares.
			fmt.Sprintf(`<icalendar xmlns="%s" xmlns:a="%s"><vcalendar><properties><a:summary><a:text>x</a:text></a:summary></properties></vcalendar></icalendar>`, xcalNs, name),
		} {
			if got := readXMimeDir(t, xml); got != calendar {
				t.Errorf("%s:\ngot  %q\nwant %q", xml, got, calendar)
			}
		}
	}
	if got, want := readXMimeDir(t,
		`<vcards xmlns="urn:ietf:params:xml:ns:vcard&#45;4.0"><vcard><fn><text>Jane</text></fn></vcard></vcards>`),
		"BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Jane\r\nEND:VCARD\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := readXMimeDir(t,
		fmt.Sprintf(`<vcards xmlns="%s" xmlns:a="urn:ietf:params:xml:ns:vcard&#x2D;4.0"><vcard><a:fn><a:text>Jane</a:text></a:fn></vcard></vcards>`, xcardNs)),
		"BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Jane\r\nEND:VCARD\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTheDeclarationsOfAnElementAreInScopeOverItsWholeStartTag(t *testing.T) {
	// An element may declare the prefix of its own name, and use it in an attribute before the
	// declaration, as libxml2 reads a start tag.
	if got, want := readXMimeDir(t, fmt.Sprintf(
		`<p:icalendar xmlns:p="%s" p:kind="a"><p:vcalendar xml:lang="nl"/></p:icalendar>`, xcalNs)),
		"BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// A prefix declared again inside is that namespace there and the old one after.
	if got, want := readXMimeDir(t, fmt.Sprintf(
		`<icalendar xmlns="%s" xmlns:a="%s"><vcalendar><properties>`+
			`<a:summary xmlns:a="urn:x"><a:text>x</a:text></a:summary>`+
			`<a:summary><a:text>y</a:text></a:summary></properties></vcalendar></icalendar>`, xcalNs, xcalNs)),
		"BEGIN:VCALENDAR\r\nXML:<summary xmlns=\"urn:x\"><text>x</text></summary>\r\nSUMMARY:y\r\nEND:VCALENDAR\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// `xmlns=""` ends the default namespace for what is inside, as in PHP's parser.
	if got, want := readXMimeDir(t, fmt.Sprintf(
		`<icalendar xmlns="%s"><vcalendar><properties xmlns=""><summary><text>x</text></summary></properties></vcalendar></icalendar>`, xcalNs)),
		"BEGIN:VCALENDAR\r\nXML:<summary><text>x</text></summary>\r\nEND:VCALENDAR\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAnElementOrAnAttributeWithAPrefixThatIsNotDeclaredIsRefused(t *testing.T) {
	for _, xml := range []string{
		fmt.Sprintf(`<icalendar xmlns="%s"><a:vcalendar/></icalendar>`, xcalNs),
		fmt.Sprintf(`<icalendar xmlns="%s"><vcalendar><properties><a:summary><text>x</text></a:summary></properties></vcalendar></icalendar>`, xcalNs),
		// Declared on an element that closed already, or only inside one.
		fmt.Sprintf(`<icalendar xmlns="%s"><vcalendar xmlns:a="urn:x"/><a:vcalendar/></icalendar>`, xcalNs),
		fmt.Sprintf(`<icalendar xmlns="%s"><a:vcalendar xmlns:a="urn:x"><a:components/></a:vcalendar><a:vcalendar/></icalendar>`, xcalNs),
		// An attribute with a prefix that no declaration binds, in its element or around it.
		fmt.Sprintf(`<icalendar xmlns="%s" a:kind="x"><vcalendar/></icalendar>`, xcalNs),
		fmt.Sprintf(`<icalendar xmlns="%s" xmlns:b="urn:x" a:kind="x"><vcalendar/></icalendar>`, xcalNs),
		fmt.Sprintf(`<icalendar xmlns="%s"><vcalendar xmlns:a="urn:x"/><vcalendar a:kind="x"/></icalendar>`, xcalNs),
	} {
		if err := refusedXML(t, xml); !strings.Contains(err.Error(), undeclaredPrefix) {
			t.Errorf("%s: got %v", xml, err)
		}
	}
	// A declaration of the element itself binds the prefix, wherever it comes in the start tag;
	// one with the `xml` prefix needs no declaration.
	if got, want := readXMimeDir(t, fmt.Sprintf(
		`<icalendar xmlns="%s" a:kind="x" xmlns:a="urn:y" xml:lang="nl"><vcalendar/></icalendar>`, xcalNs)),
		"BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestADeclarationThatXMLForbidsIsRefused(t *testing.T) {
	for _, declaration := range []string{
		`xmlns:xml="urn:x"`,
		`xmlns:xmlns="urn:x"`,
		fmt.Sprintf(`xmlns:a="%s"`, xmlNs),
		`xmlns:a="http://www.w3.org/2000/xmlns/"`,
		// The names may be written with references: that does not change what they are.
		`xmlns:a="http://www.w3.org/XML/1998/&#110;amespace"`,
		`xmlns:xml="http://www.w3.org/XML/1998/&#110;amespace2"`,
	} {
		xml := fmt.Sprintf(`<icalendar xmlns="%s" %s><vcalendar/></icalendar>`, xcalNs, declaration)
		if err := refusedXML(t, xml); !strings.Contains(err.Error(), reservedPrefix) {
			t.Errorf("%s: got %v", declaration, err)
		}
	}
	if err := refusedXML(t, fmt.Sprintf(`<icalendar xmlns="%s"><vcalendar xmlns="%s"/></icalendar>`, xcalNs, xmlNs)); !strings.Contains(err.Error(), reservedPrefix) {
		t.Errorf("default xmlns=%s: got %v", xmlNs, err)
	}
	// Declared with an empty namespace name: PHP's parser refuses that too.
	err := refusedXML(t, fmt.Sprintf(
		`<icalendar xmlns="%s" xmlns:a="%s"><a:vcalendar xmlns:a=""><a:components/></a:vcalendar></icalendar>`, xcalNs, xcalNs))
	if !strings.Contains(err.Error(), emptyNamespace) {
		t.Errorf("got %v", err)
	}
	// Binding the `xml` prefix to its own namespace says nothing new.
	if got, want := readXMimeDir(t, fmt.Sprintf(
		`<icalendar xmlns="%s" xmlns:xml="http://www.w3.org/XML/1998/namespac&#101;"><vcalendar xml:lang="nl"/></icalendar>`, xcalNs)),
		"BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAtMost256NamespaceDeclarationsAreInScope(t *testing.T) {
	declared := func(from, count int) string {
		var b strings.Builder
		for i := from; i < from+count; i++ {
			fmt.Fprintf(&b, ` xmlns:p%d="urn:x:%d"`, i, i)
		}
		return b.String()
	}
	verdict := func(xml string) string {
		switch _, err := vobject.ReadXMLString(xml); {
		case err == nil:
			return "read"
		case errors.Is(err, vobject.ErrLimitExceeded):
			return "limit exceeded"
		default:
			return fmt.Sprintf("another error: %v", err)
		}
	}
	// The default namespace of the root is one of the 256: the root holds 255 with it, and the
	// element inside may add one.
	root := fmt.Sprintf(`<icalendar xmlns="%s"%s>`, xcalNs, declared(1, 254))
	if got := verdict(root + `<vcalendar xmlns:p0="urn:x:0"/></icalendar>`); got != "read" {
		t.Errorf("256 in scope: %s", got)
	}
	if got := verdict(root + `<vcalendar xmlns:p0="urn:x:0" xmlns:p1000="urn:x:1000"/></icalendar>`); got != "limit exceeded" {
		t.Errorf("257 in scope: %s", got)
	}
	// A declaration of the `xml` prefix adds none.
	if got := verdict(fmt.Sprintf(`%s<vcalendar xmlns:xml="%s"/></icalendar>`, root, xmlNs)); got != "read" {
		t.Errorf("with the xml prefix declared: %s", got)
	}
	// An element that closes at once declares for itself only: two of them in a row are each
	// the 256th while they are open.
	if got := verdict(root + `<vcalendar><x xmlns:p0="urn:x:0"/><x xmlns:p1000="urn:x:1000"/></vcalendar></icalendar>`); got != "read" {
		t.Errorf("two siblings: %s", got)
	}
	// Nesting counts the same way: 201 on the root with its default namespace and 55 on one
	// element inside are the most.
	wide := fmt.Sprintf(`<icalendar xmlns="%s"%s>`, xcalNs, declared(1, 200))
	if got := verdict(fmt.Sprintf(`%s<vcalendar%s><p1:x/></vcalendar></icalendar>`, wide, declared(201, 55))); got != "read" {
		t.Errorf("256 nested: %s", got)
	}
	if got := verdict(fmt.Sprintf(`%s<vcalendar%s><p1:x/></vcalendar></icalendar>`, wide, declared(201, 56))); got != "limit exceeded" {
		t.Errorf("257 nested: %s", got)
	}
	// An empty element inside may add one.
	if got := verdict(fmt.Sprintf(`%s<vcalendar%s><p1:x xmlns:p300="urn:x"/></vcalendar></icalendar>`, wide, declared(201, 54))); got != "read" {
		t.Errorf("256 with one on an empty element: %s", got)
	}
	if got := verdict(fmt.Sprintf(`%s<vcalendar%s><p1:x xmlns:p300="urn:x"/></vcalendar></icalendar>`, wide, declared(201, 55))); got != "limit exceeded" {
		t.Errorf("257 with one on an empty element: %s", got)
	}
}

// A `<group>` whose `name` attribute has a prefix is skipped, as PHP's parser skips it: an
// attribute with a prefix is not the `name` of the group.
func TestAGroupWhoseNameAttributeHasAPrefixIsSkipped(t *testing.T) {
	card := "BEGIN:VCARD\r\nVERSION:4.0\r\n"
	if got, want := readXMimeDir(t, fmt.Sprintf(
		`<vcards xmlns="%s" xmlns:p="%s"><vcard><p:group p:name="a"><p:fn><p:text>Jane</p:text></p:fn></p:group></vcard></vcards>`,
		xcardNs, xcardNs)), card+"END:VCARD\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := readXMimeDir(t, fmt.Sprintf(
		`<vcards xmlns="%s"><vcard><group name="a"><fn><text>Jane</text></fn></group></vcard></vcards>`, xcardNs)),
		card+"A.FN:Jane\r\nEND:VCARD\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDuplicateAttributesOnAnElementAreRefused(t *testing.T) {
	for _, attrs := range []string{
		`a="1" a="2"`,
		`xmlns:p="urn:u" xmlns:p="urn:u"`,
		`xmlns="urn:u1" xmlns="urn:u2"`,
		fmt.Sprintf(`xmlns:xml="%s" xmlns:xml="%s"`, xmlNs, xmlNs),
		`xmlns:p="urn:u" xmlns:q="urn:u" p:a="1" q:a="2"`,
		`xmlns:p="urn:u" p:a="1" p:a="2"`,
		`xml:lang="en" xml:lang="nl"`,
	} {
		xcal := fmt.Sprintf(
			`<icalendar xmlns="%s"><vcalendar><properties><summary %s><text>x</text></summary></properties></vcalendar></icalendar>`,
			xcalNs, attrs,
		)
		if err := refusedXML(t, xcal); !strings.Contains(err.Error(), duplicateAttribute) {
			t.Errorf("xCal %s: got %v", attrs, err)
		}
		xcard := fmt.Sprintf(
			`<vcards xmlns="%s"><vcard><fn %s><text>x</text></fn></vcard></vcards>`,
			xcardNs, attrs,
		)
		if err := refusedXML(t, xcard); !strings.Contains(err.Error(), duplicateAttribute) {
			t.Errorf("xCard %s: got %v", attrs, err)
		}
	}
	// Distinct namespaces or unprefixed + prefixed with the same local name are valid XML.
	if got, want := readXMimeDir(t, fmt.Sprintf(
		`<icalendar xmlns="%s"><vcalendar><properties><summary xmlns:p="urn:u1" xmlns:q="urn:u2" a="1" p:a="2" q:a="3"><text>x</text></summary></properties></vcalendar></icalendar>`,
		xcalNs)),
		"BEGIN:VCALENDAR\r\nSUMMARY:x\r\nEND:VCALENDAR\r\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestForeignXMLPropertiesMatchSharedCases(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "prefixed attributes",
			input: fmt.Sprintf(`<icalendar xmlns="%s"><vcalendar><properties><a:note xmlns:a="urn:x" xml:lang="en" a:k="v">hi</a:note></properties></vcalendar></icalendar>`, xcalNs),
			want:  "BEGIN:VCALENDAR\r\nXML:<note xmlns=\"urn:x\" xml:lang=\"en\" xmlns:ns1=\"urn:x\" ns1:k=\"v\">hi</note>\r\nEND:VCALENDAR\r\n",
		},
		{
			name:  "child elements",
			input: fmt.Sprintf(`<icalendar xmlns="%s"><vcalendar><properties><a:note xmlns:a="urn:x"><a:b>hi</a:b></a:note></properties></vcalendar></icalendar>`, xcalNs),
			want:  "BEGIN:VCALENDAR\r\nXML:<note xmlns=\"urn:x\"><b>hi</b></note>\r\nEND:VCALENDAR\r\n",
		},
		{
			name:  "prefixed attributes and children",
			input: fmt.Sprintf(`<icalendar xmlns="%s"><vcalendar><properties><a:summary xmlns:a="urn:x" xml:lang="nl" a:k="v"><a:text>hi</a:text></a:summary></properties></vcalendar></icalendar>`, xcalNs),
			want:  "BEGIN:VCALENDAR\r\nXML:<summary xmlns=\"urn:x\" xml:lang=\"nl\" xmlns:ns1=\"urn:x\" ns1:k=\"v\"><text>\r\n hi</text></summary>\r\nEND:VCALENDAR\r\n",
		},
	}
	for _, tc := range cases {
		if got := readXMimeDir(t, tc.input); got != tc.want {
			t.Errorf("%s:\ngot  %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// A document whose namespace name is 4 MB long, with 100,000 elements in that namespace. The name
// is read once, where it is declared; the elements cost the same as in a short namespace. The
// document is read in under ten seconds.
func TestReadingTimeDoesNotDependOnTheLengthOfANamespaceName(t *testing.T) {
	name := namespaceName(4 * 1024 * 1024)
	xml := fmt.Sprintf(`<icalendar xmlns="%s" xmlns:p="%s"><vcalendar>%s</vcalendar></icalendar>`,
		xcalNs, name, strings.Repeat("<p:x/>", 100_000))
	if len(xml) >= vobject.DefaultMaxInputBytes {
		t.Fatalf("%d bytes", len(xml))
	}
	bestRead(func() time.Duration {
		start := time.Now()
		if _, err := vobject.ReadXMLString(xml); err != nil {
			t.Fatal(err)
		}
		refused := time.Since(start)
		if refused >= 10*time.Second {
			t.Fatalf("the document took %v, the limit is 10s", refused)
		}
		return refused
	})
}

// The time to read grows with the number of elements when each looks its namespace up through the
// most declarations that may be in scope: four times the elements take less than sixteen times as
// long.
func TestReadingTimeGrowsThroughTheDeclarationsInScope(t *testing.T) {
	var head strings.Builder
	fmt.Fprintf(&head, `<icalendar xmlns="%s"`, xcalNs)
	for i := 1; i <= 255; i++ {
		fmt.Fprintf(&head, ` xmlns:p%d="urn:x:%d"`, i, i)
	}
	head.WriteString(`><vcalendar>`)
	read := func(elements int) time.Duration {
		xml := head.String() + strings.Repeat("<p1:x/>", elements) + `</vcalendar></icalendar>`
		return bestRead(func() time.Duration {
			start := time.Now()
			if _, err := vobject.ReadXMLString(xml); err != nil {
				t.Fatal(err)
			}
			return time.Since(start)
		})
	}
	read(2_000)
	small, large := read(20_000), read(80_000)
	t.Logf("20,000 elements in %v, 80,000 in %v", small, large)
	if float64(large) >= 16*float64(small) {
		t.Fatalf("four times the elements took %v against %v", large, small)
	}
}

// A comment, an instruction or a CDATA section that never ends: 500,000 openings are each refused
// in under ten seconds.
func TestReadingTimeWhenAConstructNeverEnds(t *testing.T) {
	for _, opening := range []string{"<!--", "<?p ", "<![CDATA["} {
		xml := `<icalendar><vcalendar>` + strings.Repeat(opening, 500_000)
		bestRead(func() time.Duration {
			start := time.Now()
			if _, err := vobject.ReadXMLString(xml); err == nil {
				t.Fatalf("%q never ends: the document is read", opening)
			}
			refused := time.Since(start)
			if refused >= 10*time.Second {
				t.Fatalf("%q: 500,000 openings took %v, the limit is 10s", opening, refused)
			}
			return refused
		})
	}
}

// Two prefixes bound to one namespace name of 1 MB each, and on every element 64 attributes, half
// in each namespace: four times the elements take less than sixteen times as long.
func TestReadingTimeWithTwoLongNamesAndManyAttributes(t *testing.T) {
	var attributes strings.Builder
	for i := range 64 {
		if i%2 == 0 {
			fmt.Fprintf(&attributes, ` p:a%d="v"`, i)
		} else {
			fmt.Fprintf(&attributes, ` q:a%d="v"`, i)
		}
	}
	element := `<e` + attributes.String() + `/>`
	read := func(elements int) time.Duration {
		xml := fmt.Sprintf(`<icalendar xmlns="%s" xmlns:p="%s" xmlns:q="%s"><vcalendar>%s</vcalendar></icalendar>`,
			xcalNs, namespaceName(1024*1024), namespaceName(1024*1024), strings.Repeat(element, elements))
		if len(xml) >= vobject.DefaultMaxInputBytes {
			t.Fatalf("%d bytes", len(xml))
		}
		return bestRead(func() time.Duration {
			start := time.Now()
			if _, err := vobject.ReadXMLString(xml); err != nil {
				t.Fatal(err)
			}
			return time.Since(start)
		})
	}
	read(500)
	small, large := read(2_000), read(8_000)
	t.Logf("2,000 elements in %v, 8,000 in %v", small, large)
	if float64(large) >= 16*float64(small) {
		t.Fatalf("four times the elements took %v against %v", large, small)
	}
}

// Elements with 128 attributes each, half of them with a prefix: four times the elements take less
// than sixteen times as long.
func TestReadingTimeGrowsWithTheAttributesOfTheElements(t *testing.T) {
	var attributes strings.Builder
	for i := range 128 {
		if i%2 == 0 {
			fmt.Fprintf(&attributes, ` a%d="v%d"`, i, i)
		} else {
			fmt.Fprintf(&attributes, ` p:b%d="v%d"`, i, i)
		}
	}
	element := `<e` + attributes.String() + `/>`
	read := func(elements int) time.Duration {
		xml := fmt.Sprintf(`<icalendar xmlns="%s" xmlns:p="urn:x"><vcalendar>%s</vcalendar></icalendar>`,
			xcalNs, strings.Repeat(element, elements))
		return bestRead(func() time.Duration {
			start := time.Now()
			if _, err := vobject.ReadXMLString(xml); err != nil {
				t.Fatal(err)
			}
			return time.Since(start)
		})
	}
	read(100)
	small, large := read(500), read(2_000)
	t.Logf("500 elements in %v, 2,000 in %v", small, large)
	if float64(large) >= 16*float64(small) {
		t.Fatalf("four times the elements took %v against %v", large, small)
	}
}

// A foreign element (it becomes an `XML` property) with attributes in nine namespaces of 500 KB
// each. The namespaces are compared by what they are and never by the bytes of their names: the
// document is read in under ten seconds.
func TestReadingTimeWithAttributesInManyLongNamespaces(t *testing.T) {
	name := namespaceName(500 * 1024)
	var xml strings.Builder
	fmt.Fprintf(&xml, `<icalendar xmlns="%s"><vcalendar><properties><a0:x`, xcalNs)
	for i := range 9 {
		fmt.Fprintf(&xml, ` xmlns:a%d="%s"`, i, name+string(rune('a'+i)))
	}
	for i := range 60_000 {
		fmt.Fprintf(&xml, ` a%d:k%d=""`, i%9, i)
	}
	xml.WriteString(`/></properties></vcalendar></icalendar>`)
	if xml.Len() >= vobject.DefaultMaxInputBytes {
		t.Fatalf("%d bytes", xml.Len())
	}
	bestRead(func() time.Duration {
		start := time.Now()
		if _, err := vobject.ReadXMLString(xml.String()); err != nil {
			t.Fatal(err)
		}
		elapsed := time.Since(start)
		if elapsed >= 10*time.Second {
			t.Fatalf("the document took %v, the limit is 10s", elapsed)
		}
		return elapsed
	})
}
