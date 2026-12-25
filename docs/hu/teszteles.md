# Tesztelés

A kliens a keretrendszer [HTTP-kliensén](https://laravel.com/go/docs/http-client) keresztül küldi a kéréseit, így az alkalmazásod tesztjeiben a `httpclienttest` válaszol rájuk: egyetlen tesztnek sem kell a szamlazz.hu-val beszélnie.

## A szamlazz.hu hamisítása

Válaszolj hamis válasszal minden kérésre, amely a szamlazz.hu-hoz megy, és bukjon el minden más kimenő kérés:

```go
func TestAnInvoiceIsCreated(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{szamlazzhu.New()}}, laraveltest.FakeDisk())
	agent := httpclienttest.New(client).
		Respond("www.szamlazz.hu/*", httpclienttest.Text("%PDF-1.4").
			WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001").
			WithHeader("szlahu_nettovegosszeg", "20000").
			WithHeader("szlahu_bruttovegosszeg", "25400").
			WithHeader("Content-Type", "application/pdf")).
		PreventStrayRequests()

	client.Post("/invoices", nil).AssertOK().AssertSee("E-TESZT-2026-001")

	agent.AssertSent(func(req *httpclienttest.Request) bool {
		return req.HasFile("action-xmlagentxmlfile", "action-xmlagentxmlfile.xml")
	})
}
```

Az alkalmazásodban a `tests.New(t)` építi fel a klienst a saját beállításaidból. Az alábbi példák ezt a klienst `app`-nak hívják.

Az a teszt, amelyik nem hamisít, a valódi szamlazz.hu-nak küldi a kéréseit, a `.env` fájlodban lévő API-kulccsal. Töröld a kulcsot minden tesztre az alkalmazásod `tests/tests.go` fájljában, és ha a tesztjeidnek nincs szükségük rá, kapcsold ki a PDF-ek mentését is:

```go
laraveltest.Env(map[string]string{
	"SZAMLAZZHU_API_KEY":  "",
	"SZAMLAZZHU_SAVE_PDF": "false",
})
```

A queue a tesztekben azonnal lefuttatja a jobokat, így ugyanaz a hamisítvány válaszol arra a bizonylatra is, amelyet egy queue-ban futó [job](https://laravel.com/go/docs/queues) állít ki.

## A hamisítandó válaszok

### Kiállított számla

A szamlazz.hu a számlakérésre a bizonylat adataival válaszol a `szlahu_*` válaszfejlécekben, a törzs pedig a PDF:

| Fejléc | Amit a kliens kiolvas belőle |
| --- | --- |
| `szlahu_szamlaszam` | `Number` |
| `szlahu_id` | `ID` |
| `szlahu_nettovegosszeg`, `szlahu_bruttovegosszeg` | `NetTotal`, `GrossTotal` |
| `szlahu_kintlevoseg` | `Receivables` |
| `szlahu_vevoifiokurl` | `BuyerAccountURL`, százalékkódolva |
| `Content-Type: application/pdf` | A törzs a PDF. |

Ha a `SZAMLAZZHU_RESPONSE_TYPE` értéke `2`, a törzs egy XML-dokumentum, amely a PDF-et base64 szövegként tartalmazza egy `pdf` elemben.

A szöveges válaszhoz legalább egy `szlahu_*` fejléc és egy törzs kell, különben a kliens elutasítja. Ha egy kérésre egyik minta sem illik, a hamisítvány üres `200`-zal válaszol, és a kérés `ErrEmptyResponse` hibával áll meg.

### Elutasított kérés

Az elutasítás a fejlécekben hordozza a hibát. Az üzenet százalékkódolt, a szóköz helyén `+` áll:

```go
httpclienttest.New(app).Respond("www.szamlazz.hu/*", httpclienttest.Text("xmlagentresponse=ERROR").
	WithHeader("szlahu_error_code", "57").
	WithHeader("szlahu_error", "Hi%C3%A1nyz%C3%B3+adat"))

// The client fails with an *AgentError: "Agent hiba: [57], Hiányzó adat".
app.Post("/invoices", nil).AssertServerError()
```

A többi hibának saját hamisítványa van. A `true` értékű `szlahu_down` fejléc a karbantartás alatt álló szamlazz.hu, a `httpclienttest.FailedConnection()` pedig a kérés, amely soha nem érkezik meg:

```go
httpclienttest.New(app).Respond("www.szamlazz.hu/*", httpclienttest.FailedConnection())
```

Egy alkalmazáshoz egy hamisítvány tartozik. Ha az egymás utáni kérésekre más-más választ szeretnél, adj neki egy `httpclienttest.NewSequence`-et a válaszokkal.

### Számla lekérdezése

Az `InvoiceData` kérésre a számla XML-je a válasz, a számla számával a `szlahu_szamlaszam` fejlécben, és ha kérted, a PDF-jével base64 szövegként egy `pdf` elemben:

```go
answer := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<szamla xmlns="http://www.szamlazz.hu/szamla">
  <alap>
    <szamlaszam>E-TESZT-2026-001</szamlaszam>
  </alap>
  <pdf>JVBERi0xLjQ=</pdf>
</szamla>`).
	WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001").
	WithHeader("Content-Type", "application/xml")
```

A sikertelen lekérdezésre másfajta dokumentum a válasz, amely maga mondja meg a hibát, hibafejlécek nélkül. A kliens `*AgentError` hibával áll meg, amelynek a kódja itt `7`:

```go
refused := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<xmlszamlavalasz xmlns="http://www.szamlazz.hu/xmlszamlavalasz">
  <sikeres>false</sikeres>
  <hibakod>7</hibakod>
  <hibauzenet>Hiányzó adat: számla xml (ismeretlen számlaszám).</hibauzenet>
</xmlszamlavalasz>`).
	WithHeader("Content-Type", "application/xml")
```

### Nyugta

A nyugtakérésre olyan XML-dokumentum a válasz, amely megmondja, sikerült-e:

```go
created := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<xmlnyugtavalasz xmlns="http://www.szamlazz.hu/xmlnyugtavalasz">
  <sikeres>true</sikeres>
  <nyugta>
    <alap>
      <id>123456</id>
      <nyugtaszam>NYGTA-2026-001</nyugtaszam>
      <tipus>NY</tipus>
      <stornozott>false</stornozott>
    </alap>
  </nyugta>
  <nyugtaPdf>JVBERi0xLjQ=</nyugtaPdf>
</xmlnyugtavalasz>`).
	WithHeader("Content-Type", "application/xml")

refused := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<xmlnyugtavalasz xmlns="http://www.szamlazz.hu/xmlnyugtavalasz">
  <sikeres>false</sikeres>
  <hibakod>57</hibakod>
  <hibauzenet>Hiányzó adat</hibauzenet>
</xmlnyugtavalasz>`).
	WithHeader("Content-Type", "application/xml")
```

### Adózó

Az adózó lekérdezésére a NAV dokumentuma a válasz. A lekérdezés akkor sikerült, ha a `funcCode` értéke `OK`:

```go
answer := httpclienttest.Text(`<?xml version="1.0" encoding="UTF-8"?>
<QueryTaxpayerResponse>
  <result>
    <funcCode>OK</funcCode>
  </result>
  <taxpayerValidity>true</taxpayerValidity>
</QueryTaxpayerResponse>`).
	WithHeader("Content-Type", "application/xml")
```

## Állítások arról, ami elment

Minden kérés fájlként küldi el az XML-dokumentumát, a saját űrlapmezőjében:

| Kérés | Űrlapmező |
| --- | --- |
| `GenerateInvoice` | `action-xmlagentxmlfile` |
| `GenerateReverseInvoice` | `action-szamla_agent_st` |
| `PayInvoice` | `action-szamla_agent_kifiz` |
| `DeleteProforma` | `action-szamla_agent_dijbekero_torlese` |
| `InvoiceData`, `InvoiceDataWithPDF` | `action-szamla_agent_xml` |
| `InvoicePDF` | `action-szamla_agent_pdf` |
| `GenerateReceipt` | `action-szamla_agent_nyugta_create` |
| `GenerateReverseReceipt` | `action-szamla_agent_nyugta_storno` |
| `SendReceipt` | `action-szamla_agent_nyugta_send` |
| `ReceiptData` | `action-szamla_agent_nyugta_get` |
| `Taxpayer` | `action-szamla_agent_taxpayer` |

A fájl neve a mező neve `.xml` végződéssel. A számla csatolmányai `attachfile1`-től `attachfile5`-ig követik.

Ha azt szeretnéd ellenőrizni, mit tartalmaz egy dokumentum, olvasd ki a fájlt abból a kérésből, amelyet a hamisítvány rögzített. Az XML-elemek a Számla Agent magyar neveit viselik:

```go
agent := httpclienttest.New(app).Respond("www.szamlazz.hu/*", httpclienttest.Text("%PDF-1.4").
	WithHeader("szlahu_szamlaszam", "E-TESZT-2026-001"))

app.Post("/invoices", nil).AssertOK()

document := string(agent.Sent()[0].Files[0].Contents)
for _, element := range []string{"<nev>Customer Kft.</nev>", "<fizmod>átutalás</fizmod>"} {
	if !strings.Contains(document, element) {
		t.Errorf("%s is missing from:\n%s", element, document)
	}
}
```

## A mentett PDF-ek

A kliens a hamisított válasz PDF-jét ugyanúgy eltárolja, mint a valódiét. Hamisítsd a lemezt a `laraveltest.FakeDisk()`-kel, és a fájlra írj állítást, ahogy a [Mentett fájlok](mentett-fajlok.md#a-tesztjeidben) mutatja, vagy kapcsold ki a mentést minden tesztre, ahogy [fent](#a-szamlazzhu-hamisítása) szerepel.

## A munkamenet

A munkamenet-azonosító az alkalmazás cache-ében él, amely a tesztekben a memóriában van. Egy teszt két kérése osztozik a munkameneten; két teszt soha.
