# Számlák

A `GenerateInvoice` számlát készít a szamlazz.hu-n, és minden más bizonylatot, amelyet a szamlazz.hu a számlához hasonlóan állít ki: előlegszámlát, végszámlát, helyesbítő számlát, díjbekérőt és szállítólevelet.

## Számla készítése

Vedd elő a klienst a kontextusból, töltsd ki a bizonylatot, és küldd el. Ez a queue-ban futó [job](https://laravel.com/go/docs/queues) egy rendelés számláját készíti el:

```go
package jobs

import (
	"context"
	"log/slog"

	"github.com/netipar/szamlazzhu-go"
	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

// CreateInvoice creates the invoice of an order.
type CreateInvoice struct {
	OrderNumber string
}

func (j CreateInvoice) Handle(ctx context.Context) error {
	today := date.Today(ctx)

	created, err := szamlazzhu.From(ctx).GenerateInvoice(ctx, szamlazzhu.Invoice{
		IssueDate:       today,
		FulfillmentDate: today,
		PaymentDue:      today.AddDays(8),
		PaymentMethod:   szamlazzhu.PaymentBankTransfer,
		Currency:        szamlazzhu.CurrencyHUF,
		Language:        szamlazzhu.LanguageHungarian,
		OrderNumber:     j.OrderNumber,
		Buyer: &szamlazzhu.Buyer{
			Name:      "Customer Kft.",
			ZipCode:   "1234",
			City:      "Budapest",
			Address:   "Main Street 1.",
			TaxNumber: "12345678-1-42",
		},
		Items: []szamlazzhu.InvoiceItem{{
			Name:         "Product name",
			Quantity:     numeric.FromInt(2),
			QuantityUnit: "db",
			NetUnitPrice: numeric.FromInt(10000),
			VAT:          szamlazzhu.VATPercent(27),
			NetPrice:     numeric.FromInt(20000),
			VATAmount:    numeric.FromInt(5400),
			GrossAmount:  numeric.FromInt(25400),
		}},
	})
	if err != nil {
		return err
	}

	slog.InfoContext(ctx, "The invoice is created.", "number", created.Number)

	return nil
}
```

A kérés a kontextusával együtt ér véget, ezért a bizonylatot egy job állítsa ki, ne a látogató kérése. Arról, hogyan állíthatsz ki bizonylatot handlerben, [A kérés kontextusa](kapcsolat.md#a-kérés-kontextusa) szól; arról pedig, hogyan nem készít a job az újrafutásakor második számlát, a [Job, amely újra fut](valaszok-es-hibak.md#job-amely-újra-fut).

Az elhagyott mező beállítatlannak számít.

A Számla Agent sémája megköveteli a bizonylat teljesítési dátumát, fizetési határidejét, fizetési módját, pénznemét és nyelvét, a vevő nevét, irányítószámát, települését és címét, valamint a tétel nevét, mennyiségét, mennyiségi egységét, áfakulcsát és minden összegét.

## A bizonylatfajták

A bizonylatot a `Kind` választja ki. Minden fajta mezői megegyeznek a számláéval:

| Fajta | Bizonylat | Ami a számla mezőin felül kell hozzá |
| --- | --- | --- |
| `KindInvoice` | Számla. Ez a bizonylat fajtája, ha mást nem adsz meg. | |
| `KindPrepayment` | Előlegszámla. | |
| `KindFinal` | Végszámla. | `PrepaymentInvoiceNumber`: az előlegszámla, amelyet lezár. |
| `KindCorrective` | Helyesbítő számla. | `CorrectedInvoiceNumber`: a számla, amelyet módosít. |
| `KindProforma` | Díjbekérő. | |
| `KindDeliveryNote` | Szállítólevél. | |

```go
final := szamlazzhu.Invoice{
	Kind:                    szamlazzhu.KindFinal,
	PrepaymentInvoiceNumber: "E-TESZT-2026-001",
	// ...
}

corrective := szamlazzhu.Invoice{
	Kind:                   szamlazzhu.KindCorrective,
	CorrectedInvoiceNumber: "E-TESZT-2026-002",
	// ...
}
```

A díjbekérőt követő számla a `ProformaNumber` mezőben nevezi meg a díjbekérőt. A sztornó számla külön kérés: lásd [További számlakérések](tovabbi-szamlakeresek.md#számla-sztornózása).

## A fejléc mezői

| Mező | Mit állít be |
| --- | --- |
| `IssueDate`, `FulfillmentDate`, `PaymentDue` | A bizonylat dátumai. |
| `PaymentMethod` | A fizetés módja: egy `PaymentMethod`. |
| `Currency` | Az összegek pénzneme: egy `Currency`, például `CurrencyHUF`. |
| `Language` | A bizonylat nyelve: egy `Language`, például `LanguageHungarian`. |
| `Comment` | A bizonylatra nyomtatott megjegyzés. |
| `ExchangeBank`, `ExchangeRate` | A deviza árfolyamát adó bank és az árfolyam. |
| `OrderNumber` | A rendelés száma, amelyhez a bizonylat tartozik. Később ez alapján is lekérdezheted a bizonylatot. |
| `ProformaNumber` | A díjbekérő, amelyet a bizonylat követ. |
| `PrepaymentInvoiceNumber` | Az előlegszámla, amelyet a végszámla lezár. |
| `CorrectedInvoiceNumber` | A számla, amelyet a helyesbítő számla módosít. |
| `Prefix` | A bizonylatszám előtagja. |
| `ExtraLogo` | A szamlazz.hu-fiókodba feltöltött extra logó fájlneve. |
| `CorrectionToPay` | A fizetendő összeg korrekciója. A nullát a kliens nem küldi el. |
| `Paid` | Ki van-e már fizetve a bizonylat. |
| `EUVAT` | Magyarországon kívüli EU-s adóalany-e a vevő. |
| `Template` | A számlakép elrendezése: egy `InvoiceTemplate`, például `TemplateTraditional`. |
| `PreviewPDF` | Csak [előnézeti PDF-et](#előnézet) készítsen-e a szamlazz.hu a bizonylat kiállítása helyett. |
| `SimpleItems` | Egyszerűsített tételeket mutasson-e a számlakép. |

Szállítólevélen és helyesbítő számlán nem lehet egyszerűsített tétel. Az ilyen bizonylatot a kliens `ErrSimpleItemsNotAllowed` hibával utasítja el, mielőtt bármit elküldene.

### Dátumok és összegek

A dátum `date.Date`, az összeg `numeric.Decimal`, így egyetlen összeg sem megy át lebegőpontos számon. A `numeric.FromInt` egész számot vesz át, a `numeric.MustParse` tört értékű konstanst, a `numeric.Parse` pedig olyan szöveget, amely érvénytelen is lehet:

```go
invoice := szamlazzhu.Invoice{
	IssueDate:    date.Date{Year: 2026, Month: time.February, Day: 9},
	Currency:     szamlazzhu.CurrencyEUR,
	ExchangeBank: "MNB",
	ExchangeRate: numeric.MustParse("395.25"),
	Items: []szamlazzhu.InvoiceItem{{
		Quantity:     numeric.FromInt(2),
		NetUnitPrice: numeric.MustParse("9.99"),
	}},
}
```

A `date.Today` a szerver időzónája szerinti napot adja, ez pedig általában UTC. Budapesten röviddel éjfél után ez még az előző nap. A `date.TodayIn` az időzónát is átveszi:

```go
budapest, err := time.LoadLocation("Europe/Budapest")
today := date.TodayIn(ctx, budapest)
```

Egy összeg csak akkor beállítatlan, ha semmit nem adtál neki értékül. A tétel beállítatlan összege üresen megy el, és a szamlazz.hu elutasítja, így az elfelejtett összegből soha nem lesz nulla a számlán. A nullát `numeric.FromInt(0)`-ként add meg.

### A fizetési mód

A `Payment` kezdetű konstansok a szamlazz.hu által ismert módokat nevezik meg. A szamlazz.hu a szöveget úgy nyomtatja a bizonylatra, ahogy kapja, ezért a `PaymentMethod` bármilyen más módot is elvisz:

```go
transfer := szamlazzhu.PaymentBankTransfer     // átutalás
onDelivery := szamlazzhu.PaymentCashOnDelivery // utánvét
revolut := szamlazzhu.PaymentMethod("Revolut") // Revolut
```

## Az eladó

Az eladó adatait a fiókod tartalmazza, ezért a bizonylathoz nem kell `Seller`. A `Seller` egy bizonylatra felülír közülük néhányat: a bankot és a bankszámlaszámot, az aláírót (`SignatoryName`), valamint az értesítő e-mail válaszcímét, tárgyát és szövegét.

```go
invoice := szamlazzhu.Invoice{
	Seller: &szamlazzhu.Seller{
		BankName:          "OTP Bank",
		BankAccountNumber: "11111111-22222222-33333333",
		EmailReplyTo:      "billing@example.com",
		EmailSubject:      "Your invoice",
		EmailContent:      "Thank you for your order.",
	},
}
```

## A vevő

A szamlazz.hu-nak legalább a vevő neve és címe kell. Ha azt szeretnéd, hogy a szamlazz.hu e-mailben elküldje a bizonylatot a vevőnek, add meg az e-mail-címét, és kapcsold be a küldést. A `SendEmail` pointer, mert ha elhagyod, a szamlazz.hu dönt a küldésről:

```go
buyer := &szamlazzhu.Buyer{
	Name:        "Customer Kft.",
	Country:     "Magyarország",
	ZipCode:     "1234",
	City:        "Budapest",
	Address:     "Main Street 1.",
	TaxNumber:   "12345678-1-42",
	Email:       "customer@example.com",
	SendEmail:   new(true),
	PhoneNumber: "+36201234567",
}
```

A többi mező: az EU-s adószám (`TaxNumberEU`), a csoportazonosító szám (`GroupID`), a Számla Agent adóalany-kódja (`TaxPayer`, pointer, például `new(1)`), a külön postázási cím (`PostalName`, `PostalCountry`, `PostalZipCode`, `PostalCity`, `PostalAddress`), a vevő azonosítója a saját nyilvántartásodban (`ID`), az aláíró (`SignatoryName`), a megjegyzés (`Comment`) és a főkönyvi adatok (`Ledger`, egy `BuyerLedger`).

## A tételek

A szamlazz.hu nem számol: minden sorhoz küldd el a nettó értéket, az áfa összegét és a bruttó értéket is, a mennyiség és az egységár mellett.

```go
item := szamlazzhu.InvoiceItem{
	Name:         "Consulting",
	ID:           "SKU-1",
	Quantity:     numeric.FromInt(3),
	QuantityUnit: "hour",
	NetUnitPrice: numeric.FromInt(20000),
	VAT:          szamlazzhu.VATPercent(27),
	NetPrice:     numeric.FromInt(60000),
	VATAmount:    numeric.FromInt(16200),
	GrossAmount:  numeric.FromInt(76200),
	Comment:      "January",
	Ledger: &szamlazzhu.InvoiceItemLedger{
		RevenueLedgerNumber: "911",
		VATLedgerNumber:     "467",
	},
}
```

A `DataDeletionCode`, egy pointer, például `new(3)`, a Számla Agent `torloKod` kódja a sorhoz.

### Az áfakulcs

A kulcs vagy százalék, vagy egy olyan kód, amelyet a szamlazz.hu a százalék nélküli sorokra ismer. A `VATPercent` egész számot vesz át, a `VATDecimal` tört értékű kulcsot, vagy olyat, amely egy decimális oszlopból jön:

```go
hungarian := szamlazzhu.VATPercent(27)                      // 27
finnish := szamlazzhu.VATDecimal(numeric.MustParse("25.5")) // 25.5
exempt := szamlazzhu.VATAAM                                 // AAM
```

A kódok: `VATTAM`, `VATAAM`, `VATEU`, `VATEUK`, `VATMAA`, `VATFAFA`, `VATKAFA`, `VATAKK`, `VATTAHK`, `VATEUT`, `VATEUKT`, `VATKBAET`, `VATKBAUK`, `VATEAM`, `VATATK`, `VATEUFAD37`, `VATEUFADE`, `VATEUE` és `VATHO`.

## Fuvarlevél

Ha a bizonylathoz fuvarlevél tartozik, a szamlazz.hu kinyomtatja. Minden futárszolgálatnak saját adatai vannak:

```go
invoice := szamlazzhu.Invoice{
	Waybill: &szamlazzhu.Waybill{
		Destination: "Budapest",
		Barcode:     "PNTM0000012345",
		Carrier: szamlazzhu.MPL{
			BuyerCode:    "0000012345",
			Weight:       "2.5",
			InsuredValue: numeric.FromInt(25400),
		},
	},
}
```

A futárszolgálatok: `MPL`, `PPP` (Pick Pack Pont), `Sprinter` és `Transoflex`. A futárszolgálat nélküli fuvarlevél `ErrCarrierMissing` hibával buktatja el a kérést, mielőtt bármi elmenne.

## Csatolmányok

A számlához csatolt fájlokat a szamlazz.hu a számlaértesítő e-maillel együtt küldi el. Egy számlához legfeljebb öt fájl csatolható, úgy, ahogy a keretrendszer HTTP-kliense egy fájlt leír: a lemezről vagy a memóriából.

```go
invoice := szamlazzhu.Invoice{
	Attachments: []httpclient.Attachment{
		httpclient.AttachFile("storage/app/private/terms.pdf"),
		httpclient.AttachData([]byte("Thank you for your order."), "note.txt"),
	},
}
```

A relatív útvonal az alkalmazásod alapkönyvtárához képest értendő. Tárolólemezen lévő fájl csatolásához olvasd be, és a tartalmát add át az `AttachData`-nak. A hatodik csatolmány `ErrTooManyAttachments` hibával buktatja el a kérést, mielőtt bármi elmenne.

Az `AttachFile` a kérés küldése közben olvassa be a fájlt. A beolvashatatlan fájl félbeszakítja a kérést, és `*ConnectionError` hibával buktatja el, ezért előbb ellenőrizd, hogy a fájl a helyén van-e.

## A válasz

A `GenerateInvoice` egy `*InvoiceResponse`-t ad vissza:

| Mező | Mit tartalmaz |
| --- | --- |
| `Number` | A bizonylat száma. |
| `ID` | A bizonylat azonosítója a szamlazz.hu-n, vagy nulla, ha nem küldött. |
| `NetTotal`, `GrossTotal` | A bizonylat végösszegei, vagy nil, ha a szamlazz.hu nem küldött. |
| `Receivables` | A vevő fennálló tartozása, vagy nil, ha a szamlazz.hu nem küldött. |
| `BuyerAccountURL` | A cím, ahol a vevő a szamlazz.hu-fiókjában eléri a bizonylatot. |
| `PDF` | A PDF, ha a `SZAMLAZZHU_DOWNLOAD_PDF` be van kapcsolva. |
| `StoredPDF` | A PDF útvonala a tárolólemezen, ha a kliens [eltárolta](mentett-fajlok.md). |
| `NotificationFailed` | Elkészült-e úgy a bizonylat, hogy a szamlazz.hu nem tudta e-mailben elküldeni a vevőnek. |

A szamlazz.hu által elutasított kérés `*AgentError` hibával áll meg. Lásd: [Válaszok és hibák](valaszok-es-hibak.md).

## Előnézet

A `PreviewPDF` hatására a szamlazz.hu úgy készíti el a bizonylat PDF-jét, hogy a bizonylatot nem állítja ki. Így megmutathatod a bizonylatot, mielőtt végleges lenne:

```go
preview, err := client.GenerateInvoice(ctx, szamlazzhu.Invoice{
	PreviewPDF: true,
	// ...
})
```

Az előnézetre adott válasz a PDF-et és a végösszegeket tartalmazza, számlaszámot nem: a `Number` üres. Az előnézet PDF-jét a kliens nem tárolja el, mert a mentett PDF a számáról kapja a nevét.
