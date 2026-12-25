package szamlazzhu_test

import (
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"github.com/netipar/szamlazzhu-go"
)

const invoiceField = "action-xmlagentxmlfile"

func simpleBuyer() *szamlazzhu.Buyer {
	return &szamlazzhu.Buyer{Name: "Vevő Kft.", ZipCode: "1011", City: "Budapest", Address: "Fő utca 1."}
}

func simpleItem() szamlazzhu.InvoiceItem {
	return szamlazzhu.InvoiceItem{
		Name:         "Tanácsadás",
		Quantity:     whole(1),
		QuantityUnit: "óra",
		NetUnitPrice: whole(10000),
		VAT:          szamlazzhu.VATPercent(27),
		NetPrice:     whole(10000),
		VATAmount:    whole(2700),
		GrossAmount:  whole(12700),
	}
}

// complete returns an invoice with every part the agent XSD requires, changed by
// change.
func complete(change func(invoice *szamlazzhu.Invoice)) szamlazzhu.Invoice {
	invoice := szamlazzhu.Invoice{
		IssueDate:       day(9),
		FulfillmentDate: day(9),
		PaymentDue:      day(17),
		PaymentMethod:   szamlazzhu.PaymentBankTransfer,
		Currency:        szamlazzhu.CurrencyHUF,
		Language:        szamlazzhu.LanguageHungarian,
		Buyer:           simpleBuyer(),
		Items:           []szamlazzhu.InvoiceItem{simpleItem()},
	}
	change(&invoice)

	return invoice
}

func fullInvoice() szamlazzhu.Invoice {
	return szamlazzhu.Invoice{
		IssueDate:       day(9),
		FulfillmentDate: day(10),
		PaymentDue:      day(17),
		PaymentMethod:   szamlazzhu.PaymentBankTransfer,
		Currency:        szamlazzhu.CurrencyEUR,
		Language:        szamlazzhu.LanguageEnglish,
		Comment:         `Megjegyzés & <jel> "idézet"`,
		ExchangeBank:    "MNB",
		ExchangeRate:    decimal("385.5"),
		OrderNumber:     "ORDER-1",
		ProformaNumber:  "D-TESZT-1",
		ExtraLogo:       "logo.png",
		Prefix:          "TESZT",
		CorrectionToPay: whole(-5),
		Paid:            true,
		EUVAT:           true,
		Template:        szamlazzhu.TemplateTraditional,
		PreviewPDF:      true,
		SimpleItems:     true,
		Seller: &szamlazzhu.Seller{
			BankName:          "OTP Bank",
			BankAccountNumber: "11111111-22222222-33333333",
			EmailReplyTo:      "szamla@example.com",
			EmailSubject:      "Számla értesítő",
			EmailContent:      "Köszönjük a vásárlást!",
			SignatoryName:     "Eladó Elek",
		},
		Buyer: &szamlazzhu.Buyer{
			Name:          "Vevő Kft.",
			Country:       "Magyarország",
			ZipCode:       "1011",
			City:          "Budapest",
			Address:       "Fő utca 1.",
			Email:         "vevo@example.com",
			SendEmail:     new(true),
			TaxPayer:      new(1),
			TaxNumber:     "12345678-1-42",
			GroupID:       "17780000-5-44",
			TaxNumberEU:   "HU12345678",
			PostalName:    "Vevő Kft. iroda",
			PostalCountry: "Magyarország",
			PostalZipCode: "1022",
			PostalCity:    "Budapest",
			PostalAddress: "Posta utca 2.",
			Ledger: &szamlazzhu.BuyerLedger{
				BookingDate:           day(9),
				BuyerID:               "B-1",
				LedgerNumber:          "311",
				ContinuedFulfillment:  new(true),
				SettlementPeriodStart: day(1),
				SettlementPeriodEnd:   day(28),
			},
			ID:            "CUST-1",
			SignatoryName: "Vevő Vilma",
			PhoneNumber:   "+36 1 234 5678",
			Comment:       "Vevő megjegyzés",
		},
		Items: []szamlazzhu.InvoiceItem{
			{
				Name:         "Termék",
				ID:           "SKU-1",
				Quantity:     whole(2),
				QuantityUnit: "db",
				// Trailing zeros are not sent, as the PHP package's floats have
				// none.
				NetUnitPrice: decimal("10000.00"),
				VAT:          szamlazzhu.VATDecimal(decimal("27.00")),
				NetPrice:     whole(20000),
				VATAmount:    whole(5400),
				GrossAmount:  whole(25400),
				Comment:      "Tétel megjegyzés",
				Ledger: &szamlazzhu.InvoiceItemLedger{
					EconomicEventType:     "ESEMENY",
					VATEconomicEventType:  "AFA-ESEMENY",
					RevenueLedgerNumber:   "911",
					VATLedgerNumber:       "467",
					SettlementPeriodStart: day(1),
					SettlementPeriodEnd:   day(28),
				},
				DataDeletionCode: new(3),
			},
			{
				Name:         "Szolgáltatás",
				Quantity:     decimal("1.5"),
				QuantityUnit: "óra",
				NetUnitPrice: decimal("99.99"),
				VAT:          szamlazzhu.VATAAM,
				NetPrice:     decimal("149.99"),
				VATAmount:    decimal("0.00"),
				GrossAmount:  decimal("149.99"),
			},
		},
	}
}

// Each document is compared with the request the PHP package sends for it, the
// fixture of the same name.
func TestAnInvoiceIsSentAsThePHPPackageSendsIt(t *testing.T) {
	t.Parallel()

	withWaybill := func(waybill szamlazzhu.Waybill) szamlazzhu.Invoice {
		return complete(func(invoice *szamlazzhu.Invoice) { invoice.Waybill = &waybill })
	}

	for fixture, invoice := range map[string]szamlazzhu.Invoice{
		"invoice_minimal":     {},
		"invoice_full":        fullInvoice(),
		"invoice_empty_parts": {Seller: &szamlazzhu.Seller{}, Buyer: &szamlazzhu.Buyer{}, Items: []szamlazzhu.InvoiceItem{{}}},
		"prepayment_invoice": complete(func(invoice *szamlazzhu.Invoice) {
			invoice.Kind, invoice.OrderNumber = szamlazzhu.KindPrepayment, "ORDER-1"
		}),
		"final_invoice": complete(func(invoice *szamlazzhu.Invoice) {
			invoice.Kind, invoice.OrderNumber = szamlazzhu.KindFinal, "ORDER-1"
			invoice.PrepaymentInvoiceNumber = "E-TESZT-2026-1"
		}),
		"corrective_invoice": complete(func(invoice *szamlazzhu.Invoice) {
			invoice.Kind, invoice.CorrectedInvoiceNumber = szamlazzhu.KindCorrective, "E-TESZT-2026-2"
		}),
		"proforma":      complete(func(invoice *szamlazzhu.Invoice) { invoice.Kind = szamlazzhu.KindProforma }),
		"delivery_note": complete(func(invoice *szamlazzhu.Invoice) { invoice.Kind = szamlazzhu.KindDeliveryNote }),
		"invoice_waybill_mpl": withWaybill(szamlazzhu.Waybill{
			Destination: "Budapest", Barcode: "1234567890", Comment: "Törékeny",
			Carrier: szamlazzhu.MPL{BuyerCode: "VEVO-1", Weight: "2.5", Service: "K-TEL", InsuredValue: decimal("1500.5")},
		}),
		"invoice_waybill_ppp": withWaybill(szamlazzhu.Waybill{
			Destination: "Szeged", Barcode: "2345678901", Comment: "Csomagpont",
			Carrier: szamlazzhu.PPP{BarcodePrefix: "PPP", BarcodePostfix: "001"},
		}),
		"invoice_waybill_sprinter": withWaybill(szamlazzhu.Waybill{
			Destination: "Debrecen", Barcode: "3456789012", Comment: "Reggel",
			Carrier: szamlazzhu.Sprinter{ID: "SPR-1", SenderID: "FELADO-1", ShipmentZip: "4000", PacketNumber: 2, BarcodePostfix: "002", ShippingTime: "1 nap"},
		}),
		"invoice_waybill_transoflex": withWaybill(szamlazzhu.Waybill{
			Destination: "Győr", Barcode: "4567890123", Comment: "Raklap",
			Carrier: szamlazzhu.Transoflex{ID: "TOF-1", ShippingID: "SHIP-1", PacketNumber: 3, CountryCode: "HU", Zip: "9000", Service: "EXPRESS"},
		}),
		"invoice_waybill_empty": withWaybill(szamlazzhu.Waybill{Carrier: szamlazzhu.PPP{}}),
	} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()

			app := newApp(t)
			agent := fakeAgent(app, created())
			must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), invoice))(t)

			assertSentAs(t, agent, invoiceField, fixture)
		})
	}
}

func TestTheSettingsGoWithTheInvoice(t *testing.T) {
	t.Parallel()

	app := newApp(t, env("SZAMLAZZHU_DOWNLOAD_PDF", "false", "SZAMLAZZHU_RESPONSE_TYPE", "2", "SZAMLAZZHU_AGGREGATOR", "WooCommerce"))
	agent := fakeAgent(app, xmlAnswer("<xmlszamlavalasz><sikeres>true</sikeres></xmlszamlavalasz>"))

	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{
		IssueDate:     day(9),
		PaymentMethod: "Stripe",
		Currency:      szamlazzhu.CurrencyHUF,
	}))(t)

	assertSentAs(t, agent, invoiceField, "invoice_xml_response_settings")
}

func TestTheRequestIsPostedToTheAgentWithItsHeaders(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	request := agent.Sent()[0]
	assertEqual(t, "the method", request.Method, http.MethodPost)
	assertEqual(t, "the URL", request.URL, "https://www.szamlazz.hu/szamla/")
	assertEqual(t, "the charset header", request.Header.Get("charset"), "UTF-8")
	assertEqual(t, "the API header", request.Header.Get("API"), "2.0")
	if agent := request.Header.Get("User-Agent"); !strings.HasPrefix(agent, "netipar-szamlazzhu-go") {
		t.Errorf("the user agent is %q, want the package's name", agent)
	}
}

func TestAZeroInsuredValueKeepsItsTwoDecimals(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{
		Waybill: &szamlazzhu.Waybill{Carrier: szamlazzhu.MPL{InsuredValue: whole(0)}},
	}))(t)

	if document := sentXML(t, agent, invoiceField); !strings.Contains(document, "<erteknyilvanitas>0.00</erteknyilvanitas>") {
		t.Errorf("the insured value is missing from:\n%s", document)
	}
}

func TestAZeroCorrectionToPayIsNotSent(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{CorrectionToPay: whole(0)}))(t)

	assertSentAs(t, agent, invoiceField, "invoice_minimal")
}

// A forgotten amount must reach szamlazz.hu empty, so it refuses the invoice,
// and never as a zero, which it might accept.
func TestAnUnsetAmountIsSentEmptyAndAZeroAsZero(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{
		Items: []szamlazzhu.InvoiceItem{{Name: "Tétel", VATAmount: whole(0)}},
	}))(t)

	document := sentXML(t, agent, invoiceField)
	for _, element := range []string{"<nettoErtek/>", "<afaErtek>0</afaErtek>"} {
		if !strings.Contains(document, element) {
			t.Errorf("%s is missing from:\n%s", element, document)
		}
	}
}

func TestADocumentTheAgentWouldRefuseIsNotSent(t *testing.T) {
	t.Parallel()

	attachments := slices.Repeat([]httpclient.Attachment{httpclient.AttachData([]byte("In memory"), "memory.txt")}, szamlazzhu.MaxAttachments+1)

	for name, test := range map[string]struct {
		invoice szamlazzhu.Invoice
		want    error
	}{
		"simple items on a delivery note":      {szamlazzhu.Invoice{Kind: szamlazzhu.KindDeliveryNote, SimpleItems: true}, szamlazzhu.ErrSimpleItemsNotAllowed},
		"simple items on a corrective invoice": {szamlazzhu.Invoice{Kind: szamlazzhu.KindCorrective, SimpleItems: true}, szamlazzhu.ErrSimpleItemsNotAllowed},
		"too many attachments":                 {szamlazzhu.Invoice{Attachments: attachments}, szamlazzhu.ErrTooManyAttachments},
		"a waybill without a carrier":          {szamlazzhu.Invoice{Waybill: &szamlazzhu.Waybill{}}, szamlazzhu.ErrCarrierMissing},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := newApp(t)
			agent := fakeAgent(app, created())
			if _, err := szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), test.invoice); !errors.Is(err, test.want) {
				t.Errorf("got the error %v, want %v", err, test.want)
			}
			agent.AssertNothingSent()
		})
	}
}

func TestAValueXMLCannotCarryIsNotSent(t *testing.T) {
	t.Parallel()

	for name, comment := range map[string]string{
		"a control character": "vezérlő\u0001karakter",
		"invalid UTF-8":       "Latin-2: \xe1rv\xedz",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := newApp(t)
			agent := fakeAgent(app, created())
			_, err := szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{Comment: comment})

			invalid, ok := errors.AsType[*szamlazzhu.InvalidXMLError](err)
			if !ok || invalid.Element != "megjegyzes" {
				t.Errorf("got the error %v, want one about megjegyzes", err)
			}
			agent.AssertNothingSent()
		})
	}
}

func TestTheAttachmentsGoWithTheInvoiceAsNumberedFiles(t *testing.T) {
	t.Parallel()

	app := newApp(t, laraveltest.OptionFunc(basePathHere))
	agent := fakeAgent(app, created())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{
		Attachments: []httpclient.Attachment{
			httpclient.AttachData([]byte("In memory"), "memory.txt"),
			httpclient.AttachFile("testdata/terms.txt"),
		},
	}))(t)

	terms := string(must(os.ReadFile("testdata/terms.txt"))(t))
	files := agent.Sent()[0].Files
	if len(files) != 3 {
		t.Fatalf("got %d files, want the document and the two attachments", len(files))
	}
	for i, want := range []httpclienttest.File{
		{Field: "attachfile1", Name: "memory.txt", Contents: []byte("In memory")},
		{Field: "attachfile2", Name: "terms.txt", Contents: []byte(terms)},
	} {
		got := files[i+1]
		assertEqual(t, "the form field", got.Field, want.Field)
		assertEqual(t, "the file name", got.Name, want.Name)
		assertEqual(t, "the contents", string(got.Contents), string(want.Contents))
	}
}

func TestAnAttachmentThatCannotBeReadFailsTheRequest(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	fakeAgent(app, created())
	_, err := szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{
		Attachments: []httpclient.Attachment{httpclient.AttachFile("testdata/missing.pdf")},
	})

	if _, ok := errors.AsType[*szamlazzhu.ConnectionError](err); !ok || !strings.Contains(err.Error(), "missing.pdf") {
		t.Errorf("got the error %v, want one about missing.pdf", err)
	}
}

func TestAReverseInvoiceIsSentAsThePHPPackageSendsIt(t *testing.T) {
	t.Parallel()

	full := szamlazzhu.ReverseInvoice{
		InvoiceNumber:   "E-TESZT-2026-001",
		IssueDate:       day(9),
		FulfillmentDate: day(9),
		Comment:         "Sztornó megjegyzés",
		Template:        szamlazzhu.TemplateTraditional,
	}
	xmlSettings := env("SZAMLAZZHU_DOWNLOAD_PDF", "false", "SZAMLAZZHU_RESPONSE_TYPE", "2", "SZAMLAZZHU_AGGREGATOR", "WooCommerce")

	for fixture, test := range map[string]struct {
		invoice szamlazzhu.ReverseInvoice
		answer  httpclienttest.Response
		with    []laraveltest.Option
		pdf     string
	}{
		"reverse_invoice":         {invoice: full, answer: created(), pdf: pdf},
		"reverse_invoice_minimal": {answer: created(), pdf: pdf},
		"reverse_invoice_xml_response_settings": {
			invoice: full,
			answer:  xmlAnswer("<xmlszamlavalasz><sikeres>true</sikeres></xmlszamlavalasz>"),
			with:    []laraveltest.Option{xmlSettings},
		},
	} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()

			app := newApp(t, test.with...)
			agent := fakeAgent(app, test.answer)
			reversed := must(szamlazzhu.From(app.Context()).GenerateReverseInvoice(app.Context(), test.invoice))(t)

			assertSentAs(t, agent, "action-szamla_agent_st", fixture)
			assertEqual(t, "the PDF", string(reversed.PDF), test.pdf)
		})
	}
}

func TestAPaymentIsSentAsThePHPPackageSendsIt(t *testing.T) {
	t.Parallel()

	twoPayments := szamlazzhu.InvoicePayment{
		InvoiceNumber: "E-TESZT-2026-001",
		CreditNotes: []szamlazzhu.InvoiceCreditNote{
			{Date: day(10), Amount: whole(12700), Description: "Első részlet"},
			{Date: day(11), Amount: decimal("1500.5"), PaymentMethod: szamlazzhu.PaymentCash},
		},
	}

	for name, test := range map[string]struct {
		fixture string
		payment szamlazzhu.InvoicePayment
		with    laraveltest.Option
	}{
		"added": {fixture: "pay_invoice", payment: twoPayments, with: env()},
		// The Számla Agent answers a payment with text, whatever the settings
		// ask.
		"with XML answers": {fixture: "pay_invoice", payment: twoPayments, with: env("SZAMLAZZHU_RESPONSE_TYPE", "2")},
		"replaced": {
			fixture: "pay_invoice_not_additive",
			payment: szamlazzhu.InvoicePayment{
				InvoiceNumber: "E-TESZT-2026-001",
				Replace:       true,
				CreditNotes:   []szamlazzhu.InvoiceCreditNote{{Date: day(10), Amount: whole(12700)}},
			},
			with: env("SZAMLAZZHU_AGGREGATOR", "WooCommerce"),
		},
		"without credit notes": {
			fixture: "pay_invoice_without_credit_notes",
			payment: szamlazzhu.InvoicePayment{InvoiceNumber: "E-TESZT-2026-001"},
			with:    env(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := newApp(t, test.with)
			agent := fakeAgent(app, httpclienttest.Text("xmlagentresponse=DONE;E-TESZT-2026-001").WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001"))
			paid := must(szamlazzhu.From(app.Context()).PayInvoice(app.Context(), test.payment))(t)

			assertSentAs(t, agent, "action-szamla_agent_kifiz", test.fixture)
			assertEqual(t, "the number", paid.Number, "E-TESZT-2026-001")
			assertEqual(t, "the PDF", string(paid.PDF), "")
		})
	}
}

func TestMoreCreditNotesThanTheAgentTakesAreNotSent(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	client := szamlazzhu.From(app.Context())

	_, err := client.PayInvoice(app.Context(), szamlazzhu.InvoicePayment{CreditNotes: make([]szamlazzhu.InvoiceCreditNote, szamlazzhu.MaxCreditNotes+1)})
	if !errors.Is(err, szamlazzhu.ErrTooManyCreditNotes) {
		t.Errorf("the payment failed with %v, want ErrTooManyCreditNotes", err)
	}
	_, err = client.GenerateReceipt(app.Context(), szamlazzhu.Receipt{CreditNotes: make([]szamlazzhu.ReceiptCreditNote, szamlazzhu.MaxCreditNotes+1)})
	if !errors.Is(err, szamlazzhu.ErrTooManyCreditNotes) {
		t.Errorf("the receipt failed with %v, want ErrTooManyCreditNotes", err)
	}
	agent.AssertNothingSent()
}

func TestAProformaInvoiceIsDeletedAsThePHPPackageDeletesIt(t *testing.T) {
	t.Parallel()

	for fixture, proforma := range map[string]szamlazzhu.ProformaLookup{
		"delete_proforma_by_number":       szamlazzhu.Number("D-TESZT-1"),
		"delete_proforma_by_order_number": szamlazzhu.OrderNumber("ORDER-1"),
	} {
		t.Run(fixture, func(t *testing.T) {
			t.Parallel()

			app := newApp(t)
			agent := fakeAgent(app, httpclienttest.Text("<xmlszamladbkdelvalasz><sikeres>true</sikeres></xmlszamladbkdelvalasz>"))
			if err := szamlazzhu.From(app.Context()).DeleteProforma(app.Context(), proforma); err != nil {
				t.Fatal(err)
			}

			assertSentAs(t, agent, "action-szamla_agent_dijbekero_torlese", fixture)
		})
	}
}
