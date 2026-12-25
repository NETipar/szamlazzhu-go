package szamlazzhu_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"github.com/netipar/szamlazzhu-go"
)

const (
	// apiKey is the API key of the fixtures.
	apiKey = "test-api-key"
	// pdf is what the fake answers send as the PDF of a document, and pdfBase64
	// is its base64 text.
	pdf       = "%PDF-1.4 fake"
	pdfBase64 = "JVBERi0xLjQgZmFrZQ=="
)

// refusedInBody is the answer to a request that the Számla Agent refuses in the
// body alone, as it does with a query.
const refusedInBody = `<?xml version="1.0" encoding="UTF-8"?>
<xmlszamlavalasz xmlns="http://www.szamlazz.hu/xmlszamlavalasz">
  <sikeres>false</sikeres>
  <hibakod>7</hibakod>
  <hibauzenet><![CDATA[Hiányzó adat: számla xml (ismeretlen számlaszám).]]></hibauzenet>
</xmlszamlavalasz>`

// newApp returns an application with the package installed. It stores no PDF, so
// only the tests about storing, which fake the disk, write files.
func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{env("SZAMLAZZHU_API_KEY", apiKey, "SZAMLAZZHU_SAVE_PDF", "false")}, with...)

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{szamlazzhu.New()}}, with...)
}

// env sets environment variables, given as names followed by their values.
func env(pairs ...string) laraveltest.Option {
	vars := map[string]string{}
	for pair := range slices.Chunk(pairs, 2) {
		vars[pair[0]] = pair[1]
	}

	return laraveltest.Env(vars)
}

// configured installs the package with changed settings.
func configured(configure func(cfg *szamlazzhu.Config)) laraveltest.Option {
	return laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Packages = []laravel.Package{szamlazzhu.New(configure)}
	})
}

// fakeAgent answers every request to szamlazz.hu, and fails any other.
func fakeAgent(app *laraveltest.Client, answer httpclienttest.Answer) *httpclienttest.Fake {
	return httpclienttest.New(app).Respond("www.szamlazz.hu/*", answer).PreventStrayRequests()
}

// created is the text answer to a created invoice: its details in the headers
// and its PDF as the body.
func created() httpclienttest.Response {
	return httpclienttest.Text(pdf).
		WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001").
		WithHeader("szlahu_id", "123456789").
		WithHeader("szlahu_nettovegosszeg", "20000").
		WithHeader("szlahu_bruttovegosszeg", "25400").
		WithHeader("szlahu_kintlevoseg", "25400").
		WithHeader("szlahu_vevoifiokurl", "https%3A%2F%2Fwww.szamlazz.hu%2Fszamla%2F").
		WithHeader("Content-Type", "application/pdf")
}

// createdWithSession is an answer that starts a session, as szamlazz.hu does on
// the first request.
func createdWithSession() httpclienttest.Response {
	return created().WithHeader("Set-Cookie", "JSESSIONID=session-from-api; Path=/; Secure; HttpOnly")
}

// refused is the answer to a refused request: the error in the headers, with a
// text body.
func refused() httpclienttest.Response {
	return httpclienttest.Text("xmlagentresponse=ERROR").
		WithHeader("szlahu_error_code", "57").
		WithHeader("szlahu_error", "Hi%C3%A1nyz%C3%B3+adat")
}

// xmlAnswer is an answer with an XML body and none of the Agent's headers.
func xmlAnswer(body string) httpclienttest.Response {
	return httpclienttest.Text(body).WithHeader("Content-Type", "application/xml")
}

// assertRefused checks for the error of an answer, by its code and its text.
func assertRefused(t *testing.T, err error, code int, message string) {
	t.Helper()

	refusal, ok := errors.AsType[*szamlazzhu.AgentError](err)
	if !ok {
		t.Fatalf("got the error %v, want an AgentError", err)
	}
	if refusal.Code != code || err.Error() != message {
		t.Errorf("got the refusal %d, %q; want %d, %q", refusal.Code, err, code, message)
	}
}

// assertEqual checks a value.
func assertEqual[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()

	if got != want {
		t.Errorf("%s is %v, want %v", name, got, want)
	}
}

// assertTotal checks an amount of an answer.
func assertTotal(t *testing.T, name string, got *numeric.Decimal, want string) {
	t.Helper()

	if got == nil || !got.Equal(decimal(want)) {
		t.Errorf("%s is %v, want %s", name, got, want)
	}
}

// must returns value, or fails the test with err.
func must[T any](value T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}

		return value
	}
}

func whole(n int64) numeric.Decimal { return numeric.FromInt(n) }

func decimal(text string) numeric.Decimal { return numeric.MustParse(text) }

// day returns a day of February 2026, the month of the fixtures.
func day(day int) date.Date { return date.Date{Year: 2026, Month: 2, Day: day} }

// sentXML returns the request document of the only request sent, after checking
// that the Számla Agent finds it in the given form field.
func sentXML(t *testing.T, agent *httpclienttest.Fake, field string) string {
	t.Helper()

	sent := agent.Sent()
	if len(sent) != 1 || len(sent[0].Files) == 0 {
		t.Fatalf("got %d requests, want one with a document", len(sent))
	}
	file := sent[0].Files[0]
	assertEqual(t, "the form field", file.Field, field)
	assertEqual(t, "the file name", file.Name, field+".xml")

	return string(file.Contents)
}

// assertSentAs checks that the only request sent is the one the PHP package
// sends for the same document: the fixture of the given name.
func assertSentAs(t *testing.T, agent *httpclienttest.Fake, field, fixture string) {
	t.Helper()

	reference, err := os.ReadFile(filepath.Join("testdata", "requests", fixture+".xml"))
	if err != nil {
		t.Fatal(err)
	}
	document := sentXML(t, agent, field)
	got, want := outline(t, document), outline(t, string(reference))
	if !slices.Equal(got, want) {
		t.Errorf("the request differs from %s.xml\n got: %s\nwant: %s", fixture, strings.Join(got, "\n      "), strings.Join(want, "\n      "))
	}
}

// outline returns the document as one line for each element and attribute, in
// document order. Neither the indentation nor the choice between CDATA and
// escaped text shows in it.
func outline(t *testing.T, document string) []string {
	t.Helper()

	type element struct {
		line     int
		text     string
		children bool
	}
	var lines, path []string
	var open []element

	decoder := xml.NewDecoder(strings.NewReader(document))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return lines
		}
		if err != nil {
			t.Fatalf("the document isn't well-formed: %v\n%s", err, document)
		}

		switch token := token.(type) {
		case xml.StartElement:
			if len(open) > 0 {
				open[len(open)-1].children = true
			}
			path = append(path, token.Name.Local)
			name := "/" + strings.Join(path, "/")
			open = append(open, element{line: len(lines)})
			lines = append(lines, name+" {"+token.Name.Space+"}")
			for _, attribute := range token.Attr {
				lines = append(lines, name+" @{"+attribute.Name.Space+"}"+attribute.Name.Local+" = "+attribute.Value)
			}
		case xml.EndElement:
			closed := open[len(open)-1]
			if !closed.children {
				lines[closed.line] += " = " + closed.text
			}
			open, path = open[:len(open)-1], path[:len(path)-1]
		case xml.CharData:
			if len(open) > 0 {
				open[len(open)-1].text += string(bytes.Clone(token))
			}
		}
	}
}
