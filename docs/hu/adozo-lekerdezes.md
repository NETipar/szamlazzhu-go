# Adózó lekérdezése

A `Taxpayer` a szamlazz.hu-n keresztül a NAV nyilvántartásától kérdez meg egy adószámot. Így a számla kiállítása előtt ellenőrizheted a vevő adószámát.

```go
func Check(ctx context.Context, taxNumber string) (bool, error) {
	taxpayer, err := szamlazzhu.From(ctx).Taxpayer(ctx, taxNumber)
	if err != nil {
		return false, err
	}

	return taxpayer.Valid, nil
}
```

Az adózót az adószám első nyolc karaktere azonosítja, ezért a kliens csak ezeket küldi el: a `12345678-1-42` és a `12345678` ugyanazt kérdezi.

## A válasz

A `Taxpayer` egy `*TaxpayerResponse`-t ad vissza:

| Mező | Mit tartalmaz |
| --- | --- |
| `Valid` | Érvényes adózóhoz tartozik-e az adószám. |
| `HasData` | Tartalmazza-e a válasz az adózó adatait, például a nevét és a címét. |
| `RequestID` | A lekérdezés azonosítója a NAV-nál. |
| `Timestamp` | Mikor válaszolt a NAV, ahogy ő írja. |
| `RequestVersion` | A NAV interfészének verziója. |
| `XML` | A NAV válasza úgy, ahogy megérkezett. |

A csomag az adózó adatait nem olvassa be saját típusokba: az `XML` a NAV dokumentuma. Az elemei névtérelőtagot viselhetnek, ezért a helyi nevük alapján olvasd őket, ahogy az `encoding/xml` is teszi:

```go
var data struct {
	Name string `xml:"taxpayerData>taxpayerName"`
}

taxpayer, err := client.Taxpayer(ctx, "12345678")
if err == nil && taxpayer.HasData {
	err = xml.Unmarshal(taxpayer.XML, &data)
}
```

## Elutasított lekérdezés

A NAV által elutasított lekérdezés `*TaxpayerError` hibával áll meg. A hibakódja szó, nem szám:

```go
if refused, ok := errors.AsType[*szamlazzhu.TaxpayerError](err); ok {
	// Agent hiba: [INVALID_REQUEST], Hibás kérés
	slog.WarnContext(ctx, "The taxpayer query was refused.", "error", refused)
}
```
