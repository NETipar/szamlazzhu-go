package szamlazzhu

import (
	"cmp"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

// MaxCreditNotes is the most payments szamlazz.hu takes in one request, and on
// one receipt.
const MaxCreditNotes = 5

// InvoicePayment is the payments recorded on an invoice.
type InvoicePayment struct {
	// InvoiceNumber is the number of the paid invoice.
	InvoiceNumber string
	// Replace makes the payments replace the ones szamlazz.hu already holds for
	// the invoice. Unless set, they are added to those.
	Replace bool
	// CreditNotes are the payments, [MaxCreditNotes] of them at most.
	CreditNotes []InvoiceCreditNote
}

// InvoiceCreditNote is one payment of an invoice.
type InvoiceCreditNote struct {
	// Date is the day of the payment.
	Date date.Date
	// PaymentMethod is how the amount was paid, [PaymentBankTransfer] unless
	// set.
	PaymentMethod PaymentMethod
	// Amount is the paid amount, sent with two decimals.
	Amount numeric.Decimal
	// Description describes the payment.
	Description string
}

// write writes the kifizetes element.
func (n InvoiceCreditNote) write(x *xmlWriter) {
	day := ""
	if !n.Date.IsZero() {
		day = n.Date.String()
	}

	x.element("kifizetes", func() {
		x.text("datum", day)
		x.text("jogcim", string(cmp.Or(n.PaymentMethod, PaymentBankTransfer)))
		x.money("osszeg", n.Amount)
		x.optional("leiras", n.Description)
	})
}
