# The other invoice requests

Besides creating a document, the client reverses an invoice, records payments on it, deletes a proforma invoice, and asks for the data and the PDF of an invoice.

## Reversing an invoice

A reverse (storno) invoice names the invoice it reverses. Its dates, its comment and its layout (`Template`) are optional:

```go
func Reverse(ctx context.Context, number string) (string, error) {
	today := date.Today(ctx)

	reversed, err := szamlazzhu.From(ctx).GenerateReverseInvoice(ctx, szamlazzhu.ReverseInvoice{
		InvoiceNumber:   number,
		IssueDate:       today,
		FulfillmentDate: today,
		Comment:         "Cancelled order",
	})
	if err != nil {
		return "", err
	}

	return reversed.Number, nil
}
```

The answer is an `*InvoiceResponse`, as for a created invoice: the number of the reverse invoice, its totals, and its PDF.

## Recording payments

A payment request names the invoice and holds up to five credit notes, each with its day, its amount, and how it was paid:

```go
_, err = client.PayInvoice(ctx, szamlazzhu.InvoicePayment{
	InvoiceNumber: "E-TESZT-2026-001",
	CreditNotes: []szamlazzhu.InvoiceCreditNote{
		{
			Date:          date.Date{Year: 2026, Month: time.February, Day: 10},
			Amount:        numeric.FromInt(10000),
			PaymentMethod: szamlazzhu.PaymentCash,
			Description:   "First instalment",
		},
		{
			Date:   date.Date{Year: 2026, Month: time.February, Day: 20},
			Amount: numeric.FromInt(15400),
		},
	},
})
```

A credit note is paid by bank transfer unless it says otherwise. Its amount is sent with two decimals, and a zero amount is not sent.

The credit notes are added to the payments szamlazz.hu already holds for the invoice; `Replace: true` makes them replace those. A sixth credit note fails the request with `ErrTooManyCreditNotes` before anything is sent.

## Deleting a proforma invoice

A proforma invoice is deleted by its number, or by the number of the order it was issued for:

```go
err = client.DeleteProforma(ctx, szamlazzhu.Number("D-TESZT-2026-001"))

err = client.DeleteProforma(ctx, szamlazzhu.OrderNumber("ORDER-1"))
```

## Asking for an invoice

Look an invoice up by its number, by the number of its order, or by its external identifier:

```go
byNumber := szamlazzhu.Number("E-TESZT-2026-001")
byOrder := szamlazzhu.OrderNumber("ORDER-1")
byExternalID := szamlazzhu.ExternalID("shop-42")
```

An empty external identifier fails the request with `ErrExternalIDEmpty` before anything is sent.

### The data of an invoice

`InvoiceData` returns the XML document szamlazz.hu describes the invoice in: its header, its seller and buyer, its items and its totals. `InvoiceDataWithPDF` asks for the PDF along with it:

```go
data, err := client.InvoiceDataWithPDF(ctx, szamlazzhu.OrderNumber("ORDER-1"))
if err == nil {
	slog.InfoContext(ctx, "Found the invoice.", "number", data.Number, "xml", len(data.XML), "pdf", len(data.PDF))
}
```

The answer is an `*InvoiceData`:

| Field | What it holds |
| --- | --- |
| `Number` | The number of the invoice. |
| `XML` | The document that holds the invoice's data. |
| `PDF` | The PDF, when the query asked for it. |
| `StoredPDF` | The path of the PDF on the storage disk, when the client [stored it](stored-files.md). |

The package does not read the document into types of its own: `XML` is the answer as it arrived, for `encoding/xml` or the XML reader your application uses.

### The PDF of an invoice

`InvoicePDF` returns the PDF alone, whatever `SZAMLAZZHU_DOWNLOAD_PDF` says:

```go
func Download(r *web.Request) *web.Response {
	// Verify that the user may see this invoice...

	document, err := szamlazzhu.From(r).InvoicePDF(r, szamlazzhu.Number("E-TESZT-2026-001"))
	if err != nil {
		return web.Fail(err)
	}

	return web.Attachment("invoice.pdf", bytes.NewReader(document.PDF))
}
```

`InvoiceDataWithPDF` and `InvoicePDF` [store the PDF](stored-files.md) they receive, as a created invoice does.
