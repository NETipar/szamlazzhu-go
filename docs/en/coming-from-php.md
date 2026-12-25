# Coming from the PHP package

This package is the Go port of [`netipar/szamlazzhu`](https://github.com/NETipar/szamlazzhu), the Laravel PHP package. It sends the same requests, and its settings keep their names. This guide lists what reads differently.

## The client

The PHP package's `Client` is `*szamlazzhu.Client` here, which `szamlazzhu.From` returns from a request or from any other context of your application. Every method takes that context first. The requests keep their names, with these differences:

| PHP package | This package |
| --- | --- |
| `generateInvoice`, `generatePrePaymentInvoice`, `generateFinalInvoice`, `generateCorrectiveInvoice`, `generateProforma`, `generateDeliveryNote` | `GenerateInvoice`, with the document's kind in `Kind` |
| `generateReverseInvoice` | `GenerateReverseInvoice` |
| `payInvoice` | `PayInvoice` |
| `deleteProforma` | `DeleteProforma` |
| `getInvoiceData` | `InvoiceData`, or `InvoiceDataWithPDF` in place of `$downloadPdf` |
| `getInvoicePdf` | `InvoicePDF` |
| `generateReceipt`, `generateReverseReceipt`, `sendReceipt` | `GenerateReceipt`, `GenerateReverseReceipt`, `SendReceipt` |
| `getReceiptData`, `getReceiptPdf` | `ReceiptData`: the two send the same request |
| `getTaxPayer` | `Taxpayer` |
| `addCustomHeader` | `WithHeader`, which returns a copy of the client |

In PHP, a visitor who leaves the page does not stop a request to szamlazz.hu. Here a request ends with its context, so create documents in a job, or [detach the context from the visitor](connection.md#the-context-of-a-request).

## The documents

- **One invoice type.** `Invoice` stands for the PHP package's `Invoice`, `PrePaymentInvoice`, `FinalInvoice`, `CorrectiveInvoice`, `Proforma` and `DeliveryNote`. `Kind` selects the document: `KindInvoice`, `KindPrepayment`, `KindFinal`, `KindCorrective`, `KindProforma` or `KindDeliveryNote`.
- **No header object.** The fields of `getHeader()` are on the document itself: `$invoice->getHeader()->setPaymentMethod(...)` is the `PaymentMethod` field.
- **Struct literals.** There are no setters. `setIssueDate` is the `IssueDate` field, and `addItem` is an element of `Items`.
- **Unset fields.** A field you leave out is what `null` is in PHP. `SendEmail`, `TaxPayer`, `ContinuedFulfillment` and `DataDeletionCode` are pointers, so that a `false` or a zero can be sent too: `new(false)`, `new(0)`. An amount is unset only when nothing was assigned to it, and a zero is `numeric.FromInt(0)`.
- **A request has its own type.** A reverse invoice is a `ReverseInvoice` that names the invoice, a payment is an `InvoicePayment` with its `InvoiceCreditNote`s, an emailed receipt is a `ReceiptEmail`, and a query takes a `Number`, an `OrderNumber` or an `ExternalID` in place of a text and a `LookupType`.
- **Payments.** `setAdditive(false)` is `Replace: true`.
- **Dates and amounts.** A date is a `date.Date`, not text, and an amount is a `numeric.Decimal`, not a float.
- **The VAT rate.** `VATPercent(27)` and `VATDecimal` take any percentage; the codes are constants such as `VATAAM`.
- **Attachments.** `addAttachment($path)` is an element of `Attachments`, `httpclient.AttachFile(path)`. `httpclient.AttachData` attaches a file in memory.

```go
invoice := szamlazzhu.Invoice{
	Kind:          szamlazzhu.KindProforma,
	IssueDate:     date.Date{Year: 2026, Month: time.February, Day: 9},
	PaymentMethod: szamlazzhu.PaymentBankTransfer,
	Items: []szamlazzhu.InvoiceItem{{
		Name: "Product name",
		VAT:  szamlazzhu.VATPercent(27),
		// ...
	}},
}
```

The APIs the PHP package's README lists as deprecated are not ported.

## The answers

The PHP package answers every request with an `ApiResponse`. Here a request returns an answer and an error, and each kind of answer has its own type:

| PHP package | This package |
| --- | --- |
| `isSuccess()`, `isFailed()` | Whether the error is nil. |
| `getErrorCode()`, `getErrorMsg()`, the exceptions | The error, such as an `*AgentError` with its `Code` and `Message`. |
| `getDocumentNumber()` | `Number` |
| `getPdfFile()`, `toPdf()` | `PDF` |
| `toXml()` | `XML` on the answers that are XML documents |
| `hasInvoiceNotificationSendError()` | `NotificationFailed` |
| `toArray()`, `toJson()` | Not there: read `XML` with `encoding/xml`. |

The data of an invoice, the items of a receipt and the data of a taxpayer are not read into types: `XML` holds the answer as it arrived.

## The errors

The PHP package's exception classes are error values and types here. Their messages are the same Hungarian messages.

| PHP package | This package |
| --- | --- |
| `ConnectionException` | `*ConnectionError` |
| `ResponseException` | `*AgentError`, `*TaxpayerError`, `ErrSystemDown`, `ErrEmptyResponse`, `ErrInvalidResponse`, `*ResponseXMLError` |
| `ValidationException` | `ErrSimpleItemsNotAllowed`, `ErrExternalIDEmpty` |
| `InvalidArgumentException` of `addAttachment` | `ErrTooManyAttachments`, when the request is sent |
| `XmlBuildException` | `*InvalidXMLError` |

Four cases fail here that pass in the PHP package:

- More than five credit notes fail with `ErrTooManyCreditNotes`: `addCreditNote` of the PHP package keeps the first five and drops the rest.
- An attachment that cannot be read when the request is sent fails with a `*ConnectionError`: the PHP package leaves it out and logs a warning.
- A certificate file that cannot be read stops the application from starting, with a `*CertificateError`: the PHP package ignores it.
- The deletion of a proforma invoice fails with `ErrInvalidResponse` when the answer isn't the Számla Agent's, such as the error page of a proxy: the PHP package takes any answer without an error for a success.

## Settings

The `SZAMLAZZHU_*` variables keep their names and their defaults, with these differences:

| Setting | Difference |
| --- | --- |
| `SZAMLAZZHU_SESSION_DRIVER` | `cache`, or `none`. The `file` and `database` drivers are not there: the framework's cache has database and Redis stores of its own. Write `null` as `none`, because the environment reads `null` as no value. |
| `SZAMLAZZHU_SESSION_DISK`, `SZAMLAZZHU_SESSION_TABLE` | Not there, and neither is the migration. |
| `SZAMLAZZHU_STORAGE_DISK` | Without it, the files go to the application's default disk, not always to `local`. |
| `SZAMLAZZHU_SAVE_REQUEST_XML` | Not there. A request holds the API key, and the PHP package does not store it either. |
| `SZAMLAZZHU_LOG_CHANNEL` | Not there. The client writes to the application's log, where `LOG_LEVEL` filters it as `szamlazzhu-go`. |
| `storage.pdf_path`, `storage.xml_path`, `session.cache_prefix`, `session.ttl` | The `StoragePDFPath`, `StorageXMLPath`, `SessionCachePrefix` and `SessionTTL` fields of `szamlazzhu.Config`, set in the function you pass to `szamlazzhu.New`. |

There is no configuration file to publish, and no facade: see [Configuration](configuration.md). A value the package cannot use stops the application from starting.

## Stored files

- A stored answer leaves out the session cookie, and an XML answer is stored as it arrived, without the response headers the PHP package adds to it.
- The time in the name of a stored answer has microseconds, so two answers of the same second do not overwrite each other.
- A file that cannot be stored does not fail the request, and `StoredPDF` tells whether the PDF was stored.

## What the two packages share

The request documents are the same: the tests of this package compare every request with the XML the PHP package sends for the same document.
