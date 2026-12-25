# Receipts

The client creates a receipt, reverses it, has szamlazz.hu email it, and asks for its data.

## Creating a receipt

szamlazz.hu needs at least the prefix of the receipt number, the payment method and the currency. As with an invoice, szamlazz.hu does not calculate: send every amount of every line.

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

An amount of an item that you leave out is sent empty, which szamlazz.hu refuses. Give a zero as `numeric.FromInt(0)`.

As with an invoice, a request ends with its context, so create receipts in a job, or [detach the context from the visitor](connection.md#the-context-of-a-request).

### The fields of a receipt

| Field | What it sets |
| --- | --- |
| `Prefix` | The prefix of the receipt number. |
| `PaymentMethod` | How the receipt is paid. |
| `Currency` | The currency of the amounts. |
| `ExchangeRate`, `ExchangeBank` | The rate and the bank of a foreign currency. |
| `Comment` | A comment printed on the receipt. |
| `PDFTemplate` | The name of the PDF template. |
| `BuyerLedgerID` | The buyer's identifier in the ledger. |
| `OrderNumber` | The number of the order the receipt belongs to. You can look the receipt up by it later. |
| `CallID` | An identifier of the request, which makes szamlazz.hu refuse a repeated one. |
| `Items` | The lines of the receipt. |
| `CreditNotes` | The payments of the receipt. |

A `ReceiptItem` has the fields of an [invoice item](invoices.md#the-items). Its ledger details are a `ReceiptItemLedger`.

### Payments

A `ReceiptCreditNote` tells how a part of the total was paid. It is paid in cash unless it says otherwise, and a receipt takes up to five of them:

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

An amount is sent with two decimals, and a zero amount is not sent. A sixth credit note fails the request with `ErrTooManyCreditNotes` before anything is sent.

### Avoiding a duplicate

A request can time out after szamlazz.hu created the receipt. Give the request a `CallID` of your own, such as the identifier of the sale, and szamlazz.hu refuses a second request with the same identifier:

```go
receipt := szamlazzhu.Receipt{
	Prefix: "NYGTA",
	CallID: "sale-42",
	// ...
}
```

## Reversing a receipt

A reverse (storno) receipt names the receipt it reverses:

```go
reversed, err := client.GenerateReverseReceipt(ctx, szamlazzhu.ReverseReceipt{
	ReceiptNumber: "NYGTA-2026-001",
	CallID:        "refund-42",
})
```

`PDFTemplate` names the PDF template of the reverse receipt.

## Emailing a receipt

`SendReceipt` has szamlazz.hu email a receipt. With the receipt's number alone, szamlazz.hu sends the email as it sent it last; the other fields set the address, the reply-to address, the subject and the text:

```go
_, err = client.SendReceipt(ctx, szamlazzhu.ReceiptEmail{
	ReceiptNumber: "NYGTA-2026-001",
	To:            "customer@example.com",
	ReplyTo:       "billing@example.com",
	Subject:       "Your receipt",
	Content:       "Thank you for your purchase.",
})
```

## Asking for a receipt

Look a receipt up by its number, or by the number of its order:

```go
receipt, err := client.ReceiptData(ctx, szamlazzhu.Number("NYGTA-2026-001"))

receipt, err = client.ReceiptData(ctx, szamlazzhu.OrderNumber("ORDER-1"))
```

The answer holds the receipt's PDF when `SZAMLAZZHU_DOWNLOAD_PDF` is on.

## The answer

Every receipt request returns a `*ReceiptResponse`:

| Field | What it holds |
| --- | --- |
| `Number` | The number of the receipt. |
| `ID` | The identifier of the receipt at szamlazz.hu, or zero when it sent none. |
| `Type` | The type code of the receipt, such as `NY` for a receipt and `SN` for a reverse receipt. |
| `Reversed` | Whether the receipt has been reversed. |
| `ReversedReceiptNumber` | The receipt a reverse receipt reverses. |
| `Created` | The date of issue, as szamlazz.hu writes it. |
| `PaymentMethod`, `Currency` | The payment method and the currency, as szamlazz.hu writes them. |
| `Test` | Whether a test account created the receipt. |
| `PDF` | The PDF, when `SZAMLAZZHU_DOWNLOAD_PDF` is on. |
| `StoredPDF` | The path of the PDF on the storage disk, when the client [stored it](stored-files.md). |
| `XML` | The whole answer, which also holds the items, the totals and the payments. |

A request szamlazz.hu refuses fails with an `*AgentError`. See [Answers and errors](answers-and-errors.md).
