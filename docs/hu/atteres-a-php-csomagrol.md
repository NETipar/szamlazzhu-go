# Áttérés a PHP-csomagról

Ez a csomag a [`netipar/szamlazzhu`](https://github.com/NETipar/szamlazzhu) Laravel PHP-csomag Go-portja. Ugyanazokat a kéréseket küldi, és a beállításai megtartották a nevüket. Ez az útmutató azt sorolja fel, ami másképp olvasandó.

## A kliens

A PHP-csomag `Client` osztálya itt a `*szamlazzhu.Client`, amelyet a `szamlazzhu.From` ad vissza egy kérésből vagy az alkalmazásod bármely más kontextusából. Minden metódus ezt a kontextust kapja első paraméterként. A kérések megtartották a nevüket, ezekkel az eltérésekkel:

| PHP-csomag | Ez a csomag |
| --- | --- |
| `generateInvoice`, `generatePrePaymentInvoice`, `generateFinalInvoice`, `generateCorrectiveInvoice`, `generateProforma`, `generateDeliveryNote` | `GenerateInvoice`; a bizonylat fajtáját a `Kind` adja |
| `generateReverseInvoice` | `GenerateReverseInvoice` |
| `payInvoice` | `PayInvoice` |
| `deleteProforma` | `DeleteProforma` |
| `getInvoiceData` | `InvoiceData`, vagy a `$downloadPdf` helyett `InvoiceDataWithPDF` |
| `getInvoicePdf` | `InvoicePDF` |
| `generateReceipt`, `generateReverseReceipt`, `sendReceipt` | `GenerateReceipt`, `GenerateReverseReceipt`, `SendReceipt` |
| `getReceiptData`, `getReceiptPdf` | `ReceiptData`: a kettő ugyanazt a kérést küldi |
| `getTaxPayer` | `Taxpayer` |
| `addCustomHeader` | `WithHeader`, amely a kliens másolatát adja vissza |

PHP-ban a látogató, aki elhagyja az oldalt, nem állítja meg a szamlazz.hu-hoz menő kérést. Itt a kérés a kontextusával együtt ér véget, ezért a bizonylatokat egy job állítsa ki, vagy [válaszd le a kontextust a látogatóról](kapcsolat.md#a-kérés-kontextusa).

## A bizonylatok

- **Egyetlen számlatípus.** Az `Invoice` áll a PHP-csomag `Invoice`, `PrePaymentInvoice`, `FinalInvoice`, `CorrectiveInvoice`, `Proforma` és `DeliveryNote` osztálya helyett. A bizonylatot a `Kind` választja ki: `KindInvoice`, `KindPrepayment`, `KindFinal`, `KindCorrective`, `KindProforma` vagy `KindDeliveryNote`.
- **Nincs fejlécobjektum.** A `getHeader()` mezői magán a bizonylaton vannak: a `$invoice->getHeader()->setPaymentMethod(...)` itt a `PaymentMethod` mező.
- **Struct literálok.** Nincsenek setterek. A `setIssueDate` itt az `IssueDate` mező, az `addItem` itt az `Items` egy eleme.
- **Beállítatlan mezők.** Az elhagyott mező az, ami PHP-ban a `null`. A `SendEmail`, a `TaxPayer`, a `ContinuedFulfillment` és a `DataDeletionCode` pointer, így a `false` és a nulla is elküldhető: `new(false)`, `new(0)`. Egy összeg csak akkor beállítatlan, ha semmit nem adtál neki értékül, a nulla pedig `numeric.FromInt(0)`.
- **A kérésnek saját típusa van.** A sztornó számla egy `ReverseInvoice`, amely megnevezi a számlát; a jóváírás egy `InvoicePayment` a maga `InvoiceCreditNote`-jaival; az e-mailben küldött nyugta egy `ReceiptEmail`; a lekérdezés pedig `Number`-t, `OrderNumber`-t vagy `ExternalID`-t kap a szöveg és a `LookupType` helyett.
- **Jóváírások.** A `setAdditive(false)` itt `Replace: true`.
- **Dátumok és összegek.** A dátum `date.Date`, nem szöveg, az összeg `numeric.Decimal`, nem lebegőpontos szám.
- **Az áfakulcs.** A `VATPercent(27)` és a `VATDecimal` bármilyen százalékot elfogad; a kódok konstansok, például a `VATAAM`.
- **Csatolmányok.** Az `addAttachment($path)` itt az `Attachments` egy eleme, `httpclient.AttachFile(path)`. A `httpclient.AttachData` memóriában lévő fájlt csatol.

```go
invoice := szamlazzhu.Invoice{
	Kind:          szamlazzhu.KindProforma,
	IssueDate:     date.Date{Year: 2026, Month: time.February, Day: 9},
	PaymentMethod: szamlazzhu.PaymentBankTransfer,
	Items: []szamlazzhu.InvoiceItem{{
		Name: "Product name",
		VAT:  szamlazzhu.VATPercent(27),
		// ...
	}},
}
```

Azok az API-k, amelyeket a PHP-csomag README-je elavultként sorol fel, nincsenek portolva.

## A válaszok

A PHP-csomag minden kérésre `ApiResponse`-szal válaszol. Itt a kérés egy választ és egy hibát ad vissza, és minden válaszfajtának saját típusa van:

| PHP-csomag | Ez a csomag |
| --- | --- |
| `isSuccess()`, `isFailed()` | Az, hogy a hiba nil-e. |
| `getErrorCode()`, `getErrorMsg()`, a kivételek | A hiba, például egy `*AgentError` a `Code` és a `Message` mezőjével. |
| `getDocumentNumber()` | `Number` |
| `getPdfFile()`, `toPdf()` | `PDF` |
| `toXml()` | `XML` azokon a válaszokon, amelyek XML-dokumentumok |
| `hasInvoiceNotificationSendError()` | `NotificationFailed` |
| `toArray()`, `toJson()` | Nincs: az `XML`-t az `encoding/xml`-lel olvasd. |

A számla adatai, a nyugta tételei és az adózó adatai nem kerülnek típusokba: az `XML` a választ úgy tartalmazza, ahogy megérkezett.

## A hibák

A PHP-csomag kivételosztályai itt hibaértékek és hibatípusok. Az üzeneteik ugyanazok a magyar üzenetek.

| PHP-csomag | Ez a csomag |
| --- | --- |
| `ConnectionException` | `*ConnectionError` |
| `ResponseException` | `*AgentError`, `*TaxpayerError`, `ErrSystemDown`, `ErrEmptyResponse`, `ErrInvalidResponse`, `*ResponseXMLError` |
| `ValidationException` | `ErrSimpleItemsNotAllowed`, `ErrExternalIDEmpty` |
| Az `addAttachment` `InvalidArgumentException`-je | `ErrTooManyAttachments`, a kérés küldésekor |
| `XmlBuildException` | `*InvalidXMLError` |

Négy eset itt hibával áll meg, a PHP-csomagban viszont átmegy:

- Az ötnél több jóváírás `ErrTooManyCreditNotes` hibát ad: a PHP-csomag `addCreditNote` metódusa megtartja az első ötöt, a többit eldobja.
- A kérés küldésekor beolvashatatlan csatolmány `*ConnectionError` hibát ad: a PHP-csomag kihagyja, és figyelmeztetést naplóz.
- A beolvashatatlan tanúsítványfájl `*CertificateError` hibával megállítja az alkalmazás indulását: a PHP-csomag figyelmen kívül hagyja.
- A díjbekérő törlése `ErrInvalidResponse` hibát ad, ha a válasz nem a Számla Agenté, hanem például egy proxy hibaoldala: a PHP-csomag minden hiba nélküli választ sikernek vesz.

## Beállítások

A `SZAMLAZZHU_*` változók megtartották a nevüket és az alapértéküket, ezekkel az eltérésekkel:

| Beállítás | Eltérés |
| --- | --- |
| `SZAMLAZZHU_SESSION_DRIVER` | `cache` vagy `none`. A `file` és a `database` driver nincs meg: a keretrendszer cache-ének saját adatbázis- és Redis-store-ja van. A `null`-t `none`-ként írd, mert a környezet a `null`-t hiányzó értékként olvassa. |
| `SZAMLAZZHU_SESSION_DISK`, `SZAMLAZZHU_SESSION_TABLE` | Nincs meg, ahogy a migráció sem. |
| `SZAMLAZZHU_STORAGE_DISK` | Nélküle a fájlok az alkalmazás alapértelmezett lemezére kerülnek, nem mindig a `local`-ra. |
| `SZAMLAZZHU_SAVE_REQUEST_XML` | Nincs meg. A kérés tartalmazza az API-kulcsot, és a PHP-csomag sem tárolja el. |
| `SZAMLAZZHU_LOG_CHANNEL` | Nincs meg. A kliens az alkalmazás naplójába ír, ahol a `LOG_LEVEL` `szamlazzhu-go` néven szűri. |
| `storage.pdf_path`, `storage.xml_path`, `session.cache_prefix`, `session.ttl` | A `szamlazzhu.Config` `StoragePDFPath`, `StorageXMLPath`, `SessionCachePrefix` és `SessionTTL` mezői, a `szamlazzhu.New`-nak átadott függvényben állíthatók. |

Nincs publikálandó konfigurációs fájl, és nincs facade: lásd [Konfiguráció](konfiguracio.md). Az olyan érték, amellyel a csomag nem tud mit kezdeni, megállítja az alkalmazás indulását.

## Mentett fájlok

- A mentett válaszból kimarad a munkamenet-süti, az XML-válasz pedig úgy kerül a fájlba, ahogy megérkezett, a válaszfejlécek nélkül, amelyeket a PHP-csomag hozzátesz.
- A mentett válasz nevében szereplő idő mikroszekundumokat is tartalmaz, így az azonos másodpercben érkező két válasz nem írja felül egymást.
- Az a fájl, amelyet nem lehet eltárolni, nem buktatja el a kérést, és a `StoredPDF` megmondja, eltárolódott-e a PDF.

## Ami a két csomagban közös

A kérésdokumentumok azonosak: ennek a csomagnak a tesztjei minden kérést összevetnek azzal az XML-lel, amelyet a PHP-csomag ugyanarra a bizonylatra küld.
