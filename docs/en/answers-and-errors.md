# Answers and errors

Every request of the client returns the answer of szamlazz.hu read into a type, or an error that tells what stopped the request.

## The answers

| Request | Answer |
| --- | --- |
| `GenerateInvoice`, `GenerateReverseInvoice`, `PayInvoice`, `InvoicePDF` | [`*InvoiceResponse`](invoices.md#the-answer) |
| `InvoiceData`, `InvoiceDataWithPDF` | [`*InvoiceData`](invoice-requests.md#the-data-of-an-invoice) |
| `DeleteProforma` | nothing but the error |
| `GenerateReceipt`, `GenerateReverseReceipt`, `SendReceipt`, `ReceiptData` | [`*ReceiptResponse`](receipts.md#the-answer) |
| `Taxpayer` | [`*TaxpayerResponse`](taxpayer.md#the-answer) |

The answer is nil when there is an error.

### An invoice szamlazz.hu could not email

When szamlazz.hu creates an invoice but cannot email it to the buyer, the request does not fail: the invoice exists. `NotificationFailed` tells that it happened, and the client logs a warning.

```go
created, err := client.GenerateInvoice(ctx, szamlazzhu.Invoice{})
if err == nil && created.NotificationFailed {
	// Send the invoice to the buyer some other way.
}
```

## The errors

An error is one of the package's `Err` variables, which `errors.Is` matches, or one of its types, which `errors.AsType` finds. The messages are in Hungarian, as in the szamlazz.hu SDK.

### Before anything is sent

| Error | When | Message |
| --- | --- | --- |
| `ErrSimpleItemsNotAllowed` | A delivery note or a corrective invoice asks for simplified items. | `Egyszerűsített számlaképet szállítólevél és helyesbítő számla esetén nem lehet használni` |
| `ErrTooManyAttachments` | An invoice holds more than five attachments. | `Egy számlához legfeljebb 5 fájl csatolható` |
| `ErrTooManyCreditNotes` | A payment request or a receipt holds more than five credit notes. | `Egy kérésben legfeljebb 5 jóváírás rögzíthető` |
| `ErrCarrierMissing` | A waybill has no carrier. | `A fuvarlevélhez nincs futárszolgálat megadva` |
| `ErrExternalIDEmpty` | A query by external identifier has an empty identifier. | `A külső számlaazonosító üres` |
| `*InvalidXMLError` | A value holds something XML cannot carry, such as a control character or invalid UTF-8. `Element` names the XML element. | `Az összeállított XML nem érvényes: …` |

### On the way

| Error | When | Message |
| --- | --- | --- |
| `*ConnectionError` | The request did not reach szamlazz.hu, no answer arrived in time, the context ended, or the request could not be sent as it is. `Err` is the HTTP client's error. | `Sikertelen kapcsolódás - …` |

A cache that fails is not an error: see [The session](connection.md#the-session).

### In the answer

| Error | When | Message |
| --- | --- | --- |
| `*AgentError` | The Számla Agent refused the request. It holds the agent's error code and message. | `Agent hiba: [57], …` |
| `*TaxpayerError` | The taxpayer query was refused. Its code is a word. | `Agent hiba: [INVALID_REQUEST], …` |
| `ErrSystemDown` | szamlazz.hu is under maintenance. | `Az oldal jelenleg karbantartás alatt áll. Kérjük, látogass vissza pár perc múlva.` |
| `ErrEmptyResponse` | The answer has no body. | `A Számla Agent válaszában nincs tartalom!` |
| `ErrInvalidResponse` | The answer isn't the Számla Agent's, but, say, the error page of a server in between. The request [may have arrived](#a-request-that-may-have-arrived) all the same. | `Érvénytelen válasz!` |
| `*ResponseXMLError` | The XML of the answer cannot be read. | `A válasz XML feldolgozása sikertelen: …` |

The Számla Agent tells a refusal in the `szlahu_error` response headers, or in an XML body alone, as it does when a query fails. The client reads both into an `*AgentError`.

### In the settings

A `*CertificateError` is not the error of a request. A [certificate file](connection.md#a-certificate-file-of-your-own) that cannot be used stops the application from starting, and fails `szamlazzhu.NewClient`. Its message is `A megadott certifikációs fájl nem használható …`.

## Handling an error

Handle the errors your application can do something about, and return the rest:

```go
func Store(r *web.Request) *web.Response {
	ctx := context.WithoutCancel(r)

	created, err := szamlazzhu.From(ctx).GenerateInvoice(ctx, szamlazzhu.Invoice{})
	if refused, ok := errors.AsType[*szamlazzhu.AgentError](err); ok {
		// szamlazz.hu refused the document: tell the user why.
		return web.Abortf(http.StatusUnprocessableEntity, "Refused (%d): %s", refused.Code, refused.Message)
	}
	if errors.Is(err, szamlazzhu.ErrSystemDown) {
		// Nothing is wrong with the document: try again later.
		return web.Abortf(http.StatusServiceUnavailable, "szamlazz.hu is under maintenance.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(created.Number)
}
```

`web.Fail` [reports](https://laravel.com/go/docs/errors) the error and answers with a `500`. A job returns the error, which fails its attempt.

### The agent's error code

`AgentError` holds the Számla Agent's code, or zero when it sent none, and its message as szamlazz.hu wrote it:

```go
refused := &szamlazzhu.AgentError{Code: 57, Message: "Hiányzó adat"}

message := refused.Error() // Agent hiba: [57], Hiányzó adat
```

### A request that may have arrived

A `*ConnectionError` whose `Err` is a `*httpclient.ConnectionError` does not tell whether szamlazz.hu received the request. When the answer did not arrive in time, szamlazz.hu may have created the document all the same, and sending the request again would create a second one. The same goes for `ErrInvalidResponse`.

Give every invoice the `OrderNumber` of your own order, and ask for the invoice by it before you send the request again:

```go
func Issue(ctx context.Context, invoice szamlazzhu.Invoice) (string, error) {
	client := szamlazzhu.From(ctx)

	created, err := client.GenerateInvoice(ctx, invoice)
	if _, ok := errors.AsType[*httpclient.ConnectionError](err); ok || errors.Is(err, szamlazzhu.ErrInvalidResponse) {
		// The invoice may exist: look for it before trying again.
		existing, lookupErr := client.InvoiceData(ctx, szamlazzhu.OrderNumber(invoice.OrderNumber))
		if lookupErr == nil {
			return existing.Number, nil
		}
	}
	if err != nil {
		return "", err
	}

	return created.Number, nil
}
```

When it was the context that ended, this query fails too, and the next attempt has to ask.

When you issue other documents with the same order number, such as a proforma invoice, the query may find one of those. Then check in the `XML` that the document it found is the invoice.

A receipt has a `CallID` for the same purpose: see [Avoiding a duplicate](receipts.md#avoiding-a-duplicate).

### A job that runs again

A [queued job](https://laravel.com/go/docs/queues) runs once by default, and again when its options set `Tries` or when you retry it after it failed. Have it ask for the invoice first, on every attempt:

```go
package jobs

import (
	"context"
	"errors"

	"github.com/netipar/szamlazzhu-go"
)

// CreateInvoice creates the invoice of an order, unless there is one already.
type CreateInvoice struct {
	OrderNumber string
}

func (j CreateInvoice) Handle(ctx context.Context) error {
	client := szamlazzhu.From(ctx)

	_, err := client.InvoiceData(ctx, szamlazzhu.OrderNumber(j.OrderNumber))
	if err == nil {
		// An earlier attempt created the invoice.
		return nil
	}
	if _, refused := errors.AsType[*szamlazzhu.AgentError](err); !refused {
		// Whether the invoice exists is still unknown.
		return err
	}

	_, err = client.GenerateInvoice(ctx, szamlazzhu.Invoice{
		OrderNumber: j.OrderNumber,
		// ...
	})

	return err
}
```

### A file that could not be stored

Storing a PDF or an answer never fails a request, because the document exists at szamlazz.hu by then. See [Stored files](stored-files.md#when-a-file-cannot-be-stored).
