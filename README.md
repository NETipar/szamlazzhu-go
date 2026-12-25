# Szamlazz.hu for Laravel Go

[Szamlazz.hu](https://www.szamlazz.hu) invoicing API integration for [Laravel Go](https://github.com/laravel/go) applications. It is the Go port of [`netipar/szamlazzhu`](https://github.com/NETipar/szamlazzhu), the Laravel PHP package, next to [`szamlazzhu-rust`](https://github.com/NETipar/szamlazzhu-rust) for Laravel Rust.

> [!NOTE]
> The package covers the requests of the PHP package: invoices and the documents created like them, receipts, queries, and the taxpayer query. Its tests compare every request with the one the PHP package sends. The package has not run against the real szamlazz.hu yet.

The guides are in English and in Hungarian: see [Documentation](#documentation). Magyar útmutatók: [docs/hu](docs/hu/).

## Installation

Requires Go 1.27+ and Laravel Go 0.5+. Add the module to your application:

```sh
go get github.com/netipar/szamlazzhu-go
```

Then list the package in `bootstrap/app.go`:

```go
package bootstrap

import (
	"github.com/netipar/szamlazzhu-go"
	laravel "go.laravel.com"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{szamlazzhu.New()},
		// ...
	}
}
```

## Configuration

The package reads its settings from the environment:

- `SZAMLAZZHU_API_KEY`: the Számla Agent key of your szamlazz.hu account.
- `SZAMLAZZHU_API_URL`: the address of the Számla Agent endpoint. Defaults to `https://www.szamlazz.hu/szamla/`.
- `SZAMLAZZHU_DOWNLOAD_PDF`: whether szamlazz.hu sends the PDF of a document it creates. Defaults to `true`.
- `SZAMLAZZHU_RESPONSE_TYPE`: `1` for a text response, `2` for an XML response. Defaults to `1`.
- `SZAMLAZZHU_TIMEOUT`: how many seconds to wait for an answer. Defaults to `30`, and `0` waits without a limit.
- `SZAMLAZZHU_CONNECT_TIMEOUT`: how many seconds to wait for the connection. Defaults to `0`, which keeps the HTTP client's own limit.
- `SZAMLAZZHU_AGGREGATOR`: the name of the aggregator the requests come through. Empty by default.
- `SZAMLAZZHU_SAVE_PDF`: whether the client [stores the PDF](#storing-the-pdfs-and-the-answers) of a document szamlazz.hu sends. Defaults to `true`.
- `SZAMLAZZHU_SAVE_RESPONSE_XML`: whether the client stores every answer of the Számla Agent. Defaults to `false`.
- `SZAMLAZZHU_STORAGE_DISK`: the [storage disk](https://laravel.com/go/docs/filesystem) of the stored files. Defaults to the application's default disk.
- `SZAMLAZZHU_SESSION_DRIVER`: where the szamlazz.hu session ID is kept between requests: `cache`, or `none` to keep no session. Defaults to `cache`.
- `SZAMLAZZHU_SESSION_CACHE_STORE`: the cache store that keeps the session ID. Defaults to the application's default store.
- `SZAMLAZZHU_CERT_PATH`: a PEM file of the [certificate authorities](#a-certificate-file-of-your-own) the client trusts in place of the system's. Unset by default.

The names are those of the PHP package, so its `.env` settings carry over. The guide on [coming from the PHP package](docs/en/coming-from-php.md) lists the few differences.

A setting that cannot work, such as a disk your application doesn't have, stops the application from starting.

Your application may change a setting in code. The function runs after the package has read the environment:

```go
szamlazzhu.New(func(cfg *szamlazzhu.Config) {
	cfg.StoragePDFPath = "invoices"
})
```

## Usage

`szamlazzhu.From` returns the client from a request, or from the context a job, a command or a listener receives. Create a document with it:

```go
package invoices

import (
	"github.com/netipar/szamlazzhu-go"
	"go.laravel.com/date"
	"go.laravel.com/numeric"
	"go.laravel.com/web"
)

func Store(r *web.Request) *web.Response {
	today := date.Today(r)

	created, err := szamlazzhu.From(r).GenerateInvoice(r, szamlazzhu.Invoice{
		IssueDate:       today,
		FulfillmentDate: today,
		PaymentDue:      today.AddDays(8),
		PaymentMethod:   szamlazzhu.PaymentBankTransfer,
		Currency:        szamlazzhu.CurrencyHUF,
		Language:        szamlazzhu.LanguageHungarian,
		Seller: &szamlazzhu.Seller{
			BankName:          "OTP Bank",
			BankAccountNumber: "11111111-22222222-33333333",
		},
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
			NetUnitPrice: numeric.MustParse("9999.5"),
			VAT:          szamlazzhu.VATPercent(27),
			NetPrice:     numeric.FromInt(19999),
			VATAmount:    numeric.MustParse("5399.73"),
			GrossAmount:  numeric.MustParse("25398.73"),
		}},
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(created.Number)
}
```

`GenerateInvoice` returns the document's number, its identifier at szamlazz.hu, its totals, and its PDF when `SZAMLAZZHU_DOWNLOAD_PDF` is on. When szamlazz.hu created the invoice but could not email it to the buyer, `NotificationFailed` tells so.

A field you leave out counts as unset. szamlazz.hu does not calculate, so give every item its amounts, and give a zero as `numeric.FromInt(0)`: an amount you forget is sent empty, which szamlazz.hu refuses, instead of becoming a zero on the invoice.

> [!WARNING]
> A request ends with its context. When a visitor leaves the page while szamlazz.hu creates an invoice, the invoice may exist without your application learning its number. Create documents in a [queued job](https://laravel.com/go/docs/queues), or pass `context.WithoutCancel(r)`. The client itself never repeats a request, even when your application's HTTP client is set to retry.

`Kind` selects the other documents szamlazz.hu creates like an invoice: `KindPrepayment`, `KindFinal`, `KindCorrective`, `KindProforma` and `KindDeliveryNote`.

### Errors

A request szamlazz.hu refuses returns an `*AgentError`, which holds the Számla Agent's error code and message. The messages are in Hungarian, as in the szamlazz.hu SDK:

```go
if refused, ok := errors.AsType[*szamlazzhu.AgentError](err); ok {
	// Agent hiba: [57], Hiányzó adat
	slog.WarnContext(r, "Szamlazz.hu refused the invoice.", "code", refused.Code, "message", refused.Message)
}
```

See [Answers and errors](docs/en/answers-and-errors.md) for the others.

### Reversing an invoice, recording payments, deleting a proforma invoice

```go
func Settle(ctx context.Context) error {
	client := szamlazzhu.From(ctx)

	_, err := client.GenerateReverseInvoice(ctx, szamlazzhu.ReverseInvoice{InvoiceNumber: "E-TESZT-2026-001"})
	if err != nil {
		return err
	}

	_, err = client.PayInvoice(ctx, szamlazzhu.InvoicePayment{
		InvoiceNumber: "E-TESZT-2026-002",
		CreditNotes: []szamlazzhu.InvoiceCreditNote{{
			Date:          date.Today(ctx),
			PaymentMethod: szamlazzhu.PaymentCash,
			Amount:        numeric.FromInt(12700),
		}},
	})
	if err != nil {
		return err
	}

	return client.DeleteProforma(ctx, szamlazzhu.Number("D-TESZT-1"))
}
```

A payment request takes up to five credit notes. They are added to the payments szamlazz.hu already holds for the invoice; `Replace: true` makes them replace those.

### Querying an invoice

Look an invoice up by its `Number`, its `OrderNumber` or its `ExternalID`. `InvoiceData` returns the XML szamlazz.hu describes the invoice in, `InvoiceDataWithPDF` adds the PDF, and `InvoicePDF` returns the PDF alone:

```go
data, err := client.InvoiceData(ctx, szamlazzhu.Number("E-TESZT-2026-001"))
document, err := client.InvoicePDF(ctx, szamlazzhu.OrderNumber("ORDER-1"))
```

### Receipts

A receipt is built like an invoice, from its own items and payments:

```go
receipt, err := client.GenerateReceipt(ctx, szamlazzhu.Receipt{
	Prefix:        "NYGTA",
	PaymentMethod: szamlazzhu.PaymentCash,
	Currency:      szamlazzhu.CurrencyHUF,
	Items: []szamlazzhu.ReceiptItem{{
		Name:         "Product name",
		Quantity:     numeric.FromInt(1),
		QuantityUnit: "db",
		NetUnitPrice: numeric.FromInt(10000),
		VAT:          szamlazzhu.VATPercent(27),
		NetPrice:     numeric.FromInt(10000),
		VATAmount:    numeric.FromInt(2700),
		GrossAmount:  numeric.FromInt(12700),
	}},
	CreditNotes: []szamlazzhu.ReceiptCreditNote{{Amount: numeric.FromInt(12700)}},
})
```

`GenerateReverseReceipt`, `SendReceipt` and `ReceiptData` reverse it, have szamlazz.hu email it, and ask for its data.

### Querying a taxpayer

`Taxpayer` asks the tax authority's registry, through szamlazz.hu, about a tax number. Its first eight characters identify the taxpayer:

```go
taxpayer, err := client.Taxpayer(ctx, "12345678-1-42")
if err == nil && taxpayer.Valid {
	// taxpayer.XML holds the taxpayer's name and address.
}
```

### Storing the PDFs and the answers

The client stores the PDF of every document szamlazz.hu sends, as `szamlazzhu/pdf/<number>.pdf` on the storage disk, unless `SZAMLAZZHU_SAVE_PDF` is `false`. The answer's `StoredPDF` tells where the file went.

A PDF that cannot be stored does not fail the request, because the document exists at szamlazz.hu by then and you need its number. The client logs the failure as an error, `StoredPDF` is empty, and the PDF is still in `PDF`.

With `SZAMLAZZHU_SAVE_RESPONSE_XML`, the client also stores every answer of the Számla Agent, refusals included, under `szamlazzhu/xml`. The session cookie is left out of the files.

### Attaching files to an invoice

szamlazz.hu sends the files attached to an invoice along with the invoice notification email. An invoice takes up to five of them, as Laravel's HTTP client describes a file:

```go
invoice := szamlazzhu.Invoice{
	Attachments: []httpclient.Attachment{
		httpclient.AttachFile("storage/app/private/terms.pdf"),
		httpclient.AttachData([]byte("Thank you for your order."), "note.txt"),
	},
}
```

### Custom headers

`WithHeader` returns a copy of the client that sends a header of its own with every request:

```go
client.WithHeader("X-Partner", "acme").GenerateInvoice(ctx, szamlazzhu.Invoice{})
```

To send a header with every request of your application, set `cfg.Headers` in the function you pass to `szamlazzhu.New`.

### Another szamlazz.hu account

`NewClient` returns a client with settings of its own, such as the API key of a tenant:

```go
cfg := szamlazzhu.From(ctx).Config()
cfg.APIKey = "the-key-of-the-tenant"

tenant, err := szamlazzhu.NewClient(cfg)
```

### A certificate file of your own

`SZAMLAZZHU_CERT_PATH` names a PEM file of certificate authorities, by a path relative to your application. The client then trusts only those when it connects to szamlazz.hu. A file that cannot be read, or that holds no certificate, stops the application from starting.

### Logging

The client writes to your application's [log](https://laravel.com/go/docs/logging): each request and each stored file at `debug`, an invoice szamlazz.hu could not email to the buyer at `warning`, and a file that could not be stored at `error`. The API key, the session ID and the documents never reach the log. To see the `debug` lines, raise the package's level:

```ini
LOG_LEVEL=info,szamlazzhu-go=debug
```

### Faking szamlazz.hu in your tests

The requests go through Laravel's [HTTP client](https://laravel.com/go/docs/http-client), so `httpclienttest` answers them in your application's tests. A created invoice comes back with its number in the `szlahu_szamlaszam` header and its PDF as the body:

```go
func TestAnInvoiceIsCreated(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{szamlazzhu.New()}}, laraveltest.FakeDisk())
	agent := httpclienttest.New(client).Respond("www.szamlazz.hu/*", httpclienttest.Text("%PDF-1.4").
		WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001").
		WithHeader("Content-Type", "application/pdf"))

	client.Post("/invoices", nil).AssertOK().AssertSee("E-TESZT-2026-001")

	agent.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasFile("action-xmlagentxmlfile", "action-xmlagentxmlfile.xml")
	})
}
```

The client stores the PDF of the faked answer too. `laraveltest.FakeDisk()` keeps it out of your application's storage.

## Documentation

| Topic | English | Magyar |
| --- | --- | --- |
| Configuration | [Configuration](docs/en/configuration.md) | [Konfiguráció](docs/hu/konfiguracio.md) |
| Invoices | [Invoices](docs/en/invoices.md) | [Számlák](docs/hu/szamlak.md) |
| Reverse, pay, delete, query | [The other invoice requests](docs/en/invoice-requests.md) | [További számlakérések](docs/hu/tovabbi-szamlakeresek.md) |
| Receipts | [Receipts](docs/en/receipts.md) | [Nyugták](docs/hu/nyugtak.md) |
| Taxpayer query | [Querying a taxpayer](docs/en/taxpayer.md) | [Adózó lekérdezése](docs/hu/adozo-lekerdezes.md) |
| Answers and errors | [Answers and errors](docs/en/answers-and-errors.md) | [Válaszok és hibák](docs/hu/valaszok-es-hibak.md) |
| Stored files | [Stored files](docs/en/stored-files.md) | [Mentett fájlok](docs/hu/mentett-fajlok.md) |
| Session, headers, certificate, logging | [The connection](docs/en/connection.md) | [A kapcsolat](docs/hu/kapcsolat.md) |
| Testing | [Testing](docs/en/testing.md) | [Tesztelés](docs/hu/teszteles.md) |
| Coming from the PHP package | [Coming from the PHP package](docs/en/coming-from-php.md) | [Áttérés a PHP-csomagról](docs/hu/atteres-a-php-csomagrol.md) |

## Testing

```sh
go test -race ./...
```

The tests fake szamlazz.hu, and compile the examples of this README and of the guides. The tests in `live_test.go` call the real szamlazz.hu, and are skipped unless you give a Számla Agent key. They only send requests that issue no document: a taxpayer query, queries for an invoice that does not exist, and an invoice preview. Use the key of a test account all the same:

```sh
SZAMLAZZHU_LIVE_API_KEY=... go test -run TestLive -count=1 -v .
```

## Contributing

Please review the [contributing guide](.github/CONTRIBUTING.md) before opening a pull request.

## Security Vulnerabilities

Please review the [security policy](.github/SECURITY.md) on how to report security vulnerabilities.

## Changelog

See [CHANGELOG.md](CHANGELOG.md).

## License

The MIT License (MIT). See [LICENSE.md](LICENSE.md).
