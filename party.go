package szamlazzhu

import "go.laravel.com/date"

// Seller is the seller's details that a document overrides: the bank account
// and the notification email. The seller itself is the szamlazz.hu account the
// API key belongs to.
type Seller struct {
	// BankName is the name of the seller's bank.
	BankName string
	// BankAccountNumber is the seller's bank account number.
	BankAccountNumber string
	// EmailReplyTo is the reply-to address of the notification email.
	EmailReplyTo string
	// EmailSubject is the subject of the notification email.
	EmailSubject string
	// EmailContent is the text of the notification email.
	EmailContent string
	// SignatoryName is the name of the person who signs the document for the
	// seller.
	SignatoryName string
}

// write writes the elado element.
func (s Seller) write(x *xmlWriter) {
	x.element("elado", func() {
		x.optional("bank", s.BankName)
		x.optional("bankszamlaszam", s.BankAccountNumber)
		x.optional("emailReplyto", s.EmailReplyTo)
		x.optional("emailTargy", s.EmailSubject)
		x.optional("emailSzoveg", s.EmailContent)
		x.optional("alairoNeve", s.SignatoryName)
	})
}

// Buyer is whom a document is issued to. szamlazz.hu needs at least the name
// and the address.
type Buyer struct {
	// Name is the buyer's name.
	Name string
	// Country is the country of the buyer's address.
	Country string
	// ZipCode is the postal code of the buyer's address.
	ZipCode string
	// City is the city of the buyer's address.
	City string
	// Address is the street address of the buyer.
	Address string
	// Email is the buyer's email address.
	Email string
	// SendEmail tells whether szamlazz.hu emails the document to the buyer,
	// such as new(false). Left nil, szamlazz.hu decides.
	SendEmail *bool
	// TaxPayer is the Számla Agent's adoalany code, such as new(1), which
	// tells what kind of taxpayer the buyer is.
	TaxPayer *int
	// TaxNumber is the buyer's tax number.
	TaxNumber string
	// GroupID is the buyer's group identification number.
	GroupID string
	// TaxNumberEU is the buyer's EU tax number.
	TaxNumberEU string
	// PostalName is the name on the postal address.
	PostalName string
	// PostalCountry is the country of the postal address.
	PostalCountry string
	// PostalZipCode is the postal code of the postal address.
	PostalZipCode string
	// PostalCity is the city of the postal address.
	PostalCity string
	// PostalAddress is the street of the postal address.
	PostalAddress string
	// Ledger holds the buyer's ledger details.
	Ledger *BuyerLedger
	// ID is the buyer's identifier in the seller's records.
	ID string
	// SignatoryName is the name of the person who signs the document for the
	// buyer.
	SignatoryName string
	// PhoneNumber is the buyer's phone number.
	PhoneNumber string
	// Comment is a comment about the buyer.
	Comment string
}

// write writes the vevo element. The name and the address parts are always
// there, empty when unset.
func (b Buyer) write(x *xmlWriter) {
	x.element("vevo", func() {
		x.text("nev", b.Name)
		x.text("orszag", b.Country)
		x.text("irsz", b.ZipCode)
		x.text("telepules", b.City)
		x.text("cim", b.Address)
		x.optional("email", b.Email)
		x.optionalBoolean("sendEmail", b.SendEmail)
		x.optionalInt("adoalany", b.TaxPayer)
		x.optional("adoszam", b.TaxNumber)
		x.optional("csoportazonosito", b.GroupID)
		x.optional("adoszamEU", b.TaxNumberEU)
		x.optional("postazasiNev", b.PostalName)
		x.optional("postazasiOrszag", b.PostalCountry)
		x.optional("postazasiIrsz", b.PostalZipCode)
		x.optional("postazasiTelepules", b.PostalCity)
		x.optional("postazasiCim", b.PostalAddress)
		if b.Ledger != nil {
			b.Ledger.write(x)
		}
		x.optional("azonosito", b.ID)
		x.optional("alairoNeve", b.SignatoryName)
		x.optional("telefonszam", b.PhoneNumber)
		x.optional("megjegyzes", b.Comment)
	})
}

// BuyerLedger is the ledger details of a buyer, for the accounting export.
type BuyerLedger struct {
	// BookingDate is the booking date.
	BookingDate date.Date
	// BuyerID is the buyer's identifier in the ledger.
	BuyerID string
	// LedgerNumber is the buyer's ledger account number.
	LedgerNumber string
	// ContinuedFulfillment tells whether the document belongs to a continued
	// fulfillment, such as new(true).
	ContinuedFulfillment *bool
	// SettlementPeriodStart is the first day of the settlement period.
	SettlementPeriodStart date.Date
	// SettlementPeriodEnd is the last day of the settlement period.
	SettlementPeriodEnd date.Date
}

// write writes the vevoFokonyv element.
func (l BuyerLedger) write(x *xmlWriter) {
	x.element("vevoFokonyv", func() {
		x.date("konyvelesDatum", l.BookingDate)
		x.optional("vevoAzonosito", l.BuyerID)
		x.optional("vevoFokonyviSzam", l.LedgerNumber)
		x.optionalBoolean("folyamatosTelj", l.ContinuedFulfillment)
		x.date("elszDatumTol", l.SettlementPeriodStart)
		x.date("elszDatumIg", l.SettlementPeriodEnd)
	})
}
