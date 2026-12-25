package szamlazzhu_test

import (
	"cmp"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"

	"github.com/netipar/szamlazzhu-go"
)

// newLiveApp returns an application that talks to the real szamlazz.hu, or skips
// the test. It stores no file.
//
// szamlazz.hu has no sandbox, so the live tests only send requests that issue no
// document: a taxpayer query, queries for an invoice that does not exist, and an
// invoice preview, for which the published schema says that no document is
// created. Use the key of a test account all the same:
//
//	SZAMLAZZHU_LIVE_API_KEY=... go test -run TestLive -count=1 -v .
//
// Never add a test here that creates, reverses, pays, deletes or emails a
// document.
func newLiveApp(t *testing.T) *laraveltest.Client {
	t.Helper()

	key := os.Getenv("SZAMLAZZHU_LIVE_API_KEY")
	if key == "" {
		t.Skip("set SZAMLAZZHU_LIVE_API_KEY to call the real szamlazz.hu")
	}

	return newApp(t, env("SZAMLAZZHU_API_KEY", key))
}

func TestLiveATaxpayerQueryIsAnswered(t *testing.T) {
	app := newLiveApp(t)

	// Without another tax number, the query asks about the operator of
	// szamlazz.hu.
	taxNumber := cmp.Or(os.Getenv("SZAMLAZZHU_LIVE_TAX_NUMBER"), "13421739")
	taxpayer := must(szamlazzhu.From(app.Context()).Taxpayer(app.Context(), taxNumber))(t)

	t.Logf("%s: valid = %t, with data = %t", taxNumber, taxpayer.Valid, taxpayer.HasData)
}

// An AgentError shows that szamlazz.hu read the request and that the package read
// the refusal.
func TestLiveAQueryForAnUnknownInvoiceIsRefusedByTheAgent(t *testing.T) {
	app := newLiveApp(t)
	client := szamlazzhu.From(app.Context())
	unknown := szamlazzhu.Number(fmt.Sprintf("NO-SUCH-%d", time.Now().UnixNano()))

	_, dataErr := client.InvoiceData(app.Context(), unknown)
	_, pdfErr := client.InvoicePDF(app.Context(), unknown)
	for query, err := range map[string]error{"data": dataErr, "PDF": pdfErr} {
		if err == nil || !strings.HasPrefix(err.Error(), "Agent hiba: [") {
			t.Errorf("the %s query failed with %v, want the Agent's refusal", query, err)
		}
		t.Logf("%s: %v", query, err)
	}
}

func TestLiveAnInvoicePreviewComesBackAsAPDF(t *testing.T) {
	app := newLiveApp(t)
	today := date.Today(app.Context())

	// The preview has no seller, so the details of the account apply.
	preview := must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{
		PreviewPDF:      true,
		IssueDate:       today,
		FulfillmentDate: today,
		PaymentDue:      today,
		PaymentMethod:   szamlazzhu.PaymentBankTransfer,
		Currency:        szamlazzhu.CurrencyHUF,
		Language:        szamlazzhu.LanguageHungarian,
		Comment:         "szamlazzhu-go live test",
		Buyer:           &szamlazzhu.Buyer{Name: "Teszt Vevő", ZipCode: "1234", City: "Budapest", Address: "Teszt utca 1."},
		Items:           []szamlazzhu.InvoiceItem{simpleItem()},
	}))(t)

	if !strings.HasPrefix(string(preview.PDF), "%PDF") {
		t.Errorf("the preview isn't a PDF: %d bytes", len(preview.PDF))
	}
	t.Logf("number = %q, gross total = %v, %d bytes", preview.Number, preview.GrossTotal, len(preview.PDF))
}
