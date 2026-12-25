# További számlakérések

A bizonylat kiállításán túl a kliens sztornóz egy számlát, jóváírást rögzít rajta, töröl egy díjbekérőt, és lekérdezi egy számla adatait és PDF-jét.

## Számla sztornózása

A sztornó számla megnevezi a számlát, amelyet érvénytelenít. A dátumai, a megjegyzése és a számlaképe (`Template`) elhagyható:

```go
func Reverse(ctx context.Context, number string) (string, error) {
	today := date.Today(ctx)

	reversed, err := szamlazzhu.From(ctx).GenerateReverseInvoice(ctx, szamlazzhu.ReverseInvoice{
		InvoiceNumber:   number,
		IssueDate:       today,
		FulfillmentDate: today,
		Comment:         "Cancelled order",
	})
	if err != nil {
		return "", err
	}

	return reversed.Number, nil
}
```

A válasz `*InvoiceResponse`, mint a kiállított számlánál: a sztornó számla száma, végösszegei és PDF-je.

## Jóváírás rögzítése

A jóváírási kérés megnevezi a számlát, és legfeljebb öt jóváírást tartalmaz; mindegyiknek megvan a napja, az összege és a fizetési módja:

```go
_, err = client.PayInvoice(ctx, szamlazzhu.InvoicePayment{
	InvoiceNumber: "E-TESZT-2026-001",
	CreditNotes: []szamlazzhu.InvoiceCreditNote{
		{
			Date:          date.Date{Year: 2026, Month: time.February, Day: 10},
			Amount:        numeric.FromInt(10000),
			PaymentMethod: szamlazzhu.PaymentCash,
			Description:   "First instalment",
		},
		{
			Date:   date.Date{Year: 2026, Month: time.February, Day: 20},
			Amount: numeric.FromInt(15400),
		},
	},
})
```

A jóváírás fizetési módja átutalás, hacsak mást nem adsz meg. Az összege két tizedesjeggyel megy el, a nulla összeget pedig a kliens nem küldi el.

A jóváírások hozzáadódnak azokhoz, amelyeket a szamlazz.hu a számlához már nyilvántart; a `Replace: true` hatására felváltják őket. A hatodik jóváírás `ErrTooManyCreditNotes` hibával buktatja el a kérést, mielőtt bármi elmenne.

## Díjbekérő törlése

A díjbekérő a számával törölhető, vagy annak a rendelésnek a számával, amelyhez kiállították:

```go
err = client.DeleteProforma(ctx, szamlazzhu.Number("D-TESZT-2026-001"))

err = client.DeleteProforma(ctx, szamlazzhu.OrderNumber("ORDER-1"))
```

## Számla lekérdezése

A számlát a számával, a rendelésének számával vagy a külső azonosítójával keresheted meg:

```go
byNumber := szamlazzhu.Number("E-TESZT-2026-001")
byOrder := szamlazzhu.OrderNumber("ORDER-1")
byExternalID := szamlazzhu.ExternalID("shop-42")
```

Az üres külső azonosító `ErrExternalIDEmpty` hibával buktatja el a kérést, mielőtt bármi elmenne.

### Egy számla adatai

Az `InvoiceData` azt az XML-dokumentumot adja vissza, amelyben a szamlazz.hu a számlát leírja: a fejlécét, az eladót és a vevőt, a tételeket és az összegeket. Az `InvoiceDataWithPDF` a PDF-et is elkéri vele együtt:

```go
data, err := client.InvoiceDataWithPDF(ctx, szamlazzhu.OrderNumber("ORDER-1"))
if err == nil {
	slog.InfoContext(ctx, "Found the invoice.", "number", data.Number, "xml", len(data.XML), "pdf", len(data.PDF))
}
```

A válasz egy `*InvoiceData`:

| Mező | Mit tartalmaz |
| --- | --- |
| `Number` | A számla száma. |
| `XML` | A számla adatait tartalmazó dokumentum. |
| `PDF` | A PDF, ha a lekérdezés kérte. |
| `StoredPDF` | A PDF útvonala a tárolólemezen, ha a kliens [eltárolta](mentett-fajlok.md). |

A csomag a dokumentumot nem olvassa be saját típusokba: az `XML` a válasz úgy, ahogy megérkezett, az `encoding/xml`-nek vagy annak az XML-olvasónak, amelyet az alkalmazásod használ.

### Egy számla PDF-je

Az `InvoicePDF` csak a PDF-et adja vissza, bármit mond is a `SZAMLAZZHU_DOWNLOAD_PDF`:

```go
func Download(r *web.Request) *web.Response {
	// Verify that the user may see this invoice...

	document, err := szamlazzhu.From(r).InvoicePDF(r, szamlazzhu.Number("E-TESZT-2026-001"))
	if err != nil {
		return web.Fail(err)
	}

	return web.Attachment("invoice.pdf", bytes.NewReader(document.PDF))
}
```

Az `InvoiceDataWithPDF` és az `InvoicePDF` [eltárolja a kapott PDF-et](mentett-fajlok.md), ahogy a kiállított számla is.
