# Querying a taxpayer

`Taxpayer` asks the Hungarian tax authority's registry, through szamlazz.hu, about a tax number. Use it to check a buyer's tax number before you issue an invoice.

```go
func Check(ctx context.Context, taxNumber string) (bool, error) {
	taxpayer, err := szamlazzhu.From(ctx).Taxpayer(ctx, taxNumber)
	if err != nil {
		return false, err
	}

	return taxpayer.Valid, nil
}
```

The first eight characters of a tax number identify the taxpayer, so the client sends those alone: `12345678-1-42` and `12345678` ask the same question.

## The answer

`Taxpayer` returns a `*TaxpayerResponse`:

| Field | What it holds |
| --- | --- |
| `Valid` | Whether the tax number belongs to a valid taxpayer. |
| `HasData` | Whether the answer holds the taxpayer's data, such as its name and address. |
| `RequestID` | The identifier of the query at the tax authority. |
| `Timestamp` | When the tax authority answered, as it writes it. |
| `RequestVersion` | The version of the tax authority's interface. |
| `XML` | The tax authority's answer as it arrived. |

The package does not read the taxpayer's data into types of its own: `XML` is the tax authority's document. Its elements may carry namespace prefixes, so read them by their local names, as `encoding/xml` does:

```go
var data struct {
	Name string `xml:"taxpayerData>taxpayerName"`
}

taxpayer, err := client.Taxpayer(ctx, "12345678")
if err == nil && taxpayer.HasData {
	err = xml.Unmarshal(taxpayer.XML, &data)
}
```

## A refused query

A query the tax authority refuses fails with a `*TaxpayerError`. Its error code is a word, not a number:

```go
if refused, ok := errors.AsType[*szamlazzhu.TaxpayerError](err); ok {
	// Agent hiba: [INVALID_REQUEST], Hibás kérés
	slog.WarnContext(ctx, "The taxpayer query was refused.", "error", refused)
}
```
