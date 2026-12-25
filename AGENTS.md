# Szamlazz.hu for Laravel Go

This repository is a Laravel Go package: a Go module with a type that implements `laravel.Package`. It is the Go port of the Laravel PHP package [`netipar/szamlazzhu`](https://github.com/NETipar/szamlazzhu), next to its Rust port, [`szamlazzhu-rust`](https://github.com/NETipar/szamlazzhu-rust). Keep the package focused, idiomatic, and easy for Laravel Go developers to install, test, and maintain.

## Package Conventions

- Follow the framework's own guide on packages, `docs/packages.md` in the `go.laravel.com` module (`go list -m -f '{{.Dir}}' go.laravel.com` prints its directory). Use `Register(*laravel.Registrar) error`, `app.Env()`, `app.Services` and a `From` helper before adding abstractions.
- `Register` may run more than once on the same value, so it builds everything anew and keeps nothing on `Package`.
- The public API is one package at the module's root. The module path is lowercase, `github.com/netipar/szamlazzhu-go`, whatever the case of the GitHub organization.
- Documents and their parts are struct literals with exported fields, as the framework's own messages are. The zero value of a field means unset. Where a zero value has a meaning of its own, the field is a pointer (`new(false)`), or its name is turned around (`InvoicePayment.Replace`).
- An amount is unset only when nothing was assigned to it (`isUnset` in `xml.go`): `numeric.Decimal{}` is not `numeric.FromInt(0)`. An unset item amount is sent empty, as the PHP package sends it, so szamlazz.hu refuses an invoice with a forgotten amount. Never send it as a zero.
- A setting that cannot work stops the application from starting: return the error from `Register`, and name the environment variable in it.
- Require the oldest `go.laravel.com` that works. Go gives an application a single version of the framework, the newest one any module requires, so a breaking framework release may break this package without a change here: the `latest Laravel Go` job of the CI shows it.
- The package does not depend on anything but the framework. `golang.org/x/net` is raised over the framework's requirement for a security fix; drop that once the framework catches up.
- Consumer documentation is bilingual: keep `docs/en/` and `docs/hu/` in sync with each other and with the README. A Hungarian guide has the same code blocks as its English pair, with English code comments; only the prose is translated. `guides_test.go` checks that, that the README lists every guide, and that every Go example compiles.

## Port Rules

- The PHP package is the reference for behavior and for the wire format. It ports the official szamlazz.hu PHP SDK; this port follows the PHP package at SDK version 2.12.7.
- The szamlazz.hu XSDs mandate the XML element order: write a request's elements in the order the PHP package's `toXmlArray()` methods and the settings builders in its `Client` emit them.
- Every request is checked against the XML the PHP package sends. A fixture under `testdata/requests/` is the request the PHP package builds for one document, and a test sends the same document through the client. The comparison ignores indentation and the PHP package's CDATA sections, nothing else.
- This repository holds no PHP. The fixtures are made in a checkout of the PHP package by its workbench command, `vendor/bin/testbench szamlazzhu:export-request-xml <this repository>/testdata/requests` (then `composer dump-autoload` there). The Rust port holds the same files. Never write or edit a fixture by hand.
- The fixtures are validated against the XSDs szamlazz.hu publishes by `testdata/validate.sh`, which CI runs. Where the SDK and the published XSD disagree, follow the PHP package, and name the fixture in the script's `skipped` list with the reason.
- Public API names are English (`PaymentMethod`), the emitted XML elements keep the Hungarian schema names (`fizmod`). The errors of a request mirror the SDK's Hungarian messages; `staticcheck.conf` turns off the check on their capital letters. The errors that stop the startup are in English, as the framework's are.
- Keep the `SZAMLAZZHU_*` environment variable names of the PHP package, so an existing `.env` keeps working.
- The package only targets Laravel Go: requests go through the framework's HTTP client, so `httpclienttest` intercepts them in tests.
- Never repeat a request: a second one could create a second document. `NewClient` overrides the retries of the application's HTTP client with a single attempt, and follows no redirect: a 307 or a 308 would send the document, with the API key in it, to the address the answer names.
- What an answer holds comes from outside. Its document number names the stored PDF only when it is a plain file name.
- Once an answer has arrived, the document exists. Nothing after that may fail the request or hide the document's number: not the cache of the session, not the storage disk, and not an ended context (`context.WithoutCancel`). The client logs such a failure. Only an answer the client cannot read is an error. The PHP package and the Rust port are stricter about the cache; do not port that.
- The session ID is kept in the framework's cache, or nowhere with the `none` driver. Do not port the PHP package's `file` and `database` session drivers or its migration: the framework's cache already has database and Redis stores.
- An invoice's details come from the `szlahu_*` response headers in both response types; an XML response only differs in holding the PDF as base64 text. A receipt request and the taxpayer query are answered with an XML document that carries the details and the errors itself.
- The Számla Agent tells the refusal of an invoice request in the `szlahu_error*` headers, or in an `xmlszamlavalasz` body alone, as it does when a query fails. Read both.
- Only an answer that is recognizably the Számla Agent's is a success: one with a `szlahu_*` header, a `sikeres` element, or a `szamla` document. Anything else, such as the error page of a server in between, is `ErrInvalidResponse`, also where the PHP package takes it for a success (the deletion of a proforma invoice).
- The agent XSD requires the `elado` element, and the Számla Agent refuses an invoice without it, so an invoice without a seller sends it empty.
- `encoding/xml` takes text outside the root element and several roots, so `parseXML` refuses those itself.
- Do not port `SZAMLAZZHU_SAVE_REQUEST_XML`: a request holds the API key, and the PHP package's setting does nothing either. Do not port `SZAMLAZZHU_LOG_CHANNEL`: `LOG_LEVEL` filters by package.
- Never log or print the API key, the session ID, a header's value, a request document or an answer's body. `Config` and `Client` print themselves without them, through value receivers, so that a dereferenced client is safe too.
- Do not port the APIs the PHP package's README lists as deprecated.

## Quick Commands

- Formatting check: `gofmt -l .`
- Lints: `go vet ./...` and `go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 ./...`
- Tests: `go test -race ./...`
- Known vulnerabilities: `go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...`
- Fixtures against the published XSDs: `testdata/validate.sh`
- Live smoke test (skipped without a key; needs the network, and the Számla Agent key of a szamlazz.hu account, a test account by preference): `SZAMLAZZHU_LIVE_API_KEY=... go test -run TestLive -count=1 -v .`

The two analysers must be built with the Go version the module needs. With an older `go` on the machine, run them with `GOTOOLCHAIN=go1.27.5` or newer; the patch release matters, because govulncheck reports the standard library's own vulnerabilities too.

## Architecture

- `package.go`: the package's documentation, `New`, `Package` with its `Register`, and `From`.
- `config.go`: `Config`, read from the environment, then changed by the functions given to `New`.
- `client.go`: `Client`, with a method for each request. `send` posts a request document as a multipart file, with the attachments, the headers and the session.
- `request.go`: the request documents, each with the form field the Számla Agent reads it from.
- `response.go`: the answers, read into `InvoiceResponse`, `InvoiceData`, `ReceiptResponse` and `TaxpayerResponse`.
- `invoice.go`, `item.go`, `party.go` (seller and buyer), `waybill.go`, `payment.go`, `receipt.go`, `lookup.go`: the documents and their parts. Each type writes its own XML element in `write`, next to its fields.
- `enums.go`: the fixed value lists. They are string types, so a value that is not listed works too.
- `errors.go`: the errors, with the SDK's Hungarian messages.
- `session.go`, `store.go`: the kept session ID, and the files on the storage disk.
- `xml.go`: the XML writer and the reader of the answers.
- `helpers_test.go`: the application of the tests, the fake answers, and the fixture comparison. The other `_test.go` files follow the source files; `connection_test.go` covers the session, the headers, the retries and the certificate file.
- `live_test.go`: the only tests that call the real szamlazz.hu. They only send requests that issue no document. Never add a test there that creates, reverses, pays, deletes or emails a document.

## Release

- Never tag, publish, or create a GitHub release autonomously: each of them needs the maintainer's explicit approval.
- A release is a GitHub release tagged `v<version>` on `main`. The tag is the version: nothing in the code repeats it, and the client's `User-Agent` reads it from the application's build. The Go module proxy keeps a published version forever, so never move or delete a tag. Until 1.0 a breaking change raises the minor version.
- Write the release's description by hand, for the package's users, under the headings `### Added`, `### Changed`, `### Fixed`, `### Documentation`: `.github/workflows/update-changelog.yml` copies it into `CHANGELOG.md`.
- Before a release, run every command under Quick Commands, the live smoke test included. The README's opening note says what has run against the real szamlazz.hu: keep it true.
