package szamlazzhu_test

import (
	"errors"
	"strings"
	"testing"

	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"github.com/netipar/szamlazzhu-go"
)

// generate creates an invoice in an application whose requests get the given
// answer.
func generate(t *testing.T, answer httpclienttest.Answer, with ...laraveltest.Option) (*szamlazzhu.InvoiceResponse, error) {
	t.Helper()

	app := newApp(t, with...)
	fakeAgent(app, answer)

	return szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{})
}

func xmlResponses() laraveltest.Option { return env("SZAMLAZZHU_RESPONSE_TYPE", "2") }

func TestATextResponseGivesTheNumberTheTotalsAndThePDF(t *testing.T) {
	t.Parallel()

	invoice := must(generate(t, created()))(t)

	assertEqual(t, "the number", invoice.Number, "E-TESZT-2026-001")
	assertEqual(t, "the ID", invoice.ID, 123456789)
	assertTotal(t, "the net total", invoice.NetTotal, "20000")
	assertTotal(t, "the gross total", invoice.GrossTotal, "25400")
	assertTotal(t, "the receivables", invoice.Receivables, "25400")
	assertEqual(t, "the buyer's account URL", invoice.BuyerAccountURL, "https://www.szamlazz.hu/szamla/")
	assertEqual(t, "the PDF", string(invoice.PDF), pdf)
	assertEqual(t, "whether the notification failed", invoice.NotificationFailed, false)
}

func TestThePDFIsLeftOutWhenTheDownloadIsOff(t *testing.T) {
	t.Parallel()

	invoice := must(generate(t, created(), env("SZAMLAZZHU_DOWNLOAD_PDF", "false")))(t)

	assertEqual(t, "the number", invoice.Number, "E-TESZT-2026-001")
	assertEqual(t, "the PDF", string(invoice.PDF), "")
}

func TestATextBodyIsNotTakenForAPDF(t *testing.T) {
	t.Parallel()

	invoice := must(generate(t, httpclienttest.Text("xmlagentresponse=DONE;E-TESZT-2026-001").
		WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001").
		WithHeader("Content-Type", "text/plain")))(t)

	assertEqual(t, "the PDF", string(invoice.PDF), "")
	if invoice.NetTotal != nil {
		t.Errorf("the net total is %v, want none", invoice.NetTotal)
	}
}

func TestAnXMLResponseHoldsThePDFAsBase64Text(t *testing.T) {
	t.Parallel()

	// szamlazz.hu breaks the base64 text into lines.
	invoice := must(generate(t, xmlAnswer(`<?xml version="1.0" encoding="UTF-8"?>
<xmlszamlavalasz xmlns="http://www.szamlazz.hu/xmlszamlavalasz">
  <sikeres>true</sikeres>
  <szamlaszam>E-TESZT-2026-001</szamlaszam>
  <pdf>JVBERi0x
LjQgZmFrZQ==</pdf>
</xmlszamlavalasz>`).WithHeader("szlahu_bruttovegosszeg", "25400"), xmlResponses()))(t)

	assertEqual(t, "the number", invoice.Number, "E-TESZT-2026-001")
	assertTotal(t, "the gross total", invoice.GrossTotal, "25400")
	assertEqual(t, "the PDF", string(invoice.PDF), pdf)
}

func TestAnUnreadableXMLResponseIsRefused(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"an element left open":    "<xmlszamlavalasz><sikeres>true",
		"text and no document":    "xmlagentresponse=DONE",
		"text after the root":     "<xmlszamlavalasz/>trailing",
		"two root elements":       "<xmlszamlavalasz/><xmlszamlavalasz/>",
		"a PDF that isn't base64": "<xmlszamlavalasz><pdf>%%%</pdf></xmlszamlavalasz>",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := generate(t, xmlAnswer(body).WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001"), xmlResponses())
			if _, ok := errors.AsType[*szamlazzhu.ResponseXMLError](err); !ok || !strings.HasPrefix(err.Error(), "A válasz XML feldolgozása sikertelen: ") {
				t.Errorf("got the error %v, want a ResponseXMLError", err)
			}
		})
	}
}

func TestAnUnreadableAnswerToAQueryIsRefused(t *testing.T) {
	t.Parallel()

	for name, call := range map[string]func(client *szamlazzhu.Client, app *laraveltest.Client) error{
		"InvoiceData": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.InvoiceData(app.Context(), szamlazzhu.Number("E-TESZT-2026-001"))
			return err
		},
		"ReceiptData": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.ReceiptData(app.Context(), szamlazzhu.Number("NYGTA-2026-001"))
			return err
		},
		"Taxpayer": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.Taxpayer(app.Context(), "12345678")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := newApp(t)
			fakeAgent(app, httpclienttest.NewSequence(xmlAnswer("<answer><open>"), httpclienttest.Status(200)))
			client := szamlazzhu.From(app.Context())

			if _, ok := errors.AsType[*szamlazzhu.ResponseXMLError](call(client, app)); !ok {
				t.Error("an unreadable answer didn't fail with a ResponseXMLError")
			}
			if err := call(client, app); !errors.Is(err, szamlazzhu.ErrEmptyResponse) {
				t.Errorf("an empty answer failed with %v, want ErrEmptyResponse", err)
			}
		})
	}
}

// szamlazz.hu percent-encodes its headers, but not every answer follows that.
func TestAMessageThatIsNotEncodedStaysAsItIs(t *testing.T) {
	t.Parallel()

	_, err := generate(t, httpclienttest.Text("xmlagentresponse=ERROR").
		WithHeader("szlahu_error_code", "57").
		WithHeader("szlahu_error", "50%+kedvezm%C3%A9ny+%zz+%C3"))

	assertRefused(t, err, 57, "Agent hiba: [57], 50% kedvezmény %zz \uFFFD")
}

// Every request must fail with the Számla Agent's error, wherever the answer
// carries it.
func TestARefusedRequestFailsWithTheAgentError(t *testing.T) {
	t.Parallel()

	inBody := "Agent hiba: [7], Hiányzó adat: számla xml (ismeretlen számlaszám)."

	for name, call := range map[string]func(client *szamlazzhu.Client, app *laraveltest.Client) error{
		"GenerateInvoice": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.GenerateInvoice(app.Context(), szamlazzhu.Invoice{})
			return err
		},
		"GenerateReverseInvoice": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.GenerateReverseInvoice(app.Context(), szamlazzhu.ReverseInvoice{})
			return err
		},
		"PayInvoice": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.PayInvoice(app.Context(), szamlazzhu.InvoicePayment{})
			return err
		},
		"DeleteProforma": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			return client.DeleteProforma(app.Context(), szamlazzhu.Number("D-TESZT-1"))
		},
		"InvoiceData": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.InvoiceData(app.Context(), szamlazzhu.Number("NO-SUCH-INVOICE"))
			return err
		},
		"InvoicePDF": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.InvoicePDF(app.Context(), szamlazzhu.Number("NO-SUCH-INVOICE"))
			return err
		},
	} {
		for responses, with := range map[string]laraveltest.Option{"text": env(), "XML": xmlResponses()} {
			t.Run(name+" with "+responses+" responses", func(t *testing.T) {
				t.Parallel()

				app := newApp(t, with)
				fakeAgent(app, httpclienttest.NewSequence(refused(), xmlAnswer(refusedInBody)))
				client := szamlazzhu.From(app.Context())

				assertRefused(t, call(client, app), 57, "Agent hiba: [57], Hiányzó adat")
				assertRefused(t, call(client, app), 7, inBody)
			})
		}
	}
}

func TestARefusalWithoutAReasonStillFails(t *testing.T) {
	t.Parallel()

	_, err := generate(t, xmlAnswer("<xmlszamlavalasz><sikeres>false</sikeres></xmlszamlavalasz>"), xmlResponses())

	assertRefused(t, err, 0, "Agent hiba: [], A Számla Agent elutasította a kérést")
}

func TestAFailedNotificationDoesNotFailTheCreatedInvoice(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		answer httpclienttest.Response
		with   laraveltest.Option
	}{
		"in the headers": {
			created().WithHeader("szlahu_error_code", "56").WithHeader("szlahu_error", "Az+%C3%A9rtes%C3%ADt%C5%91+nem+ment+ki"),
			env(),
		},
		"in the body": {
			xmlAnswer(`<xmlszamlavalasz>
  <sikeres>false</sikeres>
  <hibakod>56</hibakod>
  <hibauzenet>Az értesítő nem ment ki</hibauzenet>
  <szamlaszam>E-TESZT-2026-001</szamlaszam>
</xmlszamlavalasz>`),
			xmlResponses(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			invoice := must(generate(t, test.answer, test.with))(t)
			assertEqual(t, "the number", invoice.Number, "E-TESZT-2026-001")
			assertEqual(t, "whether the notification failed", invoice.NotificationFailed, true)
		})
	}
}

func TestAnAnswerThatIsNotTheAgentsIsRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		answer httpclienttest.Response
		want   error
	}{
		"maintenance":               {created().WithHeader("szlahu_down", "true"), szamlazzhu.ErrSystemDown},
		"no body":                   {created().WithBody(nil), szamlazzhu.ErrEmptyResponse},
		"none of the headers":       {httpclienttest.Text("<html>Bad Gateway</html>"), szamlazzhu.ErrInvalidResponse},
		"an error page of a server": {httpclienttest.Text("Bad Gateway").WithStatus(502), szamlazzhu.ErrInvalidResponse},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := generate(t, test.answer); !errors.Is(err, test.want) {
				t.Errorf("got the error %v, want %v", err, test.want)
			}
		})
	}
}

// A server in between, such as a proxy, may answer in the Számla Agent's place.
// No request may take its answer for a success.
func TestTheAnswerOfAnotherServerIsNeverASuccess(t *testing.T) {
	t.Parallel()

	const page = `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><body><p>Bad Gateway</p></body></html>`

	for name, call := range map[string]func(client *szamlazzhu.Client, app *laraveltest.Client) error{
		"GenerateInvoice": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.GenerateInvoice(app.Context(), szamlazzhu.Invoice{})
			return err
		},
		"PayInvoice": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.PayInvoice(app.Context(), szamlazzhu.InvoicePayment{})
			return err
		},
		"DeleteProforma": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			return client.DeleteProforma(app.Context(), szamlazzhu.Number("D-TESZT-1"))
		},
		"InvoiceData": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.InvoiceData(app.Context(), szamlazzhu.Number("E-TESZT-2026-001"))
			return err
		},
		"InvoicePDF": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.InvoicePDF(app.Context(), szamlazzhu.Number("E-TESZT-2026-001"))
			return err
		},
		"GenerateReceipt": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.GenerateReceipt(app.Context(), szamlazzhu.Receipt{})
			return err
		},
		"Taxpayer": func(client *szamlazzhu.Client, app *laraveltest.Client) error {
			_, err := client.Taxpayer(app.Context(), "12345678")
			return err
		},
	} {
		for responses, with := range map[string]laraveltest.Option{"text": env(), "XML": xmlResponses()} {
			t.Run(name+" with "+responses+" responses", func(t *testing.T) {
				t.Parallel()

				app := newApp(t, with)
				fakeAgent(app, httpclienttest.NewSequence(xmlAnswer(page), xmlAnswer(page).WithStatus(502), httpclienttest.Text("Bad Gateway").WithStatus(502)))
				client := szamlazzhu.From(app.Context())

				for range 2 {
					if err := call(client, app); !errors.Is(err, szamlazzhu.ErrInvalidResponse) {
						t.Errorf("a page failed with %v, want ErrInvalidResponse", err)
					}
				}
				if err := call(client, app); err == nil {
					t.Error("a line of text passed as a success")
				}
			})
		}
	}
}

// A receipt request and a taxpayer query carry their errors in a document of
// their own, but may be refused as any other request.
func TestAQueryOfItsOwnFormFailsWithTheAgentErrorToo(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	fakeAgent(app, httpclienttest.NewSequence(refused(), refused(), xmlAnswer(refusedInBody), xmlAnswer("<xmlnyugtavalasz><sikeres>false</sikeres></xmlnyugtavalasz>")))
	client := szamlazzhu.From(app.Context())

	_, err := client.ReceiptData(app.Context(), szamlazzhu.Number("NYGTA-2026-001"))
	assertRefused(t, err, 57, "Agent hiba: [57], Hiányzó adat")
	_, err = client.Taxpayer(app.Context(), "12345678")
	assertRefused(t, err, 57, "Agent hiba: [57], Hiányzó adat")
	_, err = client.Taxpayer(app.Context(), "12345678")
	assertRefused(t, err, 7, "Agent hiba: [7], Hiányzó adat: számla xml (ismeretlen számlaszám).")
	_, err = client.ReceiptData(app.Context(), szamlazzhu.Number("NYGTA-2026-001"))
	assertRefused(t, err, 0, "Agent hiba: [], A Számla Agent elutasította a kérést")
}

func TestAFailedConnectionIsReported(t *testing.T) {
	t.Parallel()

	_, err := generate(t, httpclienttest.FailedConnection())

	if !strings.HasPrefix(err.Error(), "Sikertelen kapcsolódás - ") {
		t.Errorf("got the error %v, want one about the connection", err)
	}
	// The HTTP client's error tells whether it was a timeout.
	if _, ok := errors.AsType[*httpclient.ConnectionError](err); !ok {
		t.Errorf("got the error %v, want it to wrap the HTTP client's", err)
	}
}
