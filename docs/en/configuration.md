# Configuration

The package reads its settings from the environment when the application starts. There is no configuration file to publish: your application changes a setting in the function it passes to `szamlazzhu.New`.

## Listing the package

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

The package registers its client as a service of your application. `szamlazzhu.From` returns the client from a request, or from the context a job, a command or a listener receives. It panics when the application does not list the package.

## Environment variables

The variable names are those of the PHP package, so an existing `.env` keeps working.

```ini
SZAMLAZZHU_API_KEY=your-agent-key
SZAMLAZZHU_DOWNLOAD_PDF=true
SZAMLAZZHU_SAVE_PDF=true
SZAMLAZZHU_TIMEOUT=30
SZAMLAZZHU_SESSION_DRIVER=cache
```

| Variable | What it sets | Default |
| --- | --- | --- |
| `SZAMLAZZHU_API_KEY` | The Számla Agent key of your szamlazz.hu account. | empty |
| `SZAMLAZZHU_API_URL` | The address of the Számla Agent endpoint. | `https://www.szamlazz.hu/szamla/` |
| `SZAMLAZZHU_DOWNLOAD_PDF` | Whether szamlazz.hu sends the PDF of a document it creates. | `true` |
| `SZAMLAZZHU_RESPONSE_TYPE` | The form of the answer to an invoice request: `1` for text, `2` for XML. | `1` |
| `SZAMLAZZHU_TIMEOUT` | How many seconds to wait for an answer. `0` waits without a limit. | `30` |
| `SZAMLAZZHU_CONNECT_TIMEOUT` | How many seconds to wait for the connection. `0` keeps the HTTP client's own limit. | `0` |
| `SZAMLAZZHU_AGGREGATOR` | The name of the aggregator the requests come through. | empty |
| `SZAMLAZZHU_SAVE_PDF` | Whether the client [stores the PDF](stored-files.md) of a document szamlazz.hu sends. | `true` |
| `SZAMLAZZHU_SAVE_RESPONSE_XML` | Whether the client stores every answer of the Számla Agent. | `false` |
| `SZAMLAZZHU_STORAGE_DISK` | The storage disk of the stored files. | the default disk |
| `SZAMLAZZHU_SESSION_DRIVER` | Where the [session ID](connection.md#the-session) is kept: `cache`, or `none`. | `cache` |
| `SZAMLAZZHU_SESSION_CACHE_STORE` | The cache store that keeps the session ID. | the default store |
| `SZAMLAZZHU_CERT_PATH` | A PEM file of the [certificate authorities](connection.md#a-certificate-file-of-your-own) the client trusts. | unset |

### Settings that cannot work

A value the package cannot read, such as `SZAMLAZZHU_RESPONSE_TYPE=3`, stops the application from starting, and the error names the variable. So does a setting that cannot work: an address that is not a URL, a storage disk your application doesn't have, or a certificate file that cannot be used.

A missing API key does not stop the application, because your tests need none.

The package cannot check the cache store at startup. When `SZAMLAZZHU_SESSION_CACHE_STORE` names a store your application doesn't have, every request panics before it is sent.

## Overriding settings in code

The function you pass to `szamlazzhu.New` runs after the package has read the environment, so it changes single settings:

```go
szamlazzhu.New(func(cfg *szamlazzhu.Config) {
	cfg.ResponseType = szamlazzhu.ResponseXML
	cfg.StoragePDFPath = "invoices"
	cfg.SessionTTL = 30 * time.Minute
})
```

Five settings have no variable and are set only here:

| Field | What it sets | Default |
| --- | --- | --- |
| `StoragePDFPath` | The directory of the stored PDFs on the disk. | `szamlazzhu/pdf` |
| `StorageXMLPath` | The directory of the stored answers on the disk. | `szamlazzhu/xml` |
| `SessionCachePrefix` | The start of the session ID's cache key. | `szamlazzhu_session_` |
| `SessionTTL` | How long the session ID is kept. | an hour |
| `Headers` | The [headers](connection.md#custom-headers) sent with every request. | none |

An empty directory is the root of the disk.

## Reading the settings

`Config` returns a copy of the client's settings:

```go
cfg := szamlazzhu.From(ctx).Config()

if cfg.APIKey == "" {
	slog.WarnContext(ctx, "The szamlazz.hu API key is missing.", "config", cfg)
}
```

Printing or logging the settings, or the client, never shows the API key or the value of a header.

## Another szamlazz.hu account

`szamlazzhu.NewClient` returns a client with settings of its own, such as the API key of a tenant. Start from the settings of the installed client:

```go
func TenantClient(ctx context.Context, tenant, apiKey string) (*szamlazzhu.Client, error) {
	cfg := szamlazzhu.From(ctx).Config()
	cfg.APIKey = apiKey
	cfg.StoragePDFPath = "invoices/" + tenant

	return szamlazzhu.NewClient(cfg)
}
```

- A stored PDF is named after the number of its document. Two accounts may give the same number, so give each account a directory of its own.
- Each API key has a session of its own.
- `NewClient` returns an error for settings that cannot work. It cannot check the storage disk: with a disk your application doesn't have, the requests succeed, and the client logs that it [could not store the files](stored-files.md#when-a-file-cannot-be-stored).
- A client with a certificate file keeps connections of its own, so keep the client instead of creating one for each request.

`szamlazzhu.DefaultConfig` returns the settings of an empty environment, for a client that does not start from the installed one.

## The response type

With a text response (`1`), szamlazz.hu answers an invoice request with the document's details in the response headers and its PDF as the body. With an XML response (`2`), the body is an XML document that holds the PDF as base64 text. The client reads both into the same `InvoiceResponse`, so the setting only matters when you [store the answers](stored-files.md#the-answers).

The setting applies to the invoice requests. A payment is always answered as text, and an invoice data query, a receipt request and a taxpayer query are always answered with an XML document.

## Coming from the PHP package

Some settings of the PHP package are not there, or read differently. See [Coming from the PHP package](coming-from-php.md#settings).
