package szamlazzhu_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/netipar/szamlazzhu-go"
)

const (
	createReceiptField  = "action-szamla_agent_nyugta_create"
	reverseReceiptField = "action-szamla_agent_nyugta_storno"
	sendReceiptField    = "action-szamla_agent_nyugta_send"
	getReceiptField     = "action-szamla_agent_nyugta_get"
)

// receiptXML is the answer to a receipt request, shortened: the receipt's
// details and its PDF.
const receiptXML = `<?xml version="1.0" encoding="UTF-8"?>
<xmlnyugtavalasz xmlns="http://www.szamlazz.hu/xmlnyugtavalasz">
  <sikeres>true</sikeres>
  <nyugta>
    <alap>
      <id>123456</id>
      <nyugtaszam>NYGTA-2026-001</nyugtaszam>
      <tipus>NY</tipus>
      <stornozott>false</stornozott>
      <kelt>2026-02-09</kelt>
      <fizmod>készpénz</fizmod>
      <penznem>HUF</penznem>
      <teszt>true</teszt>
    </alap>
  </nyugta>
  <nyugtaPdf>` + pdfBase64 + `</nyugtaPdf>
</xmlnyugtavalasz>`

// reverseReceiptXML is the answer to a reverse receipt request, shortened.
const reverseReceiptXML = `<?xml version="1.0" encoding="UTF-8"?>
<xmlnyugtavalasz xmlns="http://www.szamlazz.hu/xmlnyugtavalasz">
  <sikeres>true</sikeres>
  <nyugta>
    <alap>
      <id>123457</id>
      <nyugtaszam>NYGTA-2026-002</nyugtaszam>
      <tipus>SN</tipus>
      <stornozott>false</stornozott>
      <stornozottNyugtaszam>NYGTA-2026-001</stornozottNyugtaszam>
      <kelt>2026-02-10</kelt>
    </alap>
  </nyugta>
</xmlnyugtavalasz>`

// refusedReceiptXML is the answer to a refused receipt request: the error is in
// the document, not in the headers.
const refusedReceiptXML = `<?xml version="1.0" encoding="UTF-8"?>
<xmlnyugtavalasz xmlns="http://www.szamlazz.hu/xmlnyugtavalasz">
  <sikeres>false</sikeres>
  <hibakod>338</hibakod>
  <hibauzenet>Ismételt hívásazonosító</hibauzenet>
</xmlnyugtavalasz>`

func minimalReceipt() szamlazzhu.Receipt {
	return szamlazzhu.Receipt{
		Prefix:        "NYGTA",
		PaymentMethod: szamlazzhu.PaymentCash,
		Currency:      szamlazzhu.CurrencyHUF,
		Items: []szamlazzhu.ReceiptItem{{
			Name:         "Tanácsadás",
			Quantity:     whole(1),
			QuantityUnit: "óra",
			NetUnitPrice: whole(10000),
			VAT:          szamlazzhu.VATPercent(27),
			NetPrice:     whole(10000),
			VATAmount:    whole(2700),
			GrossAmount:  whole(12700),
		}},
	}
}

func fullReceipt() szamlazzhu.Receipt {
	return szamlazzhu.Receipt{
		CallID:        "CALL-1",
		Prefix:        "NYGTA",
		PaymentMethod: szamlazzhu.PaymentCash,
		Currency:      szamlazzhu.CurrencyEUR,
		ExchangeBank:  "MNB",
		ExchangeRate:  decimal("385.5"),
		Comment:       "Nyugta megjegyzés",
		PDFTemplate:   "A",
		BuyerLedgerID: "B-1",
		OrderNumber:   "ORDER-1",
		Items: []szamlazzhu.ReceiptItem{
			{
				Name:             "Termék",
				ID:               "SKU-1",
				Quantity:         whole(2),
				QuantityUnit:     "db",
				NetUnitPrice:     whole(10000),
				VAT:              szamlazzhu.VATPercent(27),
				NetPrice:         whole(20000),
				VATAmount:        whole(5400),
				GrossAmount:      whole(25400),
				Comment:          "Tétel megjegyzés",
				Ledger:           &szamlazzhu.ReceiptItemLedger{RevenueLedgerNumber: "911", VATLedgerNumber: "467"},
				DataDeletionCode: new(3),
			},
			{
				Name:         "Szolgáltatás",
				Quantity:     decimal("1.5"),
				QuantityUnit: "óra",
				NetUnitPrice: decimal("99.99"),
				VAT:          szamlazzhu.VATAAM,
				NetPrice:     decimal("149.99"),
				VATAmount:    whole(0),
				GrossAmount:  decimal("149.99"),
			},
		},
		CreditNotes: []szamlazzhu.ReceiptCreditNote{
			{Amount: whole(20000), Description: "Készpénzben"},
			{Amount: decimal("5549.99"), PaymentMethod: szamlazzhu.PaymentCreditCard},
		},
	}
}

// Each request is compared with the one the PHP package sends for the same
// document, the fixture of the same name.
func TestAReceiptRequestIsSentAsThePHPPackageSendsIt(t *testing.T) {
	t.Parallel()

	type receiptFunc func(client *szamlazzhu.Client, app *laraveltest.Client) (*szamlazzhu.ReceiptResponse, error)

	generate := func(receipt szamlazzhu.Receipt) receiptFunc {
		return func(client *szamlazzhu.Client, app *laraveltest.Client) (*szamlazzhu.ReceiptResponse, error) {
			return client.GenerateReceipt(app.Context(), receipt)
		}
	}
	reverse := func(receipt szamlazzhu.ReverseReceipt) receiptFunc {
		return func(client *szamlazzhu.Client, app *laraveltest.Client) (*szamlazzhu.ReceiptResponse, error) {
			return client.GenerateReverseReceipt(app.Context(), receipt)
		}
	}
	send := func(email szamlazzhu.ReceiptEmail) receiptFunc {
		return func(client *szamlazzhu.Client, app *laraveltest.Client) (*szamlazzhu.ReceiptResponse, error) {
			return client.SendReceipt(app.Context(), email)
		}
	}
	data := func(receipt szamlazzhu.ReceiptLookup) receiptFunc {
		return func(client *szamlazzhu.Client, app *laraveltest.Client) (*szamlazzhu.ReceiptResponse, error) {
			return client.ReceiptData(app.Context(), receipt)
		}
	}

	for fixture, test := range map[string]struct {
		field      string
		call       receiptFunc
		withoutPDF bool
	}{
		"receipt":             {field: createReceiptField, call: generate(fullReceipt())},
		"receipt_minimal":     {field: createReceiptField, call: generate(minimalReceipt())},
		"receipt_without_pdf": {field: createReceiptField, call: generate(minimalReceipt()), withoutPDF: true},
		"reverse_receipt": {field: reverseReceiptField, call: reverse(szamlazzhu.ReverseReceipt{
			ReceiptNumber: "NYGTA-2026-001", PDFTemplate: "A", CallID: "CALL-2",
		})},
		"reverse_receipt_minimal": {field: reverseReceiptField, call: reverse(szamlazzhu.ReverseReceipt{ReceiptNumber: "NYGTA-2026-001"})},
		"send_receipt": {field: sendReceiptField, call: send(szamlazzhu.ReceiptEmail{
			ReceiptNumber: "NYGTA-2026-001", To: "vevo@example.com", ReplyTo: "szamla@example.com",
			Subject: "Nyugta értesítő", Content: "Köszönjük a vásárlást!",
		})},
		"send_receipt_minimal":         {field: sendReceiptField, call: send(szamlazzhu.ReceiptEmail{ReceiptNumber: "NYGTA-2026-001"})},
		"receipt_data_by_number":       {field: getReceiptField, call: data(szamlazzhu.Number("NYGTA-2026-001"))},
		"receipt_data_by_order_number": {field: getReceiptField, call: data(szamlazzhu.OrderNumber("ORDER-1"))},
		"receipt_data_without_pdf":     {field: getReceiptField, call: data(szamlazzhu.Number("NYGTA-2026-001")), withoutPDF: true},
	} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()

			with, wantPDF := env(), pdf
			if test.withoutPDF {
				with, wantPDF = env("SZAMLAZZHU_DOWNLOAD_PDF", "false"), ""
			}
			app := newApp(t, with)
			agent := fakeAgent(app, xmlAnswer(receiptXML))
			receipt := must(test.call(szamlazzhu.From(app.Context()), app))(t)

			assertSentAs(t, agent, test.field, fixture)
			assertEqual(t, "the PDF", string(receipt.PDF), wantPDF)
		})
	}
}

func TestAReceiptAnswerGivesTheDetailsOfTheReceipt(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	fakeAgent(app, xmlAnswer(receiptXML))
	receipt := must(szamlazzhu.From(app.Context()).GenerateReceipt(app.Context(), minimalReceipt()))(t)

	assertEqual(t, "the ID", receipt.ID, 123456)
	assertEqual(t, "the number", receipt.Number, "NYGTA-2026-001")
	assertEqual(t, "the type", receipt.Type, "NY")
	assertEqual(t, "whether it is reversed", receipt.Reversed, false)
	assertEqual(t, "the reversed number", receipt.ReversedReceiptNumber, "")
	assertEqual(t, "the date", receipt.Created, "2026-02-09")
	assertEqual(t, "the payment method", receipt.PaymentMethod, szamlazzhu.PaymentCash)
	assertEqual(t, "the currency", receipt.Currency, szamlazzhu.CurrencyHUF)
	assertEqual(t, "whether it is a test", receipt.Test, true)
	assertEqual(t, "the XML", string(receipt.XML), receiptXML)
}

func TestAReverseReceiptNamesTheReceiptItReverses(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	fakeAgent(app, xmlAnswer(reverseReceiptXML))
	reversed := must(szamlazzhu.From(app.Context()).GenerateReverseReceipt(app.Context(), szamlazzhu.ReverseReceipt{ReceiptNumber: "NYGTA-2026-001"}))(t)

	assertEqual(t, "the number", reversed.Number, "NYGTA-2026-002")
	assertEqual(t, "the type", reversed.Type, "SN")
	assertEqual(t, "the reversed number", reversed.ReversedReceiptNumber, "NYGTA-2026-001")
	assertEqual(t, "the PDF", string(reversed.PDF), "")
}

func TestARefusedReceiptFailsWithTheErrorOfTheAnswer(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	fakeAgent(app, xmlAnswer(refusedReceiptXML))
	_, err := szamlazzhu.From(app.Context()).GenerateReceipt(app.Context(), minimalReceipt())

	assertRefused(t, err, 338, "Agent hiba: [338], Ismételt hívásazonosító")
}
