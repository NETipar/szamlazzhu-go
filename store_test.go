package szamlazzhu_test

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"github.com/netipar/szamlazzhu-go"
)

// pdfPath is where the PDF of the invoice of [created] is stored by default.
const pdfPath = "szamlazzhu/pdf/E-TESZT-2026-001.pdf"

// newStoringApp returns an application with the package's own settings about
// storing, whose local and public disks are temporary.
func newStoringApp(t *testing.T, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return newApp(t, append([]laraveltest.Option{laraveltest.FakeDisk("local", "public"), env("SZAMLAZZHU_SAVE_PDF", "")}, with...)...)
}

func TestThePDFOfACreatedInvoiceIsStoredByDefault(t *testing.T) {
	t.Parallel()

	app := newStoringApp(t)
	fakeAgent(app, created())
	invoice := must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	assertEqual(t, "the stored path", invoice.StoredPDF, pdfPath)
	app.Disk("local").AssertContents(pdfPath, pdf)
}

func TestTheSettingsTellWhereAndWhetherThePDFIsStored(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		with []laraveltest.Option
		disk string
		want string
	}{
		"storing is off":    {with: []laraveltest.Option{env("SZAMLAZZHU_SAVE_PDF", "false")}, disk: "local"},
		"downloads are off": {with: []laraveltest.Option{env("SZAMLAZZHU_DOWNLOAD_PDF", "false")}, disk: "local"},
		"another disk and directory": {
			with: []laraveltest.Option{
				env("SZAMLAZZHU_STORAGE_DISK", "public"),
				configured(func(cfg *szamlazzhu.Config) { cfg.StoragePDFPath = "invoices/" }),
			},
			disk: "public",
			want: "invoices/E-TESZT-2026-001.pdf",
		},
		"the root of the disk": {
			with: []laraveltest.Option{configured(func(cfg *szamlazzhu.Config) { cfg.StoragePDFPath = "" })},
			disk: "local",
			want: "E-TESZT-2026-001.pdf",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := newStoringApp(t, test.with...)
			fakeAgent(app, created())
			invoice := must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

			assertEqual(t, "the stored path", invoice.StoredPDF, test.want)
			if test.want != "" {
				app.Disk(test.disk).AssertContents(test.want, pdf)
			}
			app.Disk("local").AssertMissing(pdfPath)
		})
	}
}

// szamlazz.hu answers a preview with the totals and the PDF, and without a
// number.
func TestThePDFOfAPreviewHasNoNumberToBeStoredUnder(t *testing.T) {
	t.Parallel()

	app := newStoringApp(t)
	fakeAgent(app, httpclienttest.Text(pdf).WithHeader("szlahu_id", "0").WithHeader("Content-Type", "application/pdf"))
	preview := must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{PreviewPDF: true}))(t)

	assertEqual(t, "the number", preview.Number, "")
	assertEqual(t, "the PDF", string(preview.PDF), pdf)
	assertEqual(t, "the stored path", preview.StoredPDF, "")
	app.Disk("local").AssertMissing("szamlazzhu/pdf/.pdf")
}

func TestThePDFsOfQueriedDocumentsAreStored(t *testing.T) {
	t.Parallel()

	app := newStoringApp(t)
	fakeAgent(app, httpclienttest.NewSequence(xmlAnswer(invoiceXMLWithPDF), xmlAnswer(receiptXML)))
	client := szamlazzhu.From(app.Context())

	data := must(client.InvoiceDataWithPDF(app.Context(), szamlazzhu.OrderNumber("ORDER-1")))(t)
	assertEqual(t, "the invoice's stored path", data.StoredPDF, pdfPath)
	app.Disk("local").AssertContents(pdfPath, pdf)

	receipt := must(client.ReceiptData(app.Context(), szamlazzhu.Number("NYGTA-2026-001")))(t)
	assertEqual(t, "the receipt's stored path", receipt.StoredPDF, "szamlazzhu/pdf/NYGTA-2026-001.pdf")
	app.Disk("local").AssertContents(receipt.StoredPDF, pdf)
}

// The document exists at szamlazz.hu by then, so the caller must learn its
// number.
func TestAPDFThatCannotBeStoredDoesNotFailTheRequest(t *testing.T) {
	t.Parallel()

	app := newStoringApp(t)
	fakeAgent(app, created())

	// A client from NewClient has not been checked for its disk.
	cfg := szamlazzhu.From(app.Context()).Config()
	cfg.StorageDisk = "nowhere"
	invoice := must(must(szamlazzhu.NewClient(cfg))(t).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)
	assertEqual(t, "the number", invoice.Number, "E-TESZT-2026-001")
	assertEqual(t, "the PDF", string(invoice.PDF), pdf)
	assertEqual(t, "the stored path", invoice.StoredPDF, "")
}

// A number comes from outside the application, so it must not name a file outside
// the directory of the PDFs, where it could overwrite another one.
func TestANumberNeverNamesAFileOutsideTheDirectory(t *testing.T) {
	t.Parallel()

	for _, number := range []string{"../../escaped", "../escaped", "/escaped", "nested/escaped", `..\escaped`} {
		t.Run(number, func(t *testing.T) {
			t.Parallel()

			app := newStoringApp(t)
			fakeAgent(app, created().WithHeader("szlahu_szamlaszam", number))
			invoice := must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

			assertEqual(t, "the number", invoice.Number, number)
			assertEqual(t, "the PDF", string(invoice.PDF), pdf)
			assertEqual(t, "the stored path", invoice.StoredPDF, "")
			for file, err := range app.Disk("local").AllFiles(app.Context(), "") {
				t.Errorf("the client stored %q (%v)", file, err)
			}
		})
	}
}

// moment is when the tests about stored answers stop the clock. The file names
// are in the time zone of the server.
var moment = time.Date(2026, 3, 4, 5, 6, 7, 89_000, time.Local)

// answerPath returns the path of an answer of the given kind stored at moment.
func answerPath(kind string) string {
	return "szamlazzhu/xml/response-" + kind + "-2026-03-04_05-06-07-000089.xml"
}

// storedAnswer is a text answer as the client stores it.
type storedAnswer struct {
	XMLName xml.Name `xml:"response"`
	Headers struct {
		Elements []struct {
			XMLName xml.Name
			Value   string `xml:",chardata"`
		} `xml:",any"`
	} `xml:"headers"`
	Body string `xml:"body"`
}

func (a storedAnswer) header(name string) string {
	for _, header := range a.Headers.Elements {
		if header.XMLName.Local == name {
			return header.Value
		}
	}

	return ""
}

// readStored reads a stored text answer.
func readStored(t *testing.T, app *laraveltest.Client, path string) (answer storedAnswer, contents string) {
	t.Helper()

	stored := must(app.Disk("local").Get(app.Context(), path))(t)
	if err := xml.Unmarshal(stored, &answer); err != nil {
		t.Fatalf("%s isn't well-formed: %v\n%s", path, err, stored)
	}

	return answer, string(stored)
}

func TestAnAnswerIsNotStoredByDefault(t *testing.T) {
	t.Parallel()

	app := newStoringApp(t).TravelTo(moment)
	fakeAgent(app, created())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	app.Disk("local").AssertMissing(answerPath("invoice-text"))
}

func TestATextAnswerIsStoredAsADocumentOfItsHeadersAndBody(t *testing.T) {
	t.Parallel()

	app := newStoringApp(t, env("SZAMLAZZHU_SAVE_RESPONSE_XML", "true")).TravelTo(moment)
	fakeAgent(app, createdWithSession())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	answer, contents := readStored(t, app, answerPath("invoice-text"))
	assertEqual(t, "the number", answer.header("szlahu_szamlaszam"), "E-TESZT-2026-001")
	assertEqual(t, "the content type", answer.header("content-type"), "application/pdf")
	assertEqual(t, "the body", answer.Body, pdfBase64)
	// The session ID is a secret of the account, so it stays out of the file.
	if strings.Contains(contents, "session-from-api") {
		t.Errorf("the session ID is in the file:\n%s", contents)
	}
}

func TestARefusedAnswerIsStoredAsAnError(t *testing.T) {
	t.Parallel()

	for responses, kind := range map[string]string{"1": "error-invoice-text", "2": "error-invoice-xml"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			app := newStoringApp(t, env("SZAMLAZZHU_SAVE_RESPONSE_XML", "true", "SZAMLAZZHU_RESPONSE_TYPE", responses)).TravelTo(moment)
			fakeAgent(app, refused())
			_, err := szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{})
			assertRefused(t, err, 57, "Agent hiba: [57], Hiányzó adat")

			answer, _ := readStored(t, app, answerPath(kind))
			assertEqual(t, "the error code", answer.header("szlahu_error_code"), "57")
			assertEqual(t, "the body", answer.Body, "xmlagentresponse=ERROR")
		})
	}
}

func TestAnXMLAnswerIsStoredAsItArrived(t *testing.T) {
	t.Parallel()

	app := newStoringApp(t, env("SZAMLAZZHU_SAVE_RESPONSE_XML", "true")).TravelTo(moment)
	fakeAgent(app, httpclienttest.NewSequence(xmlAnswer(notValidTaxpayerXML), xmlAnswer(receiptXML), xmlAnswer(refusedInBody)))
	client := szamlazzhu.From(app.Context())

	must(client.Taxpayer(app.Context(), "12345678"))(t)
	app.Disk("local").AssertContents(answerPath("taxpayer-xml"), notValidTaxpayerXML)

	must(client.ReceiptData(app.Context(), szamlazzhu.Number("NYGTA-2026-001")))(t)
	app.Disk("local").AssertContents(answerPath("receipt-xml"), receiptXML)

	if err := client.DeleteProforma(app.Context(), szamlazzhu.Number("D-TESZT-1")); err == nil {
		t.Error("the deletion succeeded, want the refusal of the answer")
	}
	app.Disk("local").AssertContents(answerPath("error-proforma-xml"), refusedInBody)
}
