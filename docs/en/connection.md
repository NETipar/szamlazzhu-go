# The connection

The client talks to szamlazz.hu through the framework's [HTTP client](https://laravel.com/go/docs/http-client). This guide covers how a request is sent, what the client sends besides the request itself, and what it writes to the log.

## Timeouts

`SZAMLAZZHU_TIMEOUT` is how many seconds the client waits for an answer, `30` by default. `0` waits without a limit. `SZAMLAZZHU_CONNECT_TIMEOUT` is how many seconds it waits for the connection; `0`, the default, keeps the HTTP client's own limit.

A request that times out fails with a `*ConnectionError`. szamlazz.hu may have received it all the same: see [A request that may have arrived](answers-and-errors.md#a-request-that-may-have-arrived).

The client never repeats a request, even when your application's HTTP client is set to retry. A repeated request could create a second document. It follows no redirect either, because that would send the request, with the API key in it, to another address: an answer that redirects fails with `ErrInvalidResponse` or `ErrEmptyResponse`. So let `SZAMLAZZHU_API_URL` be the exact address of the endpoint.

## The context of a request

A request ends with the context you pass. In a handler, that is the request of the visitor: when they leave the page while szamlazz.hu creates an invoice, the invoice may exist without your application learning its number.

Create documents in a [queued job](https://laravel.com/go/docs/queues), whose context does not depend on a visitor. The context of a job ends with the job's `Timeout`, 60 seconds by default, so keep that longer than `SZAMLAZZHU_TIMEOUT`.

To create a document in a handler, detach the context from the visitor. The client's own timeout still limits the request:

```go
func Store(r *web.Request) *web.Response {
	ctx := context.WithoutCancel(r)

	created, err := szamlazzhu.From(ctx).GenerateInvoice(ctx, szamlazzhu.Invoice{
		OrderNumber: "ORDER-1",
		// ...
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(created.Number)
}
```

Once the answer has arrived, the context no longer matters: the client stores the PDF and keeps the session even when the context has ended.

## The session

szamlazz.hu answers a request with a session cookie, and a request that sends the cookie back does not sign in again. The client keeps the session ID in the application's [cache](https://laravel.com/go/docs/cache) for an hour, under a key that holds the SHA-256 hash of the API key, never the key itself.

- `SZAMLAZZHU_SESSION_DRIVER`: `cache`, or `none` to start a new session with every request.
- `SZAMLAZZHU_SESSION_CACHE_STORE`: the cache store that keeps the session ID. Without it, the default store does.
- `SessionCachePrefix`, `SessionTTL`: the prefix of the cache key and the lifetime of the session ID, set [in code](configuration.md#overriding-settings-in-code).

A cache that fails never fails a request. When the session ID cannot be read, the client logs a warning and the request starts a new session. When it cannot be kept, the client logs a warning and the next request starts one.

## Custom headers

`WithHeader` returns a copy of the client that sends a header of its own with every request. The client your application shares stays as it is:

```go
partner := szamlazzhu.From(ctx).
	WithHeader("X-Partner", "acme").
	WithHeader("X-Request-Id", "42")

created, err := partner.GenerateInvoice(ctx, szamlazzhu.Invoice{})
```

A header replaces one of the same name, the ones the client sends by itself (`charset`, `API`, `User-Agent`) included. A name or a value that HTTP cannot carry fails every request of the copy with a `*ConnectionError`. Printing or logging the client shows the names of the headers, not their values.

To send a header with every request of your application, set `Headers` in the function you pass to `szamlazzhu.New`:

```go
szamlazzhu.New(func(cfg *szamlazzhu.Config) {
	cfg.Headers = map[string]string{"X-Partner": "acme"}
})
```

## A certificate file of your own

`SZAMLAZZHU_CERT_PATH` names a PEM file of certificate authorities. A relative path is under your application's base path:

```ini
SZAMLAZZHU_CERT_PATH=/etc/ssl/szamlazzhu/cacert.pem
```

The client then trusts only the authorities of the file when it connects to szamlazz.hu, in place of the system's. The file is read once, when the application starts.

A file that cannot be read, or that holds no certificate, stops the application from starting. The error is a `*CertificateError`, which holds the path of the file.

## Logging

The client writes to your application's [log](https://laravel.com/go/docs/logging):

| Level | What it logs |
| --- | --- |
| `debug` | Each request, with the name of its form field and the number of its attachments. |
| `debug` | Each stored file, with its path. |
| `warning` | An invoice szamlazz.hu created but could not email to the buyer, with its number. |
| `warning` | A session ID that could not be read from the cache or kept there, with the reason. |
| `error` | A file that could not be stored, with its path. |

The API key, the session ID, the request documents and the answers never reach the log.

The `debug` lines stay quiet under the default `info` level. To see them, raise the package's level:

```ini
LOG_LEVEL=info,szamlazzhu-go=debug
```

The HTTP client logs every outgoing request at `debug` too, with its status and its duration. `httpclient=debug` shows those lines, for every request of your application.
