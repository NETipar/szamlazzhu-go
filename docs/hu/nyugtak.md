# Nyugták

A kliens nyugtát készít, sztornózza, e-mailben elküldeti a szamlazz.hu-val, és lekérdezi az adatait.

## Nyugta készítése

A szamlazz.hu-nak legalább a nyugtaszám előtagja, a fizetési mód és a pénznem kell. Ahogy a számlánál, a szamlazz.hu itt sem számol: minden sor minden összegét küldd el.

```go
func Sell(ctx context.Context) (string, error) {
	created, err := szamlazzhu.From(ctx).GenerateReceipt(ctx, szamlazzhu.Receipt{
		Prefix:        "NYGTA",
		PaymentMethod: szamlazzhu.PaymentCash,
		Currency:      szamlazzhu.CurrencyHUF,
		Comment:       "Thank you!",
		Items: []szamlazzhu.ReceiptItem{{
			Name:         "Product name",
			Quantity:     numeric.FromInt(1),
			QuantityUnit: "db",
			NetUnitPrice: numeric.FromInt(10000),
			VAT:          szamlazzhu.VATPercent(27),
			NetPrice:     numeric.FromInt(10000),
			VATAmount:    numeric.FromInt(2700),
			GrossAmount:  numeric.FromInt(12700),
		}},
		CreditNotes: []szamlazzhu.ReceiptCreditNote{{Amount: numeric.FromInt(12700)}},
	})
	if err != nil {
		return "", err
	}

	return created.Number, nil
}
```

A tétel elhagyott összege üresen megy el, és a szamlazz.hu elutasítja. A nullát `numeric.FromInt(0)`-ként add meg.

Ahogy a számlánál, a kérés itt is a kontextusával együtt ér véget, ezért a nyugtát egy job állítsa ki, vagy [válaszd le a kontextust a látogatóról](kapcsolat.md#a-kérés-kontextusa).

### A nyugta mezői

| Mező | Mit állít be |
| --- | --- |
| `Prefix` | A nyugtaszám előtagja. |
| `PaymentMethod` | A fizetés módja. |
| `Currency` | Az összegek pénzneme. |
| `ExchangeRate`, `ExchangeBank` | A deviza árfolyama és az azt adó bank. |
| `Comment` | A nyugtára nyomtatott megjegyzés. |
| `PDFTemplate` | A PDF-sablon neve. |
| `BuyerLedgerID` | A vevő főkönyvi azonosítója. |
| `OrderNumber` | A rendelés száma, amelyhez a nyugta tartozik. Később ez alapján is lekérdezheted a nyugtát. |
| `CallID` | A kérés azonosítója, amelynek hatására a szamlazz.hu elutasítja a megismételt kérést. |
| `Items` | A nyugta sorai. |
| `CreditNotes` | A nyugta kifizetései. |

A `ReceiptItem` mezői megegyeznek a [számlatételéivel](szamlak.md#a-tételek). A főkönyvi adatai egy `ReceiptItemLedger`-be kerülnek.

### Kifizetések

A `ReceiptCreditNote` azt mondja meg, hogyan fizették ki a végösszeg egy részét. A fizetési módja készpénz, hacsak mást nem adsz meg, és egy nyugtára legfeljebb öt kerülhet belőle:

```go
receipt := szamlazzhu.Receipt{
	CreditNotes: []szamlazzhu.ReceiptCreditNote{
		{Amount: numeric.FromInt(10000)},
		{
			Amount:        numeric.FromInt(2700),
			PaymentMethod: szamlazzhu.PaymentCreditCard,
			Description:   "Card",
		},
	},
}
```

Az összeg két tizedesjeggyel megy el, a nulla összeget pedig a kliens nem küldi el. A hatodik jóváírás `ErrTooManyCreditNotes` hibával buktatja el a kérést, mielőtt bármi elmenne.

### Duplikáció elkerülése

Egy kérés azután is időtúllépésre futhat, hogy a szamlazz.hu elkészítette a nyugtát. Adj a kérésnek saját `CallID` azonosítót, például az eladás azonosítóját, és a szamlazz.hu elutasítja a második kérést, amely ugyanazzal az azonosítóval érkezik:

```go
receipt := szamlazzhu.Receipt{
	Prefix: "NYGTA",
	CallID: "sale-42",
	// ...
}
```

## Nyugta sztornózása

A sztornó nyugta megnevezi a nyugtát, amelyet érvénytelenít:

```go
reversed, err := client.GenerateReverseReceipt(ctx, szamlazzhu.ReverseReceipt{
	ReceiptNumber: "NYGTA-2026-001",
	CallID:        "refund-42",
})
```

A sztornó nyugta PDF-sablonját a `PDFTemplate` nevezi meg.

## Nyugta küldése e-mailben

A `SendReceipt` hatására a szamlazz.hu e-mailben elküldi a nyugtát. Ha csak a nyugta számát adod meg, a szamlazz.hu úgy küldi el, ahogy legutóbb; a többi mező a címzettet, a válaszcímet, a tárgyat és a szöveget állítja be:

```go
_, err = client.SendReceipt(ctx, szamlazzhu.ReceiptEmail{
	ReceiptNumber: "NYGTA-2026-001",
	To:            "customer@example.com",
	ReplyTo:       "billing@example.com",
	Subject:       "Your receipt",
	Content:       "Thank you for your purchase.",
})
```

## Nyugta lekérdezése

A nyugtát a számával vagy a rendelésének számával keresheted meg:

```go
receipt, err := client.ReceiptData(ctx, szamlazzhu.Number("NYGTA-2026-001"))

receipt, err = client.ReceiptData(ctx, szamlazzhu.OrderNumber("ORDER-1"))
```

A válasz a nyugta PDF-jét is tartalmazza, ha a `SZAMLAZZHU_DOWNLOAD_PDF` be van kapcsolva.

## A válasz

Minden nyugtakérés `*ReceiptResponse`-t ad vissza:

| Mező | Mit tartalmaz |
| --- | --- |
| `Number` | A nyugta száma. |
| `ID` | A nyugta azonosítója a szamlazz.hu-n, vagy nulla, ha nem küldött. |
| `Type` | A nyugta típuskódja, például `NY` a nyugta és `SN` a sztornó nyugta. |
| `Reversed` | Sztornózták-e a nyugtát. |
| `ReversedReceiptNumber` | A nyugta, amelyet a sztornó nyugta érvénytelenít. |
| `Created` | A kiállítás dátuma, ahogy a szamlazz.hu írja. |
| `PaymentMethod`, `Currency` | A fizetési mód és a pénznem, ahogy a szamlazz.hu írja. |
| `Test` | Tesztfiók készítette-e a nyugtát. |
| `PDF` | A PDF, ha a `SZAMLAZZHU_DOWNLOAD_PDF` be van kapcsolva. |
| `StoredPDF` | A PDF útvonala a tárolólemezen, ha a kliens [eltárolta](mentett-fajlok.md). |
| `XML` | A teljes válasz, amely a tételeket, az összegeket és a kifizetéseket is tartalmazza. |

A szamlazz.hu által elutasított kérés `*AgentError` hibával áll meg. Lásd: [Válaszok és hibák](valaszok-es-hibak.md).
