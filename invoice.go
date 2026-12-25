package szamlazzhu

import (
	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/numeric"
)

// MaxAttachments is the most files szamlazz.hu takes with one invoice.
const MaxAttachments = 5

// InvoiceKind is what kind of document an [Invoice] is. szamlazz.hu creates all
// of them from the same request.
type InvoiceKind int

const (
	// KindInvoice is an invoice. It is the kind of an [Invoice] unless set.
	KindInvoice InvoiceKind = iota
	// KindPrepayment is a prepayment invoice.
	KindPrepayment
	// KindFinal is a final invoice, which closes a prepayment invoice. Name
	// that in [Invoice.PrepaymentInvoiceNumber].
	KindFinal
	// KindCorrective is a corrective invoice, which modifies an earlier
	// invoice. Name that in [Invoice.CorrectedInvoiceNumber].
	KindCorrective
	// KindProforma is a proforma invoice.
	KindProforma
	// KindDeliveryNote is a delivery note.
	KindDeliveryNote
)

// Invoice is an invoice, or one of the documents szamlazz.hu creates like an
// invoice, which its Kind selects:
//
//	szamlazzhu.Invoice{
//		IssueDate:       today,
//		FulfillmentDate: today,
//		PaymentDue:      today.AddDays(8),
//		PaymentMethod:   szamlazzhu.PaymentBankTransfer,
//		Currency:        szamlazzhu.CurrencyHUF,
//		Language:        szamlazzhu.LanguageHungarian,
//		Buyer:           &szamlazzhu.Buyer{Name: "Customer Kft.", ZipCode: "1234", City: "Budapest", Address: "Main Street 1."},
//		Items:           []szamlazzhu.InvoiceItem{item},
//	}
type Invoice struct {
	// Kind is what kind of document this is, an invoice unless set.
	Kind InvoiceKind

	// IssueDate is the date of issue.
	IssueDate date.Date
	// FulfillmentDate is the date of fulfillment.
	FulfillmentDate date.Date
	// PaymentDue is the date the payment is due.
	PaymentDue date.Date
	// PaymentMethod is how the document is paid.
	PaymentMethod PaymentMethod
	// Currency is the currency of the amounts.
	Currency Currency
	// Language is the language the document is issued in.
	Language Language
	// Comment is printed on the document.
	Comment string
	// ExchangeBank is the bank whose exchange rate the document uses.
	ExchangeBank string
	// ExchangeRate is the exchange rate of the currency.
	ExchangeRate numeric.Decimal
	// OrderNumber is the number of the order the document belongs to.
	OrderNumber string
	// ProformaNumber is the number of the proforma invoice the document
	// follows.
	ProformaNumber string
	// PrepaymentInvoiceNumber is the number of the prepayment invoice a final
	// invoice closes.
	PrepaymentInvoiceNumber string
	// CorrectedInvoiceNumber is the number of the invoice a corrective invoice
	// modifies.
	CorrectedInvoiceNumber string
	// ExtraLogo is the file name of an extra logo, uploaded to the szamlazz.hu
	// account.
	ExtraLogo string
	// Prefix is the prefix of the document number.
	Prefix string
	// CorrectionToPay corrects the amount to pay. Zero is not sent.
	CorrectionToPay numeric.Decimal
	// Paid tells that the document is already paid.
	Paid bool
	// EUVAT tells that the buyer is an EU taxpayer outside Hungary.
	EUVAT bool
	// Template is the layout of the invoice image.
	Template InvoiceTemplate
	// PreviewPDF has szamlazz.hu render a preview PDF only, without issuing the
	// document.
	PreviewPDF bool
	// SimpleItems shows simplified items on the invoice image. Delivery notes
	// and corrective invoices cannot have them.
	SimpleItems bool

	// Seller holds the seller's details that the document overrides.
	Seller *Seller
	// Buyer is whom the document is issued to.
	Buyer *Buyer
	// Waybill is the waybill to print for the document.
	Waybill *Waybill
	// Items are the lines of the document.
	Items []InvoiceItem

	// Attachments are sent to the buyer along with the invoice notification
	// email, [MaxAttachments] of them at most. A file on disk is read when the
	// request is sent.
	Attachments []httpclient.Attachment
}

// check reports what szamlazz.hu would refuse and the SDK stops before sending.
func (i Invoice) check() error {
	switch {
	case len(i.Attachments) > MaxAttachments:
		return ErrTooManyAttachments
	case i.SimpleItems && (i.Kind == KindDeliveryNote || i.Kind == KindCorrective):
		return ErrSimpleItemsNotAllowed
	case i.Waybill != nil && i.Waybill.Carrier == nil:
		return ErrCarrierMissing
	}

	return nil
}

// write writes the fejlec, elado, vevo, fuvarlevel and tetelek elements, in the
// order the agent XSD fixes.
func (i Invoice) write(x *xmlWriter) {
	x.element("fejlec", func() { i.writeHeader(x) })

	// The agent XSD requires the elado element, even when the document
	// overrides nothing of the seller.
	seller := Seller{}
	if i.Seller != nil {
		seller = *i.Seller
	}
	seller.write(x)

	if i.Buyer != nil {
		i.Buyer.write(x)
	}
	if i.Waybill != nil {
		i.Waybill.write(x)
	}
	if len(i.Items) > 0 {
		x.element("tetelek", func() {
			for _, item := range i.Items {
				item.write(x)
			}
		})
	}
}

func (i Invoice) writeHeader(x *xmlWriter) {
	x.date("keltDatum", i.IssueDate)
	x.date("teljesitesDatum", i.FulfillmentDate)
	x.date("fizetesiHataridoDatum", i.PaymentDue)
	x.optional("fizmod", string(i.PaymentMethod))
	x.optional("penznem", string(i.Currency))
	x.optional("szamlaNyelve", string(i.Language))
	x.optional("megjegyzes", i.Comment)
	x.optional("arfolyamBank", i.ExchangeBank)
	x.optional("arfolyam", plain(i.ExchangeRate))
	x.optional("rendelesSzam", i.OrderNumber)
	x.optional("dijbekeroSzamlaszam", i.ProformaNumber)
	x.flag("elolegszamla", i.Kind == KindPrepayment)
	x.flag("vegszamla", i.Kind == KindFinal)
	x.optional("elolegSzamlaszam", i.PrepaymentInvoiceNumber)
	x.flag("helyesbitoszamla", i.Kind == KindCorrective)
	x.optional("helyesbitettSzamlaszam", i.CorrectedInvoiceNumber)
	x.flag("dijbekero", i.Kind == KindProforma)
	x.flag("szallitolevel", i.Kind == KindDeliveryNote)
	x.optional("logoExtra", i.ExtraLogo)
	x.optional("szamlaszamElotag", i.Prefix)
	if !i.CorrectionToPay.IsZero() {
		x.amount("fizetendoKorrekcio", i.CorrectionToPay)
	}
	x.flag("fizetve", i.Paid)
	x.boolean("eusAfa", i.EUVAT)
	x.optional("szamlaSablon", string(i.Template))
	x.flag("elonezetpdf", i.PreviewPDF)
	x.flag("simpleItems", i.SimpleItems)
}

// ReverseInvoice is the reverse (storno) invoice of an invoice.
type ReverseInvoice struct {
	// InvoiceNumber is the number of the invoice to reverse.
	InvoiceNumber string
	// IssueDate is the date of issue.
	IssueDate date.Date
	// FulfillmentDate is the date of fulfillment.
	FulfillmentDate date.Date
	// Comment is printed on the document.
	Comment string
	// Template is the layout of the invoice image.
	Template InvoiceTemplate
}

// write writes the fejlec element, in the order the reverse invoice XSD fixes.
func (i ReverseInvoice) write(x *xmlWriter) {
	x.element("fejlec", func() {
		x.text("szamlaszam", i.InvoiceNumber)
		x.date("keltDatum", i.IssueDate)
		x.date("teljesitesDatum", i.FulfillmentDate)
		x.optional("megjegyzes", i.Comment)
		x.text("tipus", "SS")
		x.optional("szamlaSablon", string(i.Template))
	})
}
