package szamlazzhu

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"go.laravel.com/httpclient"
)

// Client sends requests to the Számla Agent of szamlazz.hu. [From] returns the
// one of the application. It is safe for concurrent use.
//
// Every method takes the context of the application: the request in a handler,
// and the ctx that a job, a command or a listener received. The requests go
// through the application's HTTP client, so httpclienttest fakes them in tests.
//
// A request ends with its context. When a visitor leaves the page while
// szamlazz.hu creates an invoice, the invoice may exist without the application
// learning its number, so create documents in a queued job, or pass
// context.WithoutCancel(r) in a handler. The client never repeats a request,
// even when the application's HTTP client is set to retry, and never follows a
// redirect.
type Client struct {
	config  Config
	http    *httpclient.Client
	session session
	store   store
}

// NewClient returns a client with settings of its own, such as for another
// szamlazz.hu account:
//
//	cfg := szamlazzhu.From(ctx).Config()
//	cfg.APIKey = tenant.SzamlazzhuKey
//
//	client, err := szamlazzhu.NewClient(cfg)
//
// Settings that cannot work return an error. A client with a [Config.CertPath]
// keeps connections of its own, so keep it instead of creating one for each
// request.
func NewClient(cfg Config) (*Client, error) {
	if err := cfg.check(); err != nil {
		return nil, err
	}
	cfg.Headers = maps.Clone(cfg.Headers)

	// A repeated request could create a second document, so the client overrides
	// the retries of the application's HTTP client. A redirect would repeat the
	// request too, and send the API key in it to another address.
	client := httpclient.Retry(1).
		CheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }).
		Timeout(cfg.Timeout).
		UserAgent(userAgent()).
		Header("charset", "UTF-8").
		Header("API", "2.0").
		Headers(cfg.Headers)

	if cfg.CertPath != "" {
		transport, err := newTransport(cfg)
		if err != nil {
			return nil, &CertificateError{Path: cfg.CertPath, Err: err}
		}
		client = client.Transport(transport)
	} else if cfg.ConnectTimeout > 0 {
		client = client.ConnectTimeout(cfg.ConnectTimeout)
	}

	return &Client{config: cfg, http: client, session: newSession(cfg), store: newStore(cfg)}, nil
}

// Config returns a copy of the client's settings.
func (c *Client) Config() Config {
	cfg := c.config
	cfg.Headers = maps.Clone(cfg.Headers)

	return cfg
}

// WithHeader returns a copy of the client that sends a header of its own with
// every request. The header replaces one of the same name, the ones the client
// sends by itself included, except the Cookie header of a kept session. A name
// or a value that HTTP cannot carry fails every request of the copy.
func (c *Client) WithHeader(name, value string) *Client {
	next := *c
	next.config = c.Config()
	if next.config.Headers == nil {
		next.config.Headers = map[string]string{}
	}
	next.config.Headers[name] = value
	next.http = c.http.Header(name, value)

	return &next
}

// String describes the client by its settings, without the API key.
func (c Client) String() string {
	return "szamlazzhu.Client{" + c.config.String() + "}"
}

// GoString describes the client as [Client.String] does, for %#v.
func (c Client) GoString() string {
	return c.String()
}

// LogValue describes the client for [log/slog] as [Config.LogValue] does.
func (c Client) LogValue() slog.Value {
	return c.config.LogValue()
}

// GenerateInvoice creates a document at szamlazz.hu: an invoice, or any other
// [InvoiceKind] szamlazz.hu creates like one. It returns an [*AgentError] when
// the Számla Agent refuses the request, and a [*ConnectionError] when no answer
// arrived.
func (c *Client) GenerateInvoice(ctx context.Context, invoice Invoice) (*InvoiceResponse, error) {
	req, err := c.config.invoiceRequest(invoice)
	if err != nil {
		return nil, err
	}

	return c.sendForInvoice(ctx, req, c.config.ResponseType, c.config.DownloadPDF)
}

// GenerateReverseInvoice creates the reverse (storno) invoice of an invoice. It
// fails as [Client.GenerateInvoice] does.
func (c *Client) GenerateReverseInvoice(ctx context.Context, invoice ReverseInvoice) (*InvoiceResponse, error) {
	req, err := c.config.reverseInvoiceRequest(invoice)
	if err != nil {
		return nil, err
	}

	return c.sendForInvoice(ctx, req, c.config.ResponseType, c.config.DownloadPDF)
}

// PayInvoice records payments on an invoice.
func (c *Client) PayInvoice(ctx context.Context, payment InvoicePayment) (*InvoiceResponse, error) {
	req, err := c.config.paymentRequest(payment)
	if err != nil {
		return nil, err
	}

	// The Számla Agent answers a payment with a text response, whatever the
	// settings ask.
	return c.sendForInvoice(ctx, req, ResponseText, c.config.DownloadPDF)
}

// DeleteProforma deletes a proforma invoice, by its [Number] or its
// [OrderNumber].
func (c *Client) DeleteProforma(ctx context.Context, proforma ProformaLookup) error {
	req, err := c.config.proformaDeletionRequest(proforma)
	if err != nil {
		return err
	}
	res, err := c.send(ctx, req)
	if err != nil {
		return err
	}
	err = checkDone(res)
	c.store.answer(context.WithoutCancel(ctx), "proforma", ResponseXML, res, err != nil)

	return err
}

// InvoiceData asks for the data of an invoice, by its [Number], its
// [OrderNumber] or its [ExternalID].
func (c *Client) InvoiceData(ctx context.Context, invoice InvoiceLookup) (*InvoiceData, error) {
	return c.invoiceData(ctx, invoice, false)
}

// InvoiceDataWithPDF asks for the data of an invoice along with its PDF.
func (c *Client) InvoiceDataWithPDF(ctx context.Context, invoice InvoiceLookup) (*InvoiceData, error) {
	return c.invoiceData(ctx, invoice, true)
}

// InvoicePDF asks for the PDF of an invoice, by its [Number], its [OrderNumber]
// or its [ExternalID]. It returns the PDF even when [Config.DownloadPDF] is
// off.
func (c *Client) InvoicePDF(ctx context.Context, invoice InvoiceLookup) (*InvoiceResponse, error) {
	req, err := c.config.invoicePDFRequest(invoice)
	if err != nil {
		return nil, err
	}

	return c.sendForInvoice(ctx, req, c.config.ResponseType, true)
}

// GenerateReceipt creates a receipt.
func (c *Client) GenerateReceipt(ctx context.Context, receipt Receipt) (*ReceiptResponse, error) {
	req, err := c.config.receiptRequest(receipt)
	if err != nil {
		return nil, err
	}

	return c.sendForReceipt(ctx, req)
}

// GenerateReverseReceipt creates the reverse (storno) receipt of a receipt.
func (c *Client) GenerateReverseReceipt(ctx context.Context, receipt ReverseReceipt) (*ReceiptResponse, error) {
	req, err := c.config.reverseReceiptRequest(receipt)
	if err != nil {
		return nil, err
	}

	return c.sendForReceipt(ctx, req)
}

// SendReceipt has szamlazz.hu email a receipt.
func (c *Client) SendReceipt(ctx context.Context, email ReceiptEmail) (*ReceiptResponse, error) {
	req, err := c.config.receiptEmailRequest(email)
	if err != nil {
		return nil, err
	}

	return c.sendForReceipt(ctx, req)
}

// ReceiptData asks for the data of a receipt, by its [Number] or its
// [OrderNumber], along with its PDF when [Config.DownloadPDF] is on.
func (c *Client) ReceiptData(ctx context.Context, receipt ReceiptLookup) (*ReceiptResponse, error) {
	req, err := c.config.receiptDataRequest(receipt)
	if err != nil {
		return nil, err
	}

	return c.sendForReceipt(ctx, req)
}

// Taxpayer asks the tax authority's registry, through szamlazz.hu, about the
// taxpayer with the given tax number. Its first eight characters identify the
// taxpayer. A query the tax authority refuses returns a [*TaxpayerError].
func (c *Client) Taxpayer(ctx context.Context, taxNumber string) (*TaxpayerResponse, error) {
	req, err := c.config.taxpayerRequest(taxNumber)
	if err != nil {
		return nil, err
	}
	res, err := c.send(ctx, req)
	if err != nil {
		return nil, err
	}
	taxpayer, err := readTaxpayer(res)
	c.store.answer(context.WithoutCancel(ctx), "taxpayer", ResponseXML, res, err != nil)

	return taxpayer, err
}

func (c *Client) invoiceData(ctx context.Context, invoice InvoiceLookup, withPDF bool) (*InvoiceData, error) {
	req, err := c.config.invoiceDataRequest(invoice, withPDF)
	if err != nil {
		return nil, err
	}
	res, err := c.send(ctx, req)
	if err != nil {
		return nil, err
	}

	ctx = context.WithoutCancel(ctx)
	data, err := readInvoiceData(res, withPDF)
	c.store.answer(ctx, "invoice", ResponseXML, res, err != nil)
	if err != nil {
		return nil, err
	}
	data.StoredPDF = c.store.pdf(ctx, data.Number, data.PDF)

	return data, nil
}

// sendForInvoice sends a request that is answered with an invoice, and stores
// what the settings ask of the answer.
func (c *Client) sendForInvoice(ctx context.Context, req request, responseType ResponseType, downloadPDF bool) (*InvoiceResponse, error) {
	res, err := c.send(ctx, req)
	if err != nil {
		return nil, err
	}

	// The document exists by now, so its files are stored even when the context
	// has ended.
	ctx = context.WithoutCancel(ctx)
	invoice, err := readInvoice(res, responseType, downloadPDF)
	c.store.answer(ctx, "invoice", responseType, res, err != nil)
	if err != nil {
		return nil, err
	}
	if invoice.NotificationFailed {
		slog.WarnContext(ctx, "Szamlazz.hu created the invoice, but couldn't email it to the buyer.", "number", invoice.Number)
	}
	invoice.StoredPDF = c.store.pdf(ctx, invoice.Number, invoice.PDF)

	return invoice, nil
}

// sendForReceipt sends a request that is answered with a receipt, and stores
// what the settings ask of the answer.
func (c *Client) sendForReceipt(ctx context.Context, req request) (*ReceiptResponse, error) {
	res, err := c.send(ctx, req)
	if err != nil {
		return nil, err
	}

	ctx = context.WithoutCancel(ctx)
	receipt, err := readReceipt(res, c.config.DownloadPDF)
	// A receipt answer is an XML document in both response types.
	c.store.answer(ctx, "receipt", ResponseXML, res, err != nil)
	if err != nil {
		return nil, err
	}
	receipt.StoredPDF = c.store.pdf(ctx, receipt.Number, receipt.PDF)

	return receipt, nil
}

// send posts a request document as the file of the form field the Számla Agent
// reads it from, along with the files attached to it, within the kept session.
func (c *Client) send(ctx context.Context, req request) (*httpclient.Response, error) {
	slog.DebugContext(ctx, "Sending a request to the Számla Agent.", "request", req.field, "attachments", len(req.attachments))

	client := c.http.Attach(req.field, httpclient.AttachData(req.xml, req.field+".xml"))
	for i, attachment := range req.attachments {
		client = client.Attach(fmt.Sprintf("attachfile%d", i+1), attachment)
	}
	if cookie := c.session.cookie(ctx); cookie != "" {
		client = client.Header("Cookie", cookie)
	}

	res, err := client.Post(ctx, c.config.APIURL)
	// The answer tells by itself whether it is the Számla Agent's, whatever its
	// status.
	if status, ok := errors.AsType[*httpclient.StatusError](err); ok {
		res, err = status.Response, nil
	}
	if err != nil {
		return nil, &ConnectionError{Err: err}
	}
	c.session.remember(context.WithoutCancel(ctx), res)

	return res, nil
}

// newTransport returns a transport that trusts the certificate authorities of
// the settings' file, in place of the system's, as a CA bundle does in the PHP
// package.
func newTransport(cfg Config) (*http.Transport, error) {
	pem, err := os.ReadFile(cfg.CertPath)
	if err != nil {
		return nil, err
	}
	authorities := x509.NewCertPool()
	if !authorities.AppendCertsFromPEM(pem) {
		return nil, errors.New("the file holds no certificate")
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	if cfg.ConnectTimeout > 0 {
		dialer.Timeout = cfg.ConnectTimeout
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = dialer.DialContext
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: authorities}

	return transport, nil
}

// modulePath is the module's path, as the application's build names it.
const modulePath = "github.com/netipar/szamlazzhu-go"

// userAgent names the module and the version the application was built with.
var userAgent = sync.OnceValue(func() string {
	const name = "netipar-szamlazzhu-go"

	build, ok := debug.ReadBuildInfo()
	if !ok {
		return name
	}
	i := slices.IndexFunc(build.Deps, func(module *debug.Module) bool { return module.Path == modulePath })
	// A module that a workspace replaces has no version.
	if i < 0 || build.Deps[i].Version == "" || build.Deps[i].Version == "(devel)" {
		return name
	}

	return name + "/" + build.Deps[i].Version
})
