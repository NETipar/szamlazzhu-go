// Package szamlazzhu integrates the szamlazz.hu invoicing API, the Számla
// Agent, with a Laravel application: invoices and the documents created like
// them, receipts, queries, and the taxpayer query. It is the Go port of the
// Laravel PHP package netipar/szamlazzhu.
//
// List the package in the application's options:
//
//	laravel.Options{
//		Packages: []laravel.Package{szamlazzhu.New()},
//	}
//
// Then create documents with the [Client], which [From] returns from a request
// or any other context of the application:
//
//	created, err := szamlazzhu.From(r).GenerateInvoice(r, szamlazzhu.Invoice{
//		Buyer: &szamlazzhu.Buyer{Name: "Customer Kft."},
//		// ...
//	})
//
// A field left at its zero value counts as unset. An amount is unset only when
// nothing was assigned to it, so numeric.FromInt(0) is sent as zero.
package szamlazzhu

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Package installs the szamlazz.hu client in an application. Create it with
// [New], and list it in laravel.Options.Packages.
type Package struct {
	configure []func(cfg *Config)
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: configure}
}

// Register installs the package in an application: it reads the settings from
// the environment, and registers the [Client] as a service. Settings that
// cannot work stop the application from starting.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFrom(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	// As every other path in an application's settings, a relative one starts
	// from the application's base path.
	if cfg.CertPath != "" && !filepath.IsAbs(cfg.CertPath) {
		cfg.CertPath = filepath.Join(app.Config().App.BasePath, cfg.CertPath)
	}

	if err := checkDisk(cfg, app.Config().Filesystems); err != nil {
		return err
	}

	client, err := NewClient(cfg)
	if err != nil {
		return err
	}
	app.Services(client)

	return nil
}

// From returns the [Client] of the application that ctx carries. It panics if
// the application does not list the package in its options.
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Client](ctx)
}

// checkDisk reports a storage disk that the application does not have. A
// missing disk would otherwise show only once a document has been created.
func checkDisk(cfg Config, filesystems config.Filesystems) error {
	if cfg.StorageDisk == "" || !cfg.SavePDF && !cfg.SaveResponseXML {
		return nil
	}
	if _, ok := filesystems.Disks[cfg.StorageDisk]; ok {
		return nil
	}
	disks := slices.Sorted(maps.Keys(filesystems.Disks))

	return fmt.Errorf(
		"there's no storage disk named %q: set SZAMLAZZHU_STORAGE_DISK to one of %s",
		cfg.StorageDisk, strings.Join(disks, ", "),
	)
}
