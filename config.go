package szamlazzhu

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/config"
)

// ResponseType is the form szamlazz.hu answers a document request in.
type ResponseType int

const (
	// ResponseText sends the document's details in the response headers and
	// its PDF as the body.
	ResponseText ResponseType = 1
	// ResponseXML sends an XML body, which holds the PDF as text.
	ResponseXML ResponseType = 2
)

// SessionDriver tells where the szamlazz.hu session ID is kept between
// requests.
type SessionDriver string

const (
	// SessionCache keeps the session ID in the application's cache.
	SessionCache SessionDriver = "cache"
	// SessionNone keeps it nowhere: every request starts a new session.
	SessionNone SessionDriver = "none"
)

// Config is the package's settings. The package reads them from the
// SZAMLAZZHU_* environment variables, and an application changes single
// fields with a function it passes to [New]:
//
//	szamlazzhu.New(func(cfg *szamlazzhu.Config) {
//		cfg.StoragePDFPath = "invoices"
//	})
//
// Printing or logging a Config never shows the API key or a header's value.
type Config struct {
	// APIKey is the Számla Agent key of the szamlazz.hu account.
	// SZAMLAZZHU_API_KEY sets it.
	APIKey string `json:"-"`
	// APIURL is the address of the Számla Agent endpoint. SZAMLAZZHU_API_URL
	// sets it, and it is https://www.szamlazz.hu/szamla/ unless set.
	APIURL string
	// DownloadPDF tells whether szamlazz.hu sends the PDF of a document it
	// creates. SZAMLAZZHU_DOWNLOAD_PDF sets it, and it is on unless set.
	DownloadPDF bool
	// ResponseType is the form szamlazz.hu answers in.
	// SZAMLAZZHU_RESPONSE_TYPE sets it, as 1 for text or 2 for XML, and it is
	// [ResponseText] unless set.
	ResponseType ResponseType
	// Timeout limits how long a request waits for its answer.
	// SZAMLAZZHU_TIMEOUT sets it in seconds, and it is 30 seconds unless set.
	// Zero waits without a limit.
	Timeout time.Duration
	// ConnectTimeout limits how long a request waits for the connection.
	// SZAMLAZZHU_CONNECT_TIMEOUT sets it in seconds. Zero, which it is unless
	// set, keeps the HTTP client's own limit.
	ConnectTimeout time.Duration
	// Aggregator is the name of the aggregator the requests come through,
	// usually empty. SZAMLAZZHU_AGGREGATOR sets it.
	Aggregator string

	// SavePDF tells whether the client stores the PDF of a document
	// szamlazz.hu sends. SZAMLAZZHU_SAVE_PDF sets it, and it is on unless set.
	SavePDF bool
	// SaveResponseXML tells whether the client stores every answer of the
	// Számla Agent. SZAMLAZZHU_SAVE_RESPONSE_XML sets it, and it is off unless
	// set.
	SaveResponseXML bool
	// StorageDisk names the storage disk of the stored files.
	// SZAMLAZZHU_STORAGE_DISK sets it. An empty name is the application's
	// default disk.
	StorageDisk string
	// StoragePDFPath is the directory of the stored PDFs on the disk. It is
	// szamlazzhu/pdf unless set, and an empty one is the disk's root.
	StoragePDFPath string
	// StorageXMLPath is the directory of the stored answers on the disk. It is
	// szamlazzhu/xml unless set, and an empty one is the disk's root.
	StorageXMLPath string

	// SessionDriver tells where the szamlazz.hu session ID is kept between
	// requests. SZAMLAZZHU_SESSION_DRIVER sets it, as cache or none, and it is
	// [SessionCache] unless set.
	SessionDriver SessionDriver
	// SessionCacheStore names the cache store that keeps the session ID.
	// SZAMLAZZHU_SESSION_CACHE_STORE sets it. An empty name is the
	// application's default store. With the name of a store the application
	// doesn't have, every request panics before it is sent.
	SessionCacheStore string
	// SessionCachePrefix starts the cache key of the session ID. It is
	// szamlazzhu_session_ unless set.
	SessionCachePrefix string
	// SessionTTL is how long the session ID is kept. It is an hour unless set.
	SessionTTL time.Duration

	// CertPath is a PEM file of the certificate authorities the client trusts
	// when it connects to szamlazz.hu, in place of the system's.
	// SZAMLAZZHU_CERT_PATH sets it. The package resolves a relative path
	// against the application's base path.
	CertPath string
	// Headers are sent with every request, next to the client's own. One with
	// the name of a header the client sends by itself replaces that.
	Headers map[string]string `json:"-"`
}

// DefaultConfig returns the settings an empty environment gives, for a
// [NewClient] that does not start from the settings of an installed client.
func DefaultConfig() Config {
	return configFrom(config.NewEnv(nil))
}

// configFrom reads the settings from env.
func configFrom(env *config.Env) Config {
	return Config{
		APIKey:         env.String("SZAMLAZZHU_API_KEY"),
		APIURL:         env.String("SZAMLAZZHU_API_URL", "https://www.szamlazz.hu/szamla/"),
		DownloadPDF:    env.Bool("SZAMLAZZHU_DOWNLOAD_PDF", true),
		ResponseType:   env.Value("SZAMLAZZHU_RESPONSE_TYPE", ResponseText, parseResponseType),
		Timeout:        env.Value("SZAMLAZZHU_TIMEOUT", 30*time.Second, parseSeconds),
		ConnectTimeout: env.Value("SZAMLAZZHU_CONNECT_TIMEOUT", 0, parseSeconds),
		Aggregator:     env.String("SZAMLAZZHU_AGGREGATOR"),

		SavePDF:         env.Bool("SZAMLAZZHU_SAVE_PDF", true),
		SaveResponseXML: env.Bool("SZAMLAZZHU_SAVE_RESPONSE_XML", false),
		StorageDisk:     env.String("SZAMLAZZHU_STORAGE_DISK"),
		StoragePDFPath:  "szamlazzhu/pdf",
		StorageXMLPath:  "szamlazzhu/xml",

		SessionDriver:      env.Value("SZAMLAZZHU_SESSION_DRIVER", SessionCache, parseSessionDriver),
		SessionCacheStore:  env.String("SZAMLAZZHU_SESSION_CACHE_STORE"),
		SessionCachePrefix: "szamlazzhu_session_",
		SessionTTL:         time.Hour,

		CertPath: env.String("SZAMLAZZHU_CERT_PATH"),
	}
}

// check reports the first setting that keeps the client from working. The
// environment's values are checked as they are read, so these come from code.
// A missing API key is not among them: an application must start without one,
// such as in its tests.
func (c Config) check() error {
	if address, err := url.Parse(c.APIURL); err != nil || address.Host == "" {
		return fmt.Errorf("the szamlazz.hu address %q isn't a URL: set SZAMLAZZHU_API_URL to one, such as https://www.szamlazz.hu/szamla/", c.APIURL)
	}

	switch {
	case c.ResponseType != ResponseText && c.ResponseType != ResponseXML:
		return fmt.Errorf("the szamlazz.hu response type is %d: set it to ResponseText or ResponseXML", c.ResponseType)
	case c.SessionDriver != SessionCache && c.SessionDriver != SessionNone:
		return fmt.Errorf("the szamlazz.hu session driver is %q: set it to SessionCache or SessionNone", c.SessionDriver)
	case c.Timeout < 0 || c.ConnectTimeout < 0:
		return errors.New("a szamlazz.hu timeout is negative: set it to zero or more")
	}

	return nil
}

// String describes the settings without the API key and the headers' values.
func (c Config) String() string {
	return c.LogValue().String()
}

// GoString describes the settings as [Config.String] does, for %#v.
func (c Config) GoString() string {
	return "szamlazzhu.Config{" + c.String() + "}"
}

// LogValue describes the settings for [log/slog] without the API key and the
// headers' values.
func (c Config) LogValue() slog.Value {
	key := ""
	if c.APIKey != "" {
		key = "[REDACTED]"
	}

	return slog.GroupValue(
		slog.String("api_key", key),
		slog.String("api_url", c.APIURL),
		slog.Bool("download_pdf", c.DownloadPDF),
		slog.Int("response_type", int(c.ResponseType)),
		slog.Duration("timeout", c.Timeout),
		slog.Duration("connect_timeout", c.ConnectTimeout),
		slog.String("aggregator", c.Aggregator),
		slog.Bool("save_pdf", c.SavePDF),
		slog.Bool("save_response_xml", c.SaveResponseXML),
		slog.String("storage_disk", c.StorageDisk),
		slog.String("storage_pdf_path", c.StoragePDFPath),
		slog.String("storage_xml_path", c.StorageXMLPath),
		slog.String("session_driver", string(c.SessionDriver)),
		slog.String("session_cache_store", c.SessionCacheStore),
		slog.String("session_cache_prefix", c.SessionCachePrefix),
		slog.Duration("session_ttl", c.SessionTTL),
		slog.String("cert_path", c.CertPath),
		slog.Any("headers", slices.Sorted(maps.Keys(c.Headers))),
	)
}

func parseResponseType(value string) (ResponseType, error) {
	switch value {
	case "1":
		return ResponseText, nil
	case "2":
		return ResponseXML, nil
	}

	return 0, errors.New("isn't 1 for a text response or 2 for an XML response")
}

func parseSessionDriver(value string) (SessionDriver, error) {
	switch driver := SessionDriver(value); driver {
	case SessionCache, SessionNone:
		return driver, nil
	}

	return "", errors.New("isn't cache or none")
}

func parseSeconds(value string) (time.Duration, error) {
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds < 0 {
		return 0, errors.New("isn't a number of seconds")
	}

	return time.Duration(seconds) * time.Second, nil
}
