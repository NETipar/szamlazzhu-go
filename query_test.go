package szamlazzhu_test

import (
	"errors"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/netipar/szamlazzhu-go"
)

const (
	dataField = "action-szamla_agent_xml"
	pdfField  = "action-szamla_agent_pdf"
)

// invoiceXML is the data of an invoice, shortened, as the Számla Agent answers a
// data query.
const invoiceXML = `<?xml version="1.0" encoding="UTF-8"?>
<szamla xmlns="http://www.szamlazz.hu/szamla">
  <alap>
    <szamlaszam>E-TESZT-2026-001</szamlaszam>
  </alap>
</szamla>`

// invoiceXMLWithPDF is the same data with the invoice's PDF.
const invoiceXMLWithPDF = `<?xml version="1.0" encoding="UTF-8"?>
<szamla xmlns="http://www.szamlazz.hu/szamla">
  <alap>
    <szamlaszam>E-TESZT-2026-001</szamlaszam>
  </alap>
  <pdf>` + pdfBase64 + `</pdf>
</szamla>`

func TestTheDataOfAnInvoiceIsAskedAsThePHPPackageAsksIt(t *testing.T) {
	t.Parallel()

	for fixture, invoice := range map[string]szamlazzhu.InvoiceLookup{
		"invoice_data_by_number":       szamlazzhu.Number("E-TESZT-2026-001"),
		"invoice_data_by_order_number": szamlazzhu.OrderNumber("ORDER-1"),
		"invoice_data_by_external_id":  szamlazzhu.ExternalID("EXT-1"),
	} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()

			app := newApp(t)
			agent := fakeAgent(app, xmlAnswer(invoiceXML))
			data := must(szamlazzhu.From(app.Context()).InvoiceData(app.Context(), invoice))(t)

			assertSentAs(t, agent, dataField, fixture)
			assertEqual(t, "the number", data.Number, "E-TESZT-2026-001")
			assertEqual(t, "the XML", string(data.XML), invoiceXML)
			assertEqual(t, "the PDF", string(data.PDF), "")
		})
	}
}

func TestThePDFComesWithTheDataWhenItIsAskedFor(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, xmlAnswer(invoiceXMLWithPDF))
	data := must(szamlazzhu.From(app.Context()).InvoiceDataWithPDF(app.Context(), szamlazzhu.Number("E-TESZT-2026-001")))(t)

	assertSentAs(t, agent, dataField, "invoice_data_with_pdf")
	assertEqual(t, "the PDF", string(data.PDF), pdf)
}

func TestThePDFOfAnInvoiceIsAskedAsThePHPPackageAsksIt(t *testing.T) {
	t.Parallel()

	for fixture, invoice := range map[string]szamlazzhu.InvoiceLookup{
		"invoice_pdf_by_number":       szamlazzhu.Number("E-TESZT-2026-001"),
		"invoice_pdf_by_order_number": szamlazzhu.OrderNumber("ORDER-1"),
		"invoice_pdf_by_external_id":  szamlazzhu.ExternalID("EXT-1"),
	} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()

			// The PDF comes back even when the settings turn the downloads off.
			app := newApp(t, env("SZAMLAZZHU_DOWNLOAD_PDF", "false"))
			agent := fakeAgent(app, created())
			invoice := must(szamlazzhu.From(app.Context()).InvoicePDF(app.Context(), invoice))(t)

			assertSentAs(t, agent, pdfField, fixture)
			assertEqual(t, "the PDF", string(invoice.PDF), pdf)
		})
	}
}

func TestThePDFOfAnInvoiceComesInAnXMLAnswerToo(t *testing.T) {
	t.Parallel()

	app := newApp(t, env("SZAMLAZZHU_RESPONSE_TYPE", "2"))
	agent := fakeAgent(app, xmlAnswer(invoiceXMLWithPDF))
	invoice := must(szamlazzhu.From(app.Context()).InvoicePDF(app.Context(), szamlazzhu.Number("E-TESZT-2026-001")))(t)

	assertSentAs(t, agent, pdfField, "invoice_pdf_xml_response")
	assertEqual(t, "the PDF", string(invoice.PDF), pdf)
}

func TestAnEmptyExternalIDIsNotSent(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	client := szamlazzhu.From(app.Context())

	if _, err := client.InvoiceData(app.Context(), szamlazzhu.ExternalID("  ")); !errors.Is(err, szamlazzhu.ErrExternalIDEmpty) {
		t.Errorf("the data query failed with %v, want ErrExternalIDEmpty", err)
	}
	if _, err := client.InvoicePDF(app.Context(), szamlazzhu.ExternalID("")); !errors.Is(err, szamlazzhu.ErrExternalIDEmpty) {
		t.Errorf("the PDF query failed with %v, want ErrExternalIDEmpty", err)
	}
	agent.AssertNothingSent()
}

const (
	notValidTaxpayerXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<QueryTaxpayerResponse>
  <header>
    <requestId>131450_test123</requestId>
    <timestamp>2026-02-09T23:13:59.570Z</timestamp>
    <requestVersion>3.0</requestVersion>
    <headerVersion>1.0</headerVersion>
  </header>
  <result>
    <funcCode>OK</funcCode>
  </result>
  <taxpayerValidity>false</taxpayerValidity>
</QueryTaxpayerResponse>`
	// validTaxpayerXML has the namespaces the tax authority uses.
	validTaxpayerXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<ns2:QueryTaxpayerResponse xmlns="http://schemas.nav.gov.hu/NTCA/1.0/common" xmlns:ns2="http://schemas.nav.gov.hu/OSA/3.0/api" xmlns:ns3="http://schemas.nav.gov.hu/OSA/3.0/base">
  <header>
    <requestId>131450_test124</requestId>
  </header>
  <result>
    <funcCode>OK</funcCode>
  </result>
  <ns2:taxpayerValidity>true</ns2:taxpayerValidity>
  <ns2:taxpayerData>
    <ns2:taxpayerName>Teszt Kft.</ns2:taxpayerName>
  </ns2:taxpayerData>
</ns2:QueryTaxpayerResponse>`
	refusedTaxpayerXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<QueryTaxpayerResponse>
  <result>
    <funcCode>ERROR</funcCode>
    <errorCode>INVALID_REQUEST</errorCode>
    <message>Hibás kérés</message>
  </result>
</QueryTaxpayerResponse>`
)

func askTaxpayer(t *testing.T, app *laraveltest.Client, taxNumber string) (*szamlazzhu.TaxpayerResponse, error) {
	t.Helper()

	return szamlazzhu.From(app.Context()).Taxpayer(app.Context(), taxNumber)
}

func TestATaxpayerIsAskedAsThePHPPackageAsksIt(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, xmlAnswer(notValidTaxpayerXML))
	// Only the first eight characters of the tax number go to the Számla Agent.
	taxpayer := must(askTaxpayer(t, app, "12345678-1-42"))(t)

	assertSentAs(t, agent, "action-szamla_agent_taxpayer", "taxpayer")
	assertEqual(t, "the validity", taxpayer.Valid, false)
	assertEqual(t, "whether there is data", taxpayer.HasData, false)
	assertEqual(t, "the request ID", taxpayer.RequestID, "131450_test123")
	assertEqual(t, "the timestamp", taxpayer.Timestamp, "2026-02-09T23:13:59.570Z")
	assertEqual(t, "the request version", taxpayer.RequestVersion, "3.0")
	assertEqual(t, "the XML", string(taxpayer.XML), notValidTaxpayerXML)
}

func TestAValidTaxpayerComesWithItsDataWhateverTheNamespaces(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	fakeAgent(app, xmlAnswer(validTaxpayerXML))
	taxpayer := must(askTaxpayer(t, app, "12345678"))(t)

	assertEqual(t, "the validity", taxpayer.Valid, true)
	assertEqual(t, "whether there is data", taxpayer.HasData, true)
	assertEqual(t, "the request ID", taxpayer.RequestID, "131450_test124")
}

func TestARefusedTaxpayerQueryFailsWithTheErrorOfTheAnswer(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	fakeAgent(app, xmlAnswer(refusedTaxpayerXML))
	_, err := askTaxpayer(t, app, "12345678")

	refusal, ok := errors.AsType[*szamlazzhu.TaxpayerError](err)
	if !ok || refusal.Code != "INVALID_REQUEST" || err.Error() != "Agent hiba: [INVALID_REQUEST], Hibás kérés" {
		t.Errorf("got the error %v, want the one of the answer", err)
	}
}

// A tax number shorter than eight characters is the Számla Agent's to refuse.
func TestAShortTaxNumberIsSentAsItIs(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	fakeAgent(app, xmlAnswer(refusedTaxpayerXML))
	if _, err := askTaxpayer(t, app, "123"); err == nil {
		t.Error("the query succeeded, want the refusal of the answer")
	}
}
