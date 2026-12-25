package szamlazzhu_test

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"github.com/netipar/szamlazzhu-go"
)

// sessionKey is the cache key of the session: the prefix, and the SHA-256 hash
// of [apiKey].
const sessionKey = "szamlazzhu_session_4c806362b613f7496abf284146efd31da90e4b16169fe001841ca17290f427c4"

// basePathHere makes the repository the base path of the application.
func basePathHere(t testing.TB, options *laravel.Options) {
	t.Helper()

	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	configure := options.Configure
	options.Configure = func(cfg *config.Config, env *config.Env) {
		if configure != nil {
			configure(cfg, env)
		}
		cfg.App.BasePath = here
	}
}

func TestTheSessionIsKeptAndContinuedByTheNextRequest(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, createdWithSession())
	client := szamlazzhu.From(app.Context())
	for range 2 {
		must(client.GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)
	}

	sent := agent.Sent()
	assertEqual(t, "the first request's cookie", sent[0].Header.Get("Cookie"), "")
	assertEqual(t, "the second request's cookie", sent[1].Header.Get("Cookie"), "JSESSIONID=session-from-api")

	// The cache key holds the hash of the API key, never the API key.
	id, _, err := cache.Get[string](app.Context(), sessionKey)
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "the kept session ID", id, "session-from-api")
}

func TestTheSessionIsKeptNowhereWhenTheDriverIsNone(t *testing.T) {
	t.Parallel()

	app := newApp(t, env("SZAMLAZZHU_SESSION_DRIVER", "none"))
	agent := fakeAgent(app, createdWithSession())
	client := szamlazzhu.From(app.Context())
	for range 2 {
		must(client.GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)
	}

	assertEqual(t, "the second request's cookie", agent.Sent()[1].Header.Get("Cookie"), "")
	if _, ok, _ := cache.Get[string](app.Context(), sessionKey); ok {
		t.Error("the session ID is in the cache")
	}
}

func TestTheSettingsNameTheCacheStoreOfTheSession(t *testing.T) {
	t.Parallel()

	app := newApp(t, env("SZAMLAZZHU_SESSION_CACHE_STORE", "vault"), laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.CacheStores = map[string]cache.Store{"vault": cache.NewMemoryStore()}
	}))
	fakeAgent(app, createdWithSession())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	if _, ok, _ := cache.Get[string](app.Context(), sessionKey); ok {
		t.Error("the session ID is in the default store")
	}
	if _, ok, _ := cache.Use("vault").Get[string](app.Context(), sessionKey); !ok {
		t.Error("the session ID isn't in the store of the settings")
	}
}

// brokenStore is a cache store that fails.
type brokenStore struct{ cache.Store }

var errBrokenStore = errors.New("the store is broken")

func (brokenStore) Get(context.Context, string) ([]byte, error) { return nil, errBrokenStore }

func (brokenStore) Put(context.Context, string, []byte, time.Duration) error { return errBrokenStore }

// The invoice exists at szamlazz.hu by the time the session is kept, so the
// caller must learn its number whatever happens to the cache.
func TestABrokenCacheDoesNotFailTheRequest(t *testing.T) {
	t.Parallel()

	app := newApp(t, env("SZAMLAZZHU_SESSION_CACHE_STORE", "broken"), laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.CacheStores = map[string]cache.Store{"broken": brokenStore{cache.NewMemoryStore()}}
	}))
	fakeAgent(app, createdWithSession())
	invoice := must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	assertEqual(t, "the number", invoice.Number, "E-TESZT-2026-001")
}

// A repeated request could create a second invoice.
func TestARequestIsNeverRepeatedEvenWhenTheApplicationRetries(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]httpclienttest.Answer{
		"a failed connection": httpclienttest.FailedConnection(),
		"a server error":      httpclienttest.Text("Bad Gateway").WithStatus(502),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			app := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
				options.HTTP = func(client *httpclient.Client) *httpclient.Client { return client.Retry(3) }
			}))
			agent := fakeAgent(app, answer)
			if _, err := szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}); err == nil {
				t.Error("the request succeeded, want an error")
			}
			agent.AssertSentCount(1)
		})
	}
}

// A redirect would send the document, and the API key in it, a second time, and
// to whatever address the answer names.
func TestARedirectIsNotFollowed(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			app := newApp(t)
			agent := httpclienttest.New(app).
				Respond("www.szamlazz.hu/*", httpclienttest.Text("Moved").WithStatus(status).WithHeader("Location", "https://elsewhere.example.test/szamla/")).
				Respond("elsewhere.example.test/*", created())
			_, err := szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{})

			if !errors.Is(err, szamlazzhu.ErrInvalidResponse) {
				t.Errorf("got the error %v, want ErrInvalidResponse", err)
			}
			agent.AssertSentCount(1)
		})
	}
}

func TestTheHeadersOfTheSettingsGoWithEveryRequest(t *testing.T) {
	t.Parallel()

	app := newApp(t, configured(func(cfg *szamlazzhu.Config) {
		cfg.Headers = map[string]string{"X-Partner": "acme", "API": "3.0"}
	}))
	agent := fakeAgent(app, created())
	must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	request := agent.Sent()[0]
	assertEqual(t, "the custom header", request.Header.Get("X-Partner"), "acme")
	assertEqual(t, "the replaced header", strings.Join(request.Header.Values("API"), ","), "3.0")
	assertEqual(t, "the client's own header", request.Header.Get("charset"), "UTF-8")
}

func TestAHeaderBelongsToTheCopyOfTheClient(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	client := szamlazzhu.From(app.Context())
	partner := client.WithHeader("X-Partner", "acme")
	must(partner.GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)
	must(client.GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	assertEqual(t, "the copy's header", agent.Sent()[0].Header.Get("X-Partner"), "acme")
	assertEqual(t, "the client's header", agent.Sent()[1].Header.Get("X-Partner"), "")
	assertEqual(t, "the copy's setting", partner.Config().Headers["X-Partner"], "acme")
	assertEqual(t, "the number of the client's headers", len(client.Config().Headers), 0)
}

func TestAHeaderHTTPCannotCarryFailsTheRequest(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	_, err := szamlazzhu.From(app.Context()).WithHeader("X Partner", "acme").GenerateInvoice(app.Context(), szamlazzhu.Invoice{})

	if _, ok := errors.AsType[*szamlazzhu.ConnectionError](err); !ok {
		t.Errorf("got the error %v, want a ConnectionError", err)
	}
	agent.AssertNothingSent()
}

func TestAClientOfAnotherAccountSendsItsOwnKey(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	agent := fakeAgent(app, created())
	cfg := szamlazzhu.From(app.Context()).Config()
	cfg.APIKey = "another-key"
	must(must(szamlazzhu.NewClient(cfg))(t).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)

	if document := sentXML(t, agent, invoiceField); !strings.Contains(document, "<szamlaagentkulcs>another-key</szamlaagentkulcs>") {
		t.Errorf("the key is missing from:\n%s", document)
	}
}

// localAgent answers as the Számla Agent answers a created invoice, over TLS.
func localAgent(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, err := r.FormFile(invoiceField); err != nil {
			t.Errorf("the request has no document: %v", err)
		}
		w.Header().Set("szlahu_szamlaszam", "E-TESZT-2026-001")
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = fmt.Fprint(w, pdf)
	}))
	server.Config.ErrorLog = nil
	t.Cleanup(server.Close)

	return server
}

// The requests of this test leave the application, for a server on this machine.
func TestTheClientTrustsTheAuthoritiesOfTheCertificateFileAlone(t *testing.T) {
	t.Parallel()

	server := localAgent(t)
	authority := filepath.Join(t.TempDir(), "authority.pem")
	block := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(authority, block, 0o600); err != nil {
		t.Fatal(err)
	}

	app := newApp(t, env("SZAMLAZZHU_API_URL", server.URL+"/szamla/", "SZAMLAZZHU_CERT_PATH", authority, "SZAMLAZZHU_CONNECT_TIMEOUT", "5"))
	invoice := must(szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{}))(t)
	assertEqual(t, "the number", invoice.Number, "E-TESZT-2026-001")
	assertEqual(t, "the PDF", string(invoice.PDF), pdf)

	// The path is relative to the application's base path. The file holds an
	// authority that did not sign the server's certificate.
	app = newApp(t, laraveltest.OptionFunc(basePathHere), env("SZAMLAZZHU_API_URL", server.URL+"/szamla/", "SZAMLAZZHU_CERT_PATH", "testdata/authority.pem"))
	_, err := szamlazzhu.From(app.Context()).GenerateInvoice(app.Context(), szamlazzhu.Invoice{})
	if err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Errorf("got the error %v, want one about the certificate", err)
	}
}

// The document exists once the answer is there, so its PDF is stored even when
// the visitor leaves the page at that moment.
func TestThePDFIsStoredEvenWhenTheContextEndsWithTheAnswer(t *testing.T) {
	t.Parallel()

	var leave context.CancelFunc
	app := newApp(t, laraveltest.FakeDisk(), env("SZAMLAZZHU_SAVE_PDF", "true"), laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.HTTP = func(client *httpclient.Client) *httpclient.Client {
			return client.AfterResponse(func(*httpclient.Response) { leave() })
		}
	}))
	fakeAgent(app, createdWithSession())
	ctx, cancel := context.WithCancel(app.Context())
	leave = cancel

	invoice := must(szamlazzhu.From(ctx).GenerateInvoice(ctx, szamlazzhu.Invoice{}))(t)

	if ctx.Err() == nil {
		t.Fatal("the context hasn't ended")
	}
	assertEqual(t, "the stored path", invoice.StoredPDF, "szamlazzhu/pdf/E-TESZT-2026-001.pdf")
	app.Disk("local").AssertContents(invoice.StoredPDF, pdf)
}
