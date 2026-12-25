package szamlazzhu

import "strings"

// Number identifies a document by its number, such as
// Number("E-TESZT-2026-001"), in a query for an invoice or a receipt, and in
// the deletion of a proforma invoice.
type Number string

// OrderNumber identifies a document by the number of the order it was issued
// for, wherever a [Number] does.
type OrderNumber string

// ExternalID identifies an invoice by the identifier it was given by the system
// that asked for it.
type ExternalID string

// InvoiceLookup is what identifies an invoice in a query: a [Number], an
// [OrderNumber] or an [ExternalID].
type InvoiceLookup interface {
	// invoice returns the szamlaszam, rendelesSzam and szamlaKulsoAzon values
	// of the query.
	invoice() (number, orderNumber, externalID string, err error)
}

// ProformaLookup is what identifies a proforma invoice to delete: a [Number] or
// an [OrderNumber].
type ProformaLookup interface {
	// proforma writes the element that identifies the proforma invoice.
	proforma(x *xmlWriter)
}

// ReceiptLookup is what identifies a receipt in a query: a [Number] or an
// [OrderNumber].
type ReceiptLookup interface {
	// receipt writes the element that identifies the receipt.
	receipt(x *xmlWriter)
}

func (n Number) invoice() (number, orderNumber, externalID string, err error) {
	return string(n), "", "", nil
}

func (n Number) proforma(x *xmlWriter) { x.text("szamlaszam", string(n)) }
func (n Number) receipt(x *xmlWriter)  { x.text("nyugtaszam", string(n)) }

func (n OrderNumber) invoice() (number, orderNumber, externalID string, err error) {
	return "", string(n), "", nil
}

// The two documents spell the element differently.
func (n OrderNumber) proforma(x *xmlWriter) { x.text("rendelesszam", string(n)) }
func (n OrderNumber) receipt(x *xmlWriter)  { x.text("rendelesSzam", string(n)) }

func (id ExternalID) invoice() (number, orderNumber, externalID string, err error) {
	if strings.TrimSpace(string(id)) == "" {
		return "", "", "", ErrExternalIDEmpty
	}

	return "", "", string(id), nil
}
