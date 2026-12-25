package szamlazzhu_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/netipar/szamlazzhu-go"
)

func TestAHandlerReachesTheClientThroughTheRequest(t *testing.T) {
	t.Parallel()

	app := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Routes.Web = func(route *routing.Router, _ *config.Config) {
			route.Post("/invoices", func(r *web.Request) *web.Response {
				created, err := szamlazzhu.From(r).GenerateInvoice(r, szamlazzhu.Invoice{})
				if err != nil {
					return web.Fail(err)
				}

				return web.Text(created.Number)
			})
		}
	}))
	agent := fakeAgent(app, created())

	app.Post("/invoices", nil).AssertOK().AssertSee("E-TESZT-2026-001")
	agent.AssertSentCount(1)
}

func TestTheSettingsComeFromTheEnvironmentThenFromCode(t *testing.T) {
	t.Parallel()

	const fromEnv, fromCode = "https://environment.example.test/szamla/", "https://code.example.test/szamla/"

	inCode := configured(func(cfg *szamlazzhu.Config) { cfg.APIURL = fromCode })
	for name, test := range map[string]struct {
		with []laraveltest.Option
		want string
	}{
		"neither":         {want: "https://www.szamlazz.hu/szamla/"},
		"the environment": {with: []laraveltest.Option{env("SZAMLAZZHU_API_URL", fromEnv)}, want: fromEnv},
		"both":            {with: []laraveltest.Option{env("SZAMLAZZHU_API_URL", fromEnv), inCode}, want: fromCode},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertEqual(t, "the address", szamlazzhu.From(newApp(t, test.with...).Context()).Config().APIURL, test.want)
		})
	}
}

func TestTheDefaultSettingsAreThoseOfAnEmptyEnvironment(t *testing.T) {
	t.Parallel()

	installed := szamlazzhu.From(newApp(t, env("SZAMLAZZHU_API_KEY", "", "SZAMLAZZHU_SAVE_PDF", "")).Context()).Config()

	assertEqual(t, "the settings", szamlazzhu.DefaultConfig().String(), installed.String())
}

func TestTheApplicationCanReplaceTheClient(t *testing.T) {
	t.Parallel()

	app := newApp(t, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Register = func(app *laravel.Registrar) error {
			cfg := szamlazzhu.DefaultConfig()
			cfg.APIURL = "https://custom.example.test/szamla/"
			client, err := szamlazzhu.NewClient(cfg)
			if err != nil {
				return err
			}
			app.Services(client)

			return nil
		}
	}))

	assertEqual(t, "the address", szamlazzhu.From(app.Context()).Config().APIURL, "https://custom.example.test/szamla/")
}

// start starts an application with the package, and returns the error that
// stopped it.
func start(vars map[string]string, configure ...func(cfg *szamlazzhu.Config)) error {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(vars),
		Packages: []laravel.Package{szamlazzhu.New(configure...)},
	})

	return err
}

func TestASettingThatCannotWorkStopsTheApplication(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		vars      map[string]string
		configure func(cfg *szamlazzhu.Config)
		want      string
	}{
		"the response type":           {vars: map[string]string{"SZAMLAZZHU_RESPONSE_TYPE": "3"}, want: "SZAMLAZZHU_RESPONSE_TYPE"},
		"the timeout":                 {vars: map[string]string{"SZAMLAZZHU_TIMEOUT": "-1"}, want: "SZAMLAZZHU_TIMEOUT"},
		"the connect timeout":         {vars: map[string]string{"SZAMLAZZHU_CONNECT_TIMEOUT": "soon"}, want: "SZAMLAZZHU_CONNECT_TIMEOUT"},
		"a session driver of PHP":     {vars: map[string]string{"SZAMLAZZHU_SESSION_DRIVER": "database"}, want: "SZAMLAZZHU_SESSION_DRIVER"},
		"the address":                 {vars: map[string]string{"SZAMLAZZHU_API_URL": "szamlazz.hu"}, want: "SZAMLAZZHU_API_URL"},
		"a missing disk":              {vars: map[string]string{"SZAMLAZZHU_STORAGE_DISK": "nowhere"}, want: `there's no storage disk named "nowhere"`},
		"a missing certificate file":  {vars: map[string]string{"SZAMLAZZHU_CERT_PATH": "testdata/missing.pem"}, want: "missing.pem"},
		"a file without certificates": {vars: map[string]string{"SZAMLAZZHU_CERT_PATH": "testdata/terms.txt"}, want: "terms.txt"},
		"a response type in code":     {configure: func(cfg *szamlazzhu.Config) { cfg.ResponseType = 3 }, want: "response type is 3"},
		"a session driver in code":    {configure: func(cfg *szamlazzhu.Config) { cfg.SessionDriver = "file" }, want: `session driver is "file"`},
		"a timeout in code":           {configure: func(cfg *szamlazzhu.Config) { cfg.Timeout = -1 }, want: "timeout is negative"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			configure := test.configure
			if configure == nil {
				configure = func(*szamlazzhu.Config) {}
			}
			if err := start(test.vars, configure); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got the error %v, want one about %s", err, test.want)
			}
		})
	}
}

func TestACertificateFileThatCannotBeUsedIsNamed(t *testing.T) {
	t.Parallel()

	cfg := szamlazzhu.DefaultConfig()
	cfg.CertPath = "testdata/terms.txt"
	_, err := szamlazzhu.NewClient(cfg)

	unusable, ok := errors.AsType[*szamlazzhu.CertificateError](err)
	if !ok || unusable.Path != cfg.CertPath {
		t.Errorf("got the error %v, want a CertificateError", err)
	}
}

// Without a key the application must start, such as in its tests.
func TestTheApplicationStartsWithoutAnAPIKey(t *testing.T) {
	t.Parallel()

	if err := start(nil); err != nil {
		t.Error(err)
	}
}

func TestSecretsNeverShowInPrintedOrLoggedSettings(t *testing.T) {
	t.Parallel()

	cfg := szamlazzhu.DefaultConfig()
	cfg.APIKey = "secret-agent-key"
	cfg.Headers = map[string]string{"X-Partner-Token": "secret-token"}
	client := must(szamlazzhu.NewClient(cfg))(t)

	var out bytes.Buffer
	for _, value := range []any{cfg, &cfg, client, *client, struct{ Client *szamlazzhu.Client }{client}} {
		_, _ = fmt.Fprintf(&out, "%v %+v %#v %s\n", value, value, value, value)
	}
	slog.New(slog.NewTextHandler(&out, nil)).Info("text", "config", cfg, "client", client)
	slog.New(slog.NewJSONHandler(&out, nil)).Info("JSON", "config", cfg, "client", client)
	encoded := must(json.Marshal(cfg))(t)
	out.Write(encoded)

	for _, secret := range []string{"secret-agent-key", "secret-token"} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("%s shows in the output", secret)
		}
	}
	if !strings.Contains(out.String(), "X-Partner-Token") {
		t.Error("the header's name is missing from the output")
	}
}

// The package logs through the default logger, which an application replaces
// with its own when it runs. The test replaces it too, so it runs alone.
func TestTheLogTellsWhatHappenedWithoutTheSecrets(t *testing.T) {
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	app := newStoringApp(t)
	fakeAgent(app, createdWithSession().WithHeader("szlahu_error_code", "56").WithHeader("szlahu_error", "Az+%C3%A9rtes%C3%ADt%C5%91+nem+ment+ki"))
	cfg := szamlazzhu.From(app.Context()).Config()
	cfg.StorageDisk = "nowhere"
	must(must(szamlazzhu.NewClient(cfg))(t).GenerateInvoice(app.Context(), szamlazzhu.Invoice{Comment: "Titkos megjegyzés"}))(t)

	log := out.String()
	for _, want := range []string{
		"level=DEBUG msg=\"Sending a request to the Számla Agent.\" request=action-xmlagentxmlfile",
		"level=WARN msg=\"Szamlazz.hu created the invoice, but couldn't email it to the buyer.\" number=E-TESZT-2026-001",
		"level=ERROR msg=\"A file of szamlazz.hu couldn't be stored, because the application has no such disk.\" path=" + pdfPath,
	} {
		if !strings.Contains(log, want) {
			t.Errorf("%s is missing from:\n%s", want, log)
		}
	}
	for _, secret := range []string{apiKey, "session-from-api", "Titkos"} {
		if strings.Contains(log, secret) {
			t.Errorf("%s is in the log:\n%s", secret, log)
		}
	}
}
