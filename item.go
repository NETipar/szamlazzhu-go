package szamlazzhu

import (
	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

// InvoiceItem is one line of an invoice.
//
// szamlazz.hu does not calculate: send the net price, the VAT amount and the
// gross amount along with the quantity and the unit price. An amount left unset
// is sent empty, which szamlazz.hu refuses, so a forgotten amount never becomes
// a zero on an invoice. Send a zero as numeric.FromInt(0).
type InvoiceItem struct {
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
	Ledger *InvoiceItemLedger
	// DataDeletionCode is the Számla Agent's torloKod code for the line.
	DataDeletionCode *int
}

// write writes a tetel element. The name, the quantity, the VAT rate and the
// amounts are always there, empty when unset.
func (i InvoiceItem) write(x *xmlWriter) {
	x.element("tetel", func() {
		x.text("megnevezes", i.Name)
		x.optional("azonosito", i.ID)
		x.amount("mennyiseg", i.Quantity)
		x.text("mennyisegiEgyseg", i.QuantityUnit)
		x.amount("nettoEgysegar", i.NetUnitPrice)
		x.text("afakulcs", string(i.VAT))
		x.amount("nettoErtek", i.NetPrice)
		x.amount("afaErtek", i.VATAmount)
		x.amount("bruttoErtek", i.GrossAmount)
		x.optional("megjegyzes", i.Comment)
		if i.Ledger != nil {
			i.Ledger.write(x)
		}
		x.optionalInt("torloKod", i.DataDeletionCode)
	})
}

// InvoiceItemLedger is the ledger details of an invoice line, for the
// accounting export.
type InvoiceItemLedger struct {
	// EconomicEventType is the economic event the line belongs to.
	EconomicEventType string
	// VATEconomicEventType is the economic event the line's VAT belongs to.
	VATEconomicEventType string
	// RevenueLedgerNumber is the revenue ledger account number.
	RevenueLedgerNumber string
	// VATLedgerNumber is the VAT ledger account number.
	VATLedgerNumber string
	// SettlementPeriodStart is the first day of the settlement period.
	SettlementPeriodStart date.Date
	// SettlementPeriodEnd is the last day of the settlement period.
	SettlementPeriodEnd date.Date
}

// write writes the tetelFokonyv element.
func (l InvoiceItemLedger) write(x *xmlWriter) {
	x.element("tetelFokonyv", func() {
		x.optional("gazdasagiEsem", l.EconomicEventType)
		x.optional("gazdasagiEsemAfa", l.VATEconomicEventType)
		x.optional("arbevetelFokonyviSzam", l.RevenueLedgerNumber)
		x.optional("afaFokonyviSzam", l.VATLedgerNumber)
		x.date("elszDatumTol", l.SettlementPeriodStart)
		x.date("elszDatumIg", l.SettlementPeriodEnd)
	})
}
