# Testing

The client sends its requests through the framework's [HTTP client](https://laravel.com/go/docs/http-client), so `httpclienttest` answers them in your application's tests: no test has to talk to szamlazz.hu.

## Faking szamlazz.hu

Answer every request to szamlazz.hu with a fake response, and let any other outgoing request fail:

```go
func TestAnInvoiceIsCreated(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{szamlazzhu.New()}}, laraveltest.FakeDisk())
	agent := httpclienttest.New(client).
		Respond("www.szamlazz.hu/*", httpclienttest.Text("%PDF-1.4").
			WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001").
			WithHeader("szlahu_nettovegosszeg", "20000").
			WithHeader("szlahu_bruttovegosszeg", "25400").
			WithHeader("Content-Type", "application/pdf")).
		PreventStrayRequests()

	client.Post("/invoices", nil).AssertOK().AssertSee("E-TESZT-2026-001")

	agent.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasFile("action-xmlagentxmlfile", "action-xmlagentxmlfile.xml")
	})
}
```

In your application, `tests.New(t)` builds the client from your own options. The examples below call that client `app`.

A test without a fake sends its requests to the real szamlazz.hu, with the API key of your `.env` file. Clear the key for every test in your application's `tests/tests.go`, along with the storing of PDFs if your tests don't need it:

```go
laraveltest.Env(map[string]string{
	"SZAMLAZZHU_API_KEY":  "",
	"SZAMLAZZHU_SAVE_PDF": "false",
})
```

The queue runs its jobs at once in the tests, so the same fake answers a document that a [queued job](https://laravel.com/go/docs/queues) creates.

## The answers to fake

### A created invoice

szamlazz.hu answers an invoice request with the document's details in the `szlahu_*` response headers and its PDF as the body:

| Header | What the client reads from it |
| --- | --- |
| `szlahu_szamlaszam` | `Number` |
| `szlahu_id` | `ID` |
| `szlahu_nettovegosszeg`, `szlahu_bruttovegosszeg` | `NetTotal`, `GrossTotal` |
| `szlahu_kintlevoseg` | `Receivables` |
| `szlahu_vevoifiokurl` | `BuyerAccountURL`, percent-encoded |
| `Content-Type: application/pdf` | The body is the PDF. |

With `SZAMLAZZHU_RESPONSE_TYPE` set to `2`, the body is an XML document instead, which holds the PDF as base64 text in a `pdf` element.

A text answer needs at least one `szlahu_*` header and a body, or the client refuses it. The empty `200` that a fake gives to a request no pattern matches fails with `ErrEmptyResponse`.

### A refused request

A refusal carries the error in the headers. The message is percent-encoded, with `+` for a space:

```go
httpclienttest.New(app).Respond("www.szamlazz.hu/*", httpclienttest.Text("xmlagentresponse=ERROR").
	WithHeader("szlahu_error_code", "57").
	WithHeader("szlahu_error", "Hi%C3%A1nyz%C3%B3+adat"))

// The client fails with an *AgentError: "Agent hiba: [57], Hiányzó adat".
app.Post("/invoices", nil).AssertServerError()
```

Other failures have fakes of their own. The header `szlahu_down` with the value `true` is szamlazz.hu under maintenance, and `httpclienttest.FailedConnection()` is a request that never arrives:

```go
httpclienttest.New(app).Respond("www.szamlazz.hu/*", httpclienttest.FailedConnection())
```

An application takes one fake. To answer one request after the other, give it a `httpclienttest.NewSequence` of answers.

### An invoice query

`InvoiceData` is answered with the XML of the invoice, with its number in the `szlahu_szamlaszam` header and its PDF, when asked for, as base64 text in a `pdf` element:

```go
answer := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<szamla xmlns="http://www.szamlazz.hu/szamla">
  <alap>
    <szamlaszam>E-TESZT-2026-001</szamlaszam>
  </alap>
  <pdf>JVBERi0xLjQ=</pdf>
</szamla>`).
	WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001").
	WithHeader("Content-Type", "application/xml")
```

A query that fails is answered with a document of another kind, which tells the error by itself, without the error headers. The client fails with an `*AgentError`, whose code is `7` here:

```go
refused := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<xmlszamlavalasz xmlns="http://www.szamlazz.hu/xmlszamlavalasz">
  <sikeres>false</sikeres>
  <hibakod>7</hibakod>
  <hibauzenet>Hiányzó adat: számla xml (ismeretlen számlaszám).</hibauzenet>
</xmlszamlavalasz>`).
	WithHeader("Content-Type", "application/xml")
```

### A receipt

A receipt request is answered with an XML document that tells whether it succeeded:

```go
created := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<xmlnyugtavalasz xmlns="http://www.szamlazz.hu/xmlnyugtavalasz">
  <sikeres>true</sikeres>
  <nyugta>
    <alap>
      <id>123456</id>
      <nyugtaszam>NYGTA-2026-001</nyugtaszam>
      <tipus>NY</tipus>
      <stornozott>false</stornozott>
    </alap>
  </nyugta>
  <nyugtaPdf>JVBERi0xLjQ=</nyugtaPdf>
</xmlnyugtavalasz>`).
	WithHeader("Content-Type", "application/xml")

refused := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<xmlnyugtavalasz xmlns="http://www.szamlazz.hu/xmlnyugtavalasz">
  <sikeres>false</sikeres>
  <hibakod>57</hibakod>
  <hibauzenet>Hiányzó adat</hibauzenet>
</xmlnyugtavalasz>`).
	WithHeader("Content-Type", "application/xml")
```

### A taxpayer

The taxpayer query is answered with the tax authority's document. The query succeeded when its `funcCode` is `OK`:

```go
answer := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<QueryTaxpayerResponse>
  <result>
    <funcCode>OK</funcCode>
  </result>
  <taxpayerValidity>true</taxpayerValidity>
</QueryTaxpayerResponse>`).
	WithHeader("Content-Type", "application/xml")
```

## Asserting on what was sent

Every request posts its XML document as a file, in a form field of its own:

| Request | Form field |
| --- | --- |
| `GenerateInvoice` | `action-xmlagentxmlfile` |
| `GenerateReverseInvoice` | `action-szamla_agent_st` |
| `PayInvoice` | `action-szamla_agent_kifiz` |
| `DeleteProforma` | `action-szamla_agent_dijbekero_torlese` |
| `InvoiceData`, `InvoiceDataWithPDF` | `action-szamla_agent_xml` |
| `InvoicePDF` | `action-szamla_agent_pdf` |
| `GenerateReceipt` | `action-szamla_agent_nyugta_create` |
| `GenerateReverseReceipt` | `action-szamla_agent_nyugta_storno` |
| `SendReceipt` | `action-szamla_agent_nyugta_send` |
| `ReceiptData` | `action-szamla_agent_nyugta_get` |
| `Taxpayer` | `action-szamla_agent_taxpayer` |

The file's name is the field's name with `.xml`. The attachments of an invoice follow as `attachfile1` to `attachfile5`.

To check what a document holds, read the file of the request the fake recorded. The XML elements keep the Számla Agent's Hungarian names:

```go
agent := httpclienttest.New(app).Respond("www.szamlazz.hu/*", httpclienttest.Text("%PDF-1.4").
	WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001"))

app.Post("/invoices", nil).AssertOK()

document := string(agent.Sent()[0].Files[0].Contents)
for _, element := range []string{"<nev>Customer Kft.</nev>", "<fizmod>átutalás</fizmod>"} {
	if !strings.Contains(document, element) {
		t.Errorf("%s is missing from:\n%s", element, document)
	}
}
```

## The stored PDFs

The client stores the PDF of a faked answer as it stores a real one. Fake the disk with `laraveltest.FakeDisk()` and assert on the file, as [Stored files](stored-files.md#in-your-tests) shows, or turn the storing off for every test, as [above](#faking-szamlazzhu).

## The session

The session ID lives in the application's cache, which is in memory in the tests. Two requests of one test share a session; two tests never do.
