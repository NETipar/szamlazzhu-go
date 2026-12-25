# Válaszok és hibák

A kliens minden kérése vagy a szamlazz.hu válaszát adja vissza, egy típusba olvasva, vagy egy hibát, amely megmondja, mi állította meg a kérést.

## A válaszok

| Kérés | Válasz |
| --- | --- |
| `GenerateInvoice`, `GenerateReverseInvoice`, `PayInvoice`, `InvoicePDF` | [`*InvoiceResponse`](szamlak.md#a-válasz) |
| `InvoiceData`, `InvoiceDataWithPDF` | [`*InvoiceData`](tovabbi-szamlakeresek.md#egy-számla-adatai) |
| `DeleteProforma` | semmi, csak a hiba |
| `GenerateReceipt`, `GenerateReverseReceipt`, `SendReceipt`, `ReceiptData` | [`*ReceiptResponse`](nyugtak.md#a-válasz) |
| `Taxpayer` | [`*TaxpayerResponse`](adozo-lekerdezes.md#a-válasz) |

Hiba esetén a válasz nil.

### Számla, amelyet a szamlazz.hu nem tudott e-mailben elküldeni

Ha a szamlazz.hu elkészíti a számlát, de nem tudja e-mailben elküldeni a vevőnek, a kérés nem bukik el: a számla létezik. A `NotificationFailed` megmondja, hogy ez történt, a kliens pedig figyelmeztetést naplóz.

```go
created, err := client.GenerateInvoice(ctx, szamlazzhu.Invoice{})
if err == nil && created.NotificationFailed {
	// Send the invoice to the buyer some other way.
}
```

## A hibák

A hiba vagy a csomag egyik `Err` kezdetű változója, amelyet az `errors.Is` ismer fel, vagy az egyik típusa, amelyet az `errors.AsType` talál meg. Az üzenetek magyarok, ahogy a szamlazz.hu SDK-jában.

### Mielőtt bármi elmenne

| Hiba | Mikor | Üzenet |
| --- | --- | --- |
| `ErrSimpleItemsNotAllowed` | Szállítólevél vagy helyesbítő számla kér egyszerűsített tételeket. | `Egyszerűsített számlaképet szállítólevél és helyesbítő számla esetén nem lehet használni` |
| `ErrTooManyAttachments` | Egy számlához ötnél több csatolmány tartozik. | `Egy számlához legfeljebb 5 fájl csatolható` |
| `ErrTooManyCreditNotes` | Egy jóváírási kérés vagy egy nyugta ötnél több jóváírást tartalmaz. | `Egy kérésben legfeljebb 5 jóváírás rögzíthető` |
| `ErrCarrierMissing` | Egy fuvarlevélhez nem tartozik futárszolgálat. | `A fuvarlevélhez nincs futárszolgálat megadva` |
| `ErrExternalIDEmpty` | A külső azonosító szerinti lekérdezés azonosítója üres. | `A külső számlaazonosító üres` |
| `*InvalidXMLError` | Egy érték olyasmit tartalmaz, amit az XML nem tud hordozni, például vezérlőkaraktert vagy érvénytelen UTF-8-at. Az `Element` megnevezi az XML-elemet. | `Az összeállított XML nem érvényes: …` |

### Útközben

| Hiba | Mikor | Üzenet |
| --- | --- | --- |
| `*ConnectionError` | A kérés nem érte el a szamlazz.hu-t, a válasz nem érkezett meg időben, a kontextus véget ért, vagy a kérést így nem lehetett elküldeni. Az `Err` a HTTP-kliens hibája. | `Sikertelen kapcsolódás - …` |

A cache hibája itt nem hiba: lásd [A munkamenet](kapcsolat.md#a-munkamenet).

### A válaszban

| Hiba | Mikor | Üzenet |
| --- | --- | --- |
| `*AgentError` | A Számla Agent elutasította a kérést. Az agent hibakódját és üzenetét tartalmazza. | `Agent hiba: [57], …` |
| `*TaxpayerError` | Az adózó lekérdezését elutasították. A kódja szó. | `Agent hiba: [INVALID_REQUEST], …` |
| `ErrSystemDown` | A szamlazz.hu karbantartás alatt áll. | `Az oldal jelenleg karbantartás alatt áll. Kérjük, látogass vissza pár perc múlva.` |
| `ErrEmptyResponse` | A válasznak nincs törzse. | `A Számla Agent válaszában nincs tartalom!` |
| `ErrInvalidResponse` | A válasz nem a Számla Agenté, hanem például egy közbenső szerver hibaoldala. A kérés [ettől még megérkezhetett](#kérés-amely-talán-megérkezett). | `Érvénytelen válasz!` |
| `*ResponseXMLError` | A válasz XML-je nem olvasható. | `A válasz XML feldolgozása sikertelen: …` |

A Számla Agent az elutasítást a `szlahu_error` válaszfejlécekben közli, vagy csak az XML-törzsben, ahogy a sikertelen lekérdezésnél teszi. A kliens mindkettőt `*AgentError` hibába olvassa.

### A beállításokban

A `*CertificateError` nem egy kérés hibája. A használhatatlan [tanúsítványfájl](kapcsolat.md#saját-tanúsítványfájl) megállítja az alkalmazás indulását, és a `szamlazzhu.NewClient` is ezt a hibát adja vissza. Az üzenete: `A megadott certifikációs fájl nem használható …`.

## Egy hiba kezelése

Azokat a hibákat kezeld, amelyekkel az alkalmazásod kezdeni tud valamit, a többit add tovább:

```go
func Store(r *web.Request) *web.Response {
	ctx := context.WithoutCancel(r)

	created, err := szamlazzhu.From(ctx).GenerateInvoice(ctx, szamlazzhu.Invoice{})
	if refused, ok := errors.AsType[*szamlazzhu.AgentError](err); ok {
		// szamlazz.hu refused the document: tell the user why.
		return web.Abortf(http.StatusUnprocessableEntity, "Refused (%d): %s", refused.Code, refused.Message)
	}
	if errors.Is(err, szamlazzhu.ErrSystemDown) {
		// Nothing is wrong with the document: try again later.
		return web.Abortf(http.StatusServiceUnavailable, "szamlazz.hu is under maintenance.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(created.Number)
}
```

A `web.Fail` [jelenti](https://laravel.com/go/docs/errors) a hibát, és `500`-zal válaszol. A job visszaadja a hibát, amitől a futása sikertelen lesz.

### Az agent hibakódja

Az `AgentError` a Számla Agent kódját tartalmazza, vagy nullát, ha nem küldött kódot, és az üzenetét úgy, ahogy a szamlazz.hu írta:

```go
refused := &szamlazzhu.AgentError{Code: 57, Message: "Hiányzó adat"}

message := refused.Error() // Agent hiba: [57], Hiányzó adat
```

### Kérés, amely talán megérkezett

Az a `*ConnectionError`, amelynek az `Err` mezője `*httpclient.ConnectionError`, nem mondja meg, megkapta-e a szamlazz.hu a kérést. Ha a válasz nem érkezett meg időben, a szamlazz.hu ettől még elkészíthette a bizonylatot, és a kérés újraküldése egy másodikat hozna létre. Ugyanez igaz az `ErrInvalidResponse` hibára.

Add meg minden számlán az `OrderNumber`-t a saját rendelésed számával, és ez alapján kérdezd le a számlát, mielőtt újra elküldenéd a kérést:

```go
func Issue(ctx context.Context, invoice szamlazzhu.Invoice) (string, error) {
	client := szamlazzhu.From(ctx)

	created, err := client.GenerateInvoice(ctx, invoice)
	if _, ok := errors.AsType[*httpclient.ConnectionError](err); ok || errors.Is(err, szamlazzhu.ErrInvalidResponse) {
		// The invoice may exist: look for it before trying again.
		existing, lookupErr := client.InvoiceData(ctx, szamlazzhu.OrderNumber(invoice.OrderNumber))
		if lookupErr == nil {
			return existing.Number, nil
		}
	}
	if err != nil {
		return "", err
	}

	return created.Number, nil
}
```

Ha a kontextus ért véget, ez a lekérdezés is elbukik, és a következő próbálkozásnak kell rákérdeznie.

Ha ugyanazzal a rendelésszámmal más bizonylatot is kiállítasz, például díjbekérőt, a lekérdezés azt is megtalálhatja. Ilyenkor ellenőrizd az `XML`-ben, hogy a talált bizonylat valóban a számla.

A nyugtánál ugyanerre a `CallID` szolgál: lásd [Duplikáció elkerülése](nyugtak.md#duplikáció-elkerülése).

### Job, amely újra fut

Egy queue-ban futó [job](https://laravel.com/go/docs/queues) alapértelmezés szerint egyszer fut le, és akkor fut újra, ha a beállításai megadják a `Tries`-t, vagy ha a hibája után te indítod újra. Minden futáskor kérdezzen rá előbb a számlára:

```go
package jobs

import (
	"context"
	"errors"

	"github.com/netipar/szamlazzhu-go"
)

// CreateInvoice creates the invoice of an order, unless there is one already.
type CreateInvoice struct {
	OrderNumber string
}

func (j CreateInvoice) Handle(ctx context.Context) error {
	client := szamlazzhu.From(ctx)

	_, err := client.InvoiceData(ctx, szamlazzhu.OrderNumber(j.OrderNumber))
	if err == nil {
		// An earlier attempt created the invoice.
		return nil
	}
	if _, refused := errors.AsType[*szamlazzhu.AgentError](err); !refused {
		// Whether the invoice exists is still unknown.
		return err
	}

	_, err = client.GenerateInvoice(ctx, szamlazzhu.Invoice{
		OrderNumber: j.OrderNumber,
		// ...
	})

	return err
}
```

### Fájl, amelyet nem lehetett eltárolni

A PDF vagy a válasz mentése soha nem buktat el egy kérést, mert a bizonylat addigra már létezik a szamlazz.hu-n. Lásd: [Mentett fájlok](mentett-fajlok.md#ha-egy-fájl-nem-tárolható).
