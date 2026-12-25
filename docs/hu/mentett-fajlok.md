# Mentett fájlok

A kliens kétféle fájlt tart az alkalmazásod egy [tárolólemezén](https://laravel.com/go/docs/filesystem): a bizonylatok PDF-jeit, és ha kéred, a Számla Agent válaszait.

## A PDF-ek

A kliens minden PDF-et eltárol, amelyet a szamlazz.hu küld, `szamlazzhu/pdf/<szám>.pdf` néven. Ez vonatkozik a kiállított és a sztornózott számlára, a kiállított és a sztornózott nyugtára, és arra a PDF-re is, amelyet egy lekérdezés ad vissza. A válasz megmondja, hová került a fájl:

```go
created, err := client.GenerateInvoice(ctx, szamlazzhu.Invoice{})
if err == nil {
	// szamlazzhu/pdf/E-TESZT-2026-001.pdf
	slog.InfoContext(ctx, "The invoice is created.", "pdf", created.StoredPDF)
}
```

Az útvonal a lemezhez képest értendő, így a `storage` csomag beolvassa a fájlt, és ideiglenes URL-t ad hozzá, a `web.DiskDownload` pedig letöltésként szolgálja ki:

```go
func Download(r *web.Request) *web.Response {
	// Verify that the user may see this invoice...

	return web.DiskDownload(storage.From(r), "szamlazzhu/pdf/E-TESZT-2026-001.pdf", "Invoice.pdf")
}
```

Ha a `SZAMLAZZHU_DOWNLOAD_PDF` ki van kapcsolva, nincs mit eltárolni, mert a szamlazz.hu nem küld PDF-et; a két lekérdezés, amely PDF-et kér, az `InvoicePDF` és az `InvoiceDataWithPDF`, ekkor is megkapja a magáét. Ha a PDF-et csak a válaszban szeretnéd megkapni, mentés nélkül, állítsd a `SZAMLAZZHU_SAVE_PDF`-et `false`-ra.

## A válaszok

A `SZAMLAZZHU_SAVE_RESPONSE_XML` bekapcsolásával a kliens a Számla Agent minden válaszát eltárolja, az elutasításokat is, hogy utánanézhess, mit válaszolt a szamlazz.hu. A fájl neve abból áll, amiről a válasz szól, a válasz formájából és az érkezés idejéből, a szerver időzónája szerint. Az idő mikroszekundumokat is tartalmaz, így az azonos másodpercben érkező két válasz külön fájlba kerül:

```text
szamlazzhu/xml/response-invoice-text-2026-02-09_14-30-00-123456.xml
szamlazzhu/xml/response-error-invoice-text-2026-02-09_14-31-12-004518.xml
szamlazzhu/xml/response-receipt-xml-2026-02-09_14-32-40-870021.xml
szamlazzhu/xml/response-proforma-xml-2026-02-09_14-32-58-310094.xml
szamlazzhu/xml/response-taxpayer-xml-2026-02-09_14-33-05-562207.xml
```

Az XML-válasz úgy kerül a fájlba, ahogy megérkezett. A szöveges válasznak nincs saját dokumentuma, ezért a kliens a fejléceit és a törzsét írja egybe; a PDF-törzs base64 szövegként szerepel. Ugyanígy jár el azzal a válasszal, amelynek XML-nek kellene lennie, de nem az, ahogy egy elutasításnál előfordulhat:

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

A munkamenet-süti kimarad a fájlból. Minden más benne van, amit a szamlazz.hu válaszolt, a bizonylat is, ezért a válaszokat csak ott tárold, ahol ezek az adatok őrizhetők.

## A lemez és a könyvtárak

A fájlok az alkalmazás alapértelmezett lemezére kerülnek, amelyet a `FILESYSTEM_DISK` nevez meg. A `SZAMLAZZHU_STORAGE_DISK` másik lemezt ad meg. Ha az alkalmazásodban nincs ilyen lemez, az alkalmazás nem indul el.

A könyvtárakat a `StoragePDFPath` és a `StorageXMLPath` beállítás adja, amelyeket az alkalmazásod a `szamlazzhu.New`-nak átadott függvényben állít be:

```go
szamlazzhu.New(func(cfg *szamlazzhu.Config) {
	cfg.StorageDisk = "s3"
	cfg.StoragePDFPath = "invoices"
	cfg.StorageXMLPath = "invoices/answers"
})
```

Olyan környezetben, ahol a helyi lemez nem éli túl a telepítést, tartsd a fájlokat objektumtároló lemezen.

## Ha egy fájl nem tárolható

A fájl mentése soha nem buktat el egy kérést. Mire a kliens eltárolná a PDF-et, a bizonylat már létezik a szamlazz.hu-n, és az alkalmazásodnak kell a száma, bármi történik is a fájllal. Ezért ha a lemez nem írható, vagy a bizonylat száma nem használható fájlnévként:

- a kérés sikeres, a válasz tartalmazza a bizonylat számát és a PDF-jét,
- a `StoredPDF` üres,
- a kliens hibaként naplózza a sikertelenséget, a fájl útvonalával.

Ellenőrizd a `StoredPDF`-et ott, ahol az alkalmazásod a mentett fájlra támaszkodik:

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

Az így elveszett PDF sem veszett el végleg: az `InvoicePDF` újra elkéri a szamlazz.hu-tól.

## A tesztjeidben

A kliens a [hamisított válasz](teszteles.md) PDF-jét is eltárolja. Hamisítsd a lemezt, és a mentett fájlra írj állítást:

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

A `laraveltest.FakeDisk()` az alapértelmezett lemezt hamisítja, ami a `local`, hacsak a `FILESYSTEM_DISK` mást nem mond. Az alkalmazásodban a saját `tests.New` függvényednek add át.
