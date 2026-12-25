# Stored files

The client keeps two kinds of files on a [storage disk](https://laravel.com/go/docs/filesystem) of your application: the PDFs of the documents, and, when you ask for it, the answers of the Számla Agent.

## The PDFs

The client stores the PDF of every document szamlazz.hu sends, as `szamlazzhu/pdf/<number>.pdf`. That covers a created or reversed invoice, a created or reversed receipt, and the PDF a query returns. The answer tells where the file went:

```go
created, err := client.GenerateInvoice(ctx, szamlazzhu.Invoice{})
if err == nil {
	// szamlazzhu/pdf/E-TESZT-2026-001.pdf
	slog.InfoContext(ctx, "The invoice is created.", "pdf", created.StoredPDF)
}
```

The path is relative to the disk, so the `storage` package reads the file and gives a temporary URL for it, and `web.DiskDownload` serves it as a download:

```go
func Download(r *web.Request) *web.Response {
	// Verify that the user may see this invoice...

	return web.DiskDownload(storage.From(r), "szamlazzhu/pdf/E-TESZT-2026-001.pdf", "Invoice.pdf")
}
```

There is no PDF to store when `SZAMLAZZHU_DOWNLOAD_PDF` is off, because szamlazz.hu sends none; the two queries that ask for a PDF, `InvoicePDF` and `InvoiceDataWithPDF`, still get theirs. To keep the PDFs in the answer without storing them, set `SZAMLAZZHU_SAVE_PDF` to `false`.

## The answers

With `SZAMLAZZHU_SAVE_RESPONSE_XML`, the client stores every answer of the Számla Agent, refusals included, to help you find out what szamlazz.hu answered. A file is named after what the answer is about, its form, and the time it arrived, in the server's time zone. The time has microseconds, so two answers of the same second have files of their own:

```text
szamlazzhu/xml/response-invoice-text-2026-02-09_14-30-00-123456.xml
szamlazzhu/xml/response-error-invoice-text-2026-02-09_14-31-12-004518.xml
szamlazzhu/xml/response-receipt-xml-2026-02-09_14-32-40-870021.xml
szamlazzhu/xml/response-proforma-xml-2026-02-09_14-32-58-310094.xml
szamlazzhu/xml/response-taxpayer-xml-2026-02-09_14-33-05-562207.xml
```

An XML answer is stored as it arrived. A text answer has no document of its own, so the client writes its headers and its body into one, with a PDF body as base64 text. It does the same with an answer that should be XML but is not, as a refusal may be:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<response>
  <headers>
    <content-type>application/pdf</content-type>
    <szlahu_szamlaszam>E-TESZT-2026-001</szlahu_szamlaszam>
  </headers>
  <body>JVBERi0xLjQ=</body>
</response>
```

The session cookie is left out of the file. The file still holds everything else szamlazz.hu answered, the document included, so store the answers only where that data may be kept.

## The disk and the directories

The files go to the application's default disk, which `FILESYSTEM_DISK` names. `SZAMLAZZHU_STORAGE_DISK` names another disk. A disk your application doesn't have stops the application from starting.

The directories are the `StoragePDFPath` and `StorageXMLPath` settings, which your application sets in the function it passes to `szamlazzhu.New`:

```go
szamlazzhu.New(func(cfg *szamlazzhu.Config) {
	cfg.StorageDisk = "s3"
	cfg.StoragePDFPath = "invoices"
	cfg.StorageXMLPath = "invoices/answers"
})
```

On a host whose local disk does not outlive a deployment, keep the files on an object storage disk.

## When a file cannot be stored

Storing a file never fails a request. By the time the client stores a PDF, the document exists at szamlazz.hu, and your application needs its number whatever happens to the file. So when the disk cannot be written, or the document's number is not a plain file name:

- the request succeeds, and the answer holds the document's number and its PDF,
- `StoredPDF` is empty,
- the client logs the failure as an error, with the path of the file.

Check `StoredPDF` where your application relies on the stored file:

```go
func Issue(ctx context.Context, invoice szamlazzhu.Invoice) (string, error) {
	created, err := szamlazzhu.From(ctx).GenerateInvoice(ctx, invoice)
	if err != nil {
		return "", err
	}

	if created.StoredPDF == "" && len(created.PDF) > 0 {
		// The package's disk failed: keep the PDF somewhere else.
		err := storage.Use("local").Put(ctx, "fallback/"+created.Number+".pdf", created.PDF)
		if err != nil {
			slog.ErrorContext(ctx, "The PDF is lost.", "number", created.Number, "error", err)
		}
	}

	return created.Number, nil
}
```

A PDF that is lost this way is not gone for good: `InvoicePDF` asks szamlazz.hu for it again.

## In your tests

The client stores the PDF of a [faked answer](testing.md) too. Fake the disk, and assert on the stored file:

```go
func TestThePDFIsStored(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{szamlazzhu.New()}}, laraveltest.FakeDisk())
	httpclienttest.New(client).Respond("www.szamlazz.hu/*", httpclienttest.Text("%PDF-1.4").
		WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001").
		WithHeader("Content-Type", "application/pdf"))

	client.Post("/invoices", nil).AssertOK()

	client.Disk("local").AssertContents("szamlazzhu/pdf/E-TESZT-2026-001.pdf", "%PDF-1.4")
}
```

`laraveltest.FakeDisk()` fakes the default disk, which is `local` unless `FILESYSTEM_DISK` says otherwise. In your application, pass it to your own `tests.New`.
