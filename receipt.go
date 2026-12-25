package szamlazzhu

import (
	"cmp"

	"go.laravel.com/numeric"
)

// Receipt is a receipt. szamlazz.hu needs at least the prefix, the payment
// method and the currency.
type Receipt struct {
	// CallID identifies this request, which makes szamlazz.hu refuse a repeated
	// one.
	CallID string
	// Prefix is the prefix of the receipt number.
	Prefix string
	// PaymentMethod is how the receipt is paid.
	PaymentMethod PaymentMethod
	// Currency is the currency of the amounts.
	Currency Currency
	// ExchangeRate is the exchange rate of the currency.
	ExchangeRate numeric.Decimal
	// ExchangeBank is the bank whose exchange rate the receipt uses.
	ExchangeBank string
	// Comment is printed on the receipt.
	Comment string
	// PDFTemplate is the name of the PDF template.
	PDFTemplate string
	// BuyerLedgerID is the buyer's identifier in the ledger.
	BuyerLedgerID string
	// OrderNumber is the number of the order the receipt belongs to.
	OrderNumber string
	// Items are the lines of the receipt.
	Items []ReceiptItem
	// CreditNotes are the payments of the receipt, [MaxCreditNotes] of them at
	// most.
	CreditNotes []ReceiptCreditNote
}

// write writes the fejlec, tetelek and kifizetesek elements, in the order the
// receipt XSD fixes.
func (r Receipt) write(x *xmlWriter) {
	x.element("fejlec", func() {
		x.optional("hivasAzonosito", r.CallID)
		x.optional("elotag", r.Prefix)
		x.optional("fizmod", string(r.PaymentMethod))
		x.optional("penznem", string(r.Currency))
		x.optional("devizaarf", plain(r.ExchangeRate))
		x.optional("devizabank", r.ExchangeBank)
		x.optional("megjegyzes", r.Comment)
		x.optional("pdfSablon", r.PDFTemplate)
		x.optional("fokonyvVevo", r.BuyerLedgerID)
		x.optional("rendelesSzam", r.OrderNumber)
	})
	if len(r.Items) > 0 {
		x.element("tetelek", func() {
			for _, item := range r.Items {
				item.write(x)
			}
		})
	}
	if len(r.CreditNotes) > 0 {
		x.element("kifizetesek", func() {
			for _, note := range r.CreditNotes {
				note.write(x)
			}
		})
	}
}

// ReceiptItem is one line of a receipt.
//
// szamlazz.hu does not calculate: send the net price, the VAT amount and the
// gross amount along with the quantity and the unit price. As on an
// [InvoiceItem], an amount left unset is sent empty, which szamlazz.hu refuses.
type ReceiptItem struct {
	// Name is the name of the product or service.
	Name string
	// ID is the item's identifier in the seller's records.
	ID string
	// Quantity is how many units the line has.
	Quantity numeric.Decimal
	// QuantityUnit is the unit the quantity is measured in.
	QuantityUnit string
	// NetUnitPrice is the net price of one unit.
	NetUnitPrice numeric.Decimal
	// VAT is the VAT rate.
	VAT VATRate
	// NetPrice is the net price of the line.
	NetPrice numeric.Decimal
	// VATAmount is the VAT amount of the line.
	VATAmount numeric.Decimal
	// GrossAmount is the gross amount of the line.
	GrossAmount numeric.Decimal
	// Comment is printed under the line.
	Comment string
	// Ledger holds the line's ledger details.
	Ledger *ReceiptItemLedger
	// DataDeletionCode is the Számla Agent's torloKod code for the line.
	DataDeletionCode *int
}

// write writes a tetel element. The name, the quantity, the VAT rate and the
// amounts are always there, empty when unset.
func (i ReceiptItem) write(x *xmlWriter) {
	x.element("tetel", func() {
		x.text("megnevezes", i.Name)
		x.optional("azonosito", i.ID)
		x.amount("mennyiseg", i.Quantity)
		x.text("mennyisegiEgyseg", i.QuantityUnit)
		x.amount("nettoEgysegar", i.NetUnitPrice)
		x.text("afakulcs", string(i.VAT))
		x.amount("netto", i.NetPrice)
		x.amount("afa", i.VATAmount)
		x.amount("brutto", i.GrossAmount)
		x.optional("megjegyzes", i.Comment)
		if i.Ledger != nil {
			i.Ledger.write(x)
		}
		x.optionalInt("torloKod", i.DataDeletionCode)
	})
}

// ReceiptItemLedger is the ledger details of a receipt line, for the accounting
// export.
type ReceiptItemLedger struct {
	// RevenueLedgerNumber is the revenue ledger account number.
	RevenueLedgerNumber string
	// VATLedgerNumber is the VAT ledger account number.
	VATLedgerNumber string
}

// write writes the fokonyv element.
func (l ReceiptItemLedger) write(x *xmlWriter) {
	x.element("fokonyv", func() {
		x.optional("arbevetel", l.RevenueLedgerNumber)
		x.optional("afa", l.VATLedgerNumber)
	})
}

// ReceiptCreditNote is one payment of a receipt.
type ReceiptCreditNote struct {
	// PaymentMethod is how the amount was paid, [PaymentCash] unless set.
	PaymentMethod PaymentMethod
	// Amount is the paid amount, sent with two decimals.
	Amount numeric.Decimal
	// Description describes the payment.
	Description string
}

// write writes the kifizetes element.
func (n ReceiptCreditNote) write(x *xmlWriter) {
	x.element("kifizetes", func() {
		x.text("fizetoeszkoz", string(cmp.Or(n.PaymentMethod, PaymentCash)))
		x.money("osszeg", n.Amount)
		x.optional("leiras", n.Description)
	})
}

// ReverseReceipt is the reverse (storno) receipt of a receipt.
type ReverseReceipt struct {
	// ReceiptNumber is the number of the receipt to reverse.
	ReceiptNumber string
	// PDFTemplate is the name of the PDF template.
	PDFTemplate string
	// CallID identifies this request, which makes szamlazz.hu refuse a repeated
	// one.
	CallID string
}

// write writes the fejlec element.
func (r ReverseReceipt) write(x *xmlWriter) {
	x.element("fejlec", func() {
		x.text("nyugtaszam", r.ReceiptNumber)
		x.optional("pdfSablon", r.PDFTemplate)
		x.optional("hivasAzonosito", r.CallID)
	})
}

// ReceiptEmail is the email szamlazz.hu sends a receipt in. With the receipt's
// number alone, szamlazz.hu sends the receipt as it sent it last.
type ReceiptEmail struct {
	// ReceiptNumber is the number of the receipt to send.
	ReceiptNumber string
	// To is the address the email goes to.
	To string
	// ReplyTo is the reply-to address of the email.
	ReplyTo string
	// Subject is the subject of the email.
	Subject string
	// Content is the text of the email.
	Content string
}

// write writes the fejlec element, and the emailKuldes element when the email
// has a detail of its own.
func (e ReceiptEmail) write(x *xmlWriter) {
	x.element("fejlec", func() { x.text("nyugtaszam", e.ReceiptNumber) })
	if e == (ReceiptEmail{ReceiptNumber: e.ReceiptNumber}) {
		return
	}
	x.element("emailKuldes", func() {
		x.optional("email", e.To)
		x.optional("emailReplyto", e.ReplyTo)
		x.optional("emailTargy", e.Subject)
		x.optional("emailSzoveg", e.Content)
	})
}
