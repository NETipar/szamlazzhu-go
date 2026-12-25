# Invoices

`GenerateInvoice` creates an invoice at szamlazz.hu, and every other document szamlazz.hu creates like one: a prepayment, final or corrective invoice, a proforma invoice, and a delivery note.

## Creating an invoice

Take the client from the context, fill in the document, and send it. This [queued job](https://laravel.com/go/docs/queues) creates the invoice of an order:

```go
package jobs

import (
	"context"
	"log/slog"

	"github.com/netipar/szamlazzhu-go"
	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

// CreateInvoice creates the invoice of an order.
type CreateInvoice struct {
	OrderNumber string
}

func (j CreateInvoice) Handle(ctx context.Context) error {
	today := date.Today(ctx)

	created, err := szamlazzhu.From(ctx).GenerateInvoice(ctx, szamlazzhu.Invoice{
		IssueDate:       today,
		FulfillmentDate: today,
		PaymentDue:      today.AddDays(8),
		PaymentMethod:   szamlazzhu.PaymentBankTransfer,
		Currency:        szamlazzhu.CurrencyHUF,
		Language:        szamlazzhu.LanguageHungarian,
		OrderNumber:     j.OrderNumber,
		Buyer: &szamlazzhu.Buyer{
			Name:      "Customer Kft.",
			ZipCode:   "1234",
			City:      "Budapest",
			Address:   "Main Street 1.",
			TaxNumber: "12345678-1-42",
		},
		Items: []szamlazzhu.InvoiceItem{{
			Name:         "Product name",
			Quantity:     numeric.FromInt(2),
			QuantityUnit: "db",
			NetUnitPrice: numeric.FromInt(10000),
			VAT:          szamlazzhu.VATPercent(27),
			NetPrice:     numeric.FromInt(20000),
			VATAmount:    numeric.FromInt(5400),
			GrossAmount:  numeric.FromInt(25400),
		}},
	})
	if err != nil {
		return err
	}

	slog.InfoContext(ctx, "The invoice is created.", "number", created.Number)

	return nil
}
```

A request ends with its context, so a document belongs in a job rather than in the request of a visitor. See [The context of a request](connection.md#the-context-of-a-request) for creating one in a handler, and [A job that runs again](answers-and-errors.md#a-job-that-runs-again) for a job that does not create a second invoice when it runs again.

A field you leave out counts as unset.

The Számla Agent's schema requires the fulfillment date, the payment deadline, the payment method, the currency and the language of a document, the name, the postal code, the city and the address of the buyer, and the name, the quantity, the unit, the VAT rate and every amount of an item.

## The kinds of documents

`Kind` selects the document. Each kind takes the same fields as an invoice:

| Kind | Document | What it needs besides an invoice's fields |
| --- | --- | --- |
| `KindInvoice` | An invoice. The kind of a document unless set. | |
| `KindPrepayment` | A prepayment invoice. | |
| `KindFinal` | A final invoice. | `PrepaymentInvoiceNumber`: the prepayment invoice it closes. |
| `KindCorrective` | A corrective invoice. | `CorrectedInvoiceNumber`: the invoice it modifies. |
| `KindProforma` | A proforma invoice. | |
| `KindDeliveryNote` | A delivery note. | |

```go
final := szamlazzhu.Invoice{
	Kind:                    szamlazzhu.KindFinal,
	PrepaymentInvoiceNumber: "E-TESZT-2026-001",
	// ...
}

corrective := szamlazzhu.Invoice{
	Kind:                   szamlazzhu.KindCorrective,
	CorrectedInvoiceNumber: "E-TESZT-2026-002",
	// ...
}
```

An invoice that follows a proforma invoice names it with `ProformaNumber`. A reverse invoice is a request of its own: see [The other invoice requests](invoice-requests.md#reversing-an-invoice).

## The header fields

| Field | What it sets |
| --- | --- |
| `IssueDate`, `FulfillmentDate`, `PaymentDue` | The dates of the document. |
| `PaymentMethod` | How the document is paid: a `PaymentMethod`. |
| `Currency` | The currency of the amounts: a `Currency`, such as `CurrencyHUF`. |
| `Language` | The language the document is issued in: a `Language`, such as `LanguageHungarian`. |
| `Comment` | A comment printed on the document. |
| `ExchangeBank`, `ExchangeRate` | The bank and the rate of a foreign currency. |
| `OrderNumber` | The number of the order the document belongs to. You can look the document up by it later. |
| `ProformaNumber` | The proforma invoice the document follows. |
| `PrepaymentInvoiceNumber` | The prepayment invoice a final invoice closes. |
| `CorrectedInvoiceNumber` | The invoice a corrective invoice modifies. |
| `Prefix` | The prefix of the document number. |
| `ExtraLogo` | The file name of an extra logo, uploaded to your szamlazz.hu account. |
| `CorrectionToPay` | A correction of the amount to pay. A zero is not sent. |
| `Paid` | Whether the document is already paid. |
| `EUVAT` | Whether the buyer is an EU taxpayer outside Hungary. |
| `Template` | The layout of the invoice image: an `InvoiceTemplate`, such as `TemplateTraditional`. |
| `PreviewPDF` | Whether szamlazz.hu only renders a [preview PDF](#a-preview) instead of issuing the document. |
| `SimpleItems` | Whether the invoice image shows simplified items. |

A delivery note and a corrective invoice cannot have simplified items. The client refuses such a document with `ErrSimpleItemsNotAllowed` before it sends anything.

### Dates and amounts

A date is a `date.Date`, and an amount is a `numeric.Decimal`, so no amount goes through a float. `numeric.FromInt` takes a whole number, `numeric.MustParse` a constant with a fraction, and `numeric.Parse` a text that may be invalid:

```go
invoice := szamlazzhu.Invoice{
	IssueDate:    date.Date{Year: 2026, Month: time.February, Day: 9},
	Currency:     szamlazzhu.CurrencyEUR,
	ExchangeBank: "MNB",
	ExchangeRate: numeric.MustParse("395.25"),
	Items: []szamlazzhu.InvoiceItem{{
		Quantity:     numeric.FromInt(2),
		NetUnitPrice: numeric.MustParse("9.99"),
	}},
}
```

`date.Today` is the day in the server's location, which is usually UTC. Shortly after midnight in Budapest, that is still the day before. `date.TodayIn` takes the location:

```go
budapest, err := time.LoadLocation("Europe/Budapest")
today := date.TodayIn(ctx, budapest)
```

An amount is unset only when nothing was assigned to it. An unset amount of an item is sent empty, and szamlazz.hu refuses it, so an amount you forget never becomes a zero on the invoice. Give a zero as `numeric.FromInt(0)`.

### The payment method

The `Payment` constants name the methods szamlazz.hu knows. szamlazz.hu prints the text on the document as it is, so a `PaymentMethod` carries any other method too:

```go
transfer := szamlazzhu.PaymentBankTransfer     // átutalás
onDelivery := szamlazzhu.PaymentCashOnDelivery // utánvét
revolut := szamlazzhu.PaymentMethod("Revolut") // Revolut
```

## The seller

Your account holds the seller's details, so a document needs no `Seller`. A `Seller` overrides some of them for one document: the bank and the account number, the signatory (`SignatoryName`), and the notification email's reply-to address, subject and text.

```go
invoice := szamlazzhu.Invoice{
	Seller: &szamlazzhu.Seller{
		BankName:          "OTP Bank",
		BankAccountNumber: "11111111-22222222-33333333",
		EmailReplyTo:      "billing@example.com",
		EmailSubject:      "Your invoice",
		EmailContent:      "Thank you for your order.",
	},
}
```

## The buyer

szamlazz.hu needs at least the buyer's name and address. To have szamlazz.hu email the document to the buyer, give the address and turn the sending on. `SendEmail` is a pointer, because szamlazz.hu decides when you leave it out:

```go
buyer := &szamlazzhu.Buyer{
	Name:        "Customer Kft.",
	Country:     "Magyarország",
	ZipCode:     "1234",
	City:        "Budapest",
	Address:     "Main Street 1.",
	TaxNumber:   "12345678-1-42",
	Email:       "customer@example.com",
	SendEmail:   new(true),
	PhoneNumber: "+36201234567",
}
```

The other fields are the EU tax number (`TaxNumberEU`), the group identification number (`GroupID`), the Számla Agent's taxpayer code (`TaxPayer`, a pointer such as `new(1)`), a postal address of its own (`PostalName`, `PostalCountry`, `PostalZipCode`, `PostalCity`, `PostalAddress`), the buyer's identifier in your records (`ID`), the signatory (`SignatoryName`), a comment (`Comment`), and the ledger details (`Ledger`, a `BuyerLedger`).

## The items

szamlazz.hu does not calculate: send the net price, the VAT amount and the gross amount of every line, along with the quantity and the unit price.

```go
item := szamlazzhu.InvoiceItem{
	Name:         "Consulting",
	ID:           "SKU-1",
	Quantity:     numeric.FromInt(3),
	QuantityUnit: "hour",
	NetUnitPrice: numeric.FromInt(20000),
	VAT:          szamlazzhu.VATPercent(27),
	NetPrice:     numeric.FromInt(60000),
	VATAmount:    numeric.FromInt(16200),
	GrossAmount:  numeric.FromInt(76200),
	Comment:      "January",
	Ledger: &szamlazzhu.InvoiceItemLedger{
		RevenueLedgerNumber: "911",
		VATLedgerNumber:     "467",
	},
}
```

`DataDeletionCode`, a pointer such as `new(3)`, is the Számla Agent's `torloKod` code for the line.

### The VAT rate

A rate is a percentage, or one of the codes szamlazz.hu names for a line without a percentage. `VATPercent` takes a whole number, and `VATDecimal` a rate with a fraction, or one that comes from a decimal column:

```go
hungarian := szamlazzhu.VATPercent(27)                      // 27
finnish := szamlazzhu.VATDecimal(numeric.MustParse("25.5")) // 25.5
exempt := szamlazzhu.VATAAM                                 // AAM
```

The codes are `VATTAM`, `VATAAM`, `VATEU`, `VATEUK`, `VATMAA`, `VATFAFA`, `VATKAFA`, `VATAKK`, `VATTAHK`, `VATEUT`, `VATEUKT`, `VATKBAET`, `VATKBAUK`, `VATEAM`, `VATATK`, `VATEUFAD37`, `VATEUFADE`, `VATEUE` and `VATHO`.

## A waybill

szamlazz.hu prints a waybill for the document when it has one. Each carrier has its own details:

```go
invoice := szamlazzhu.Invoice{
	Waybill: &szamlazzhu.Waybill{
		Destination: "Budapest",
		Barcode:     "PNTM0000012345",
		Carrier: szamlazzhu.MPL{
			BuyerCode:    "0000012345",
			Weight:       "2.5",
			InsuredValue: numeric.FromInt(25400),
		},
	},
}
```

The carriers are `MPL`, `PPP` (Pick Pack Pont), `Sprinter` and `Transoflex`. A waybill without a carrier fails the request with `ErrCarrierMissing` before anything is sent.

## Attachments

szamlazz.hu sends the files attached to an invoice along with the invoice notification email. An invoice takes up to five of them, as the framework's HTTP client describes a file: one on disk, or one in memory.

```go
invoice := szamlazzhu.Invoice{
	Attachments: []httpclient.Attachment{
		httpclient.AttachFile("storage/app/private/terms.pdf"),
		httpclient.AttachData([]byte("Thank you for your order."), "note.txt"),
	},
}
```

A relative path is under your application's base path. To attach a file of a storage disk, read it and pass its contents to `AttachData`. A sixth attachment fails the request with `ErrTooManyAttachments` before anything is sent.

`AttachFile` reads the file while the request is sent. A file that cannot be read breaks the request off and fails it with a `*ConnectionError`, so check that the file is there first.

## The answer

`GenerateInvoice` returns an `*InvoiceResponse`:

| Field | What it holds |
| --- | --- |
| `Number` | The number of the document. |
| `ID` | The identifier of the document at szamlazz.hu, or zero when it sent none. |
| `NetTotal`, `GrossTotal` | The totals of the document, or nil when szamlazz.hu sent none. |
| `Receivables` | The amount the buyer still owes, or nil when szamlazz.hu sent none. |
| `BuyerAccountURL` | The address where the buyer reaches the document in their szamlazz.hu account. |
| `PDF` | The PDF, when `SZAMLAZZHU_DOWNLOAD_PDF` is on. |
| `StoredPDF` | The path of the PDF on the storage disk, when the client [stored it](stored-files.md). |
| `NotificationFailed` | Whether szamlazz.hu created the document but could not email it to the buyer. |

A request szamlazz.hu refuses fails with an `*AgentError`. See [Answers and errors](answers-and-errors.md).

## A preview

With `PreviewPDF`, szamlazz.hu renders the PDF of the document without issuing it. Use it to show a document before it is final:

```go
preview, err := client.GenerateInvoice(ctx, szamlazzhu.Invoice{
	PreviewPDF: true,
	// ...
})
```

The answer to a preview holds the PDF and the totals, and no invoice number: `Number` is empty. The client does not store the PDF of a preview, because a stored PDF is named after its number.
