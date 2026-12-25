package szamlazzhu

import (
	"strconv"

	"go.laravel.com/numeric"
)

// Waybill is the waybill szamlazz.hu prints for an invoice, for one of the
// carriers it supports:
//
//	&szamlazzhu.Waybill{
//		Destination: "Budapest",
//		Barcode:     "1234567890",
//		Carrier:     szamlazzhu.MPL{BuyerCode: "CUSTOMER-1", Weight: "2.5"},
//	}
type Waybill struct {
	// Destination is where the parcel goes.
	Destination string
	// Barcode is the barcode of the parcel.
	Barcode string
	// Comment is a comment for the carrier.
	Comment string
	// Carrier holds the carrier's own details. Every waybill needs one.
	Carrier Carrier
}

// Carrier is the details of one of the carriers szamlazz.hu supports: [MPL],
// [PPP], [Sprinter] or [Transoflex].
type Carrier interface {
	// carrier returns the carrier's name in the futarSzolgalat element.
	carrier() string
	// write writes the carrier's own element of the waybill.
	write(x *xmlWriter, waybill Waybill)
}

// write writes the fuvarlevel element: the shared details, then the carrier's
// own element.
func (w Waybill) write(x *xmlWriter) {
	x.element("fuvarlevel", func() {
		x.optional("uticel", w.Destination)
		x.text("futarSzolgalat", w.Carrier.carrier())
		x.optional("vonalkod", w.Barcode)
		x.optional("megjegyzes", w.Comment)
		w.Carrier.write(x, w)
	})
}

// MPL is the details of a waybill for MPL, the Hungarian postal service.
type MPL struct {
	// BuyerCode is the sender's MPL customer code.
	BuyerCode string
	// Weight is the weight of the parcel.
	Weight string
	// Service holds the codes of the extra services.
	Service string
	// InsuredValue is the insured value of the parcel, sent with two decimals.
	InsuredValue numeric.Decimal
}

func (MPL) carrier() string { return "MPL" }

// write writes the mpl element. It repeats the waybill's barcode, and the
// customer code, the barcode and the weight are always there, empty when unset.
func (m MPL) write(x *xmlWriter, waybill Waybill) {
	x.element("mpl", func() {
		x.text("vevokod", m.BuyerCode)
		x.text("vonalkod", waybill.Barcode)
		x.text("tomeg", m.Weight)
		x.optional("kulonszolgaltatasok", m.Service)
		if !isUnset(m.InsuredValue) {
			x.text("erteknyilvanitas", m.InsuredValue.Round(2).String())
		}
	})
}

// PPP is the details of a waybill for Pick Pack Pont.
type PPP struct {
	// BarcodePrefix is the prefix of the barcode.
	BarcodePrefix string
	// BarcodePostfix is the postfix of the barcode.
	BarcodePostfix string
}

func (PPP) carrier() string { return "PPP" }

// write writes the ppp element.
func (p PPP) write(x *xmlWriter, _ Waybill) {
	x.element("ppp", func() {
		x.optional("vonalkodPrefix", p.BarcodePrefix)
		x.optional("vonalkodPostfix", p.BarcodePostfix)
	})
}

// Sprinter is the details of a waybill for Sprinter.
type Sprinter struct {
	// ID is the identifier of the shipment.
	ID string
	// SenderID is the sender's Sprinter code.
	SenderID string
	// ShipmentZip is the routing code of the destination.
	ShipmentZip string
	// PacketNumber is the number of parcels.
	PacketNumber int
	// BarcodePostfix is the postfix of the barcode.
	BarcodePostfix string
	// ShippingTime is the delivery time.
	ShippingTime string
}

func (Sprinter) carrier() string { return "Sprinter" }

// write writes the sprinter element.
func (s Sprinter) write(x *xmlWriter, _ Waybill) {
	x.element("sprinter", func() {
		x.optional("azonosito", s.ID)
		x.optional("feladokod", s.SenderID)
		x.optional("iranykod", s.ShipmentZip)
		writePackets(x, s.PacketNumber)
		x.optional("vonalkodPostfix", s.BarcodePostfix)
		x.optional("szallitasiIdo", s.ShippingTime)
	})
}

// Transoflex is the details of a waybill for Transoflex.
type Transoflex struct {
	// ID is the identifier of the shipment.
	ID string
	// ShippingID is the sender's Transoflex shipping identifier.
	ShippingID string
	// PacketNumber is the number of parcels.
	PacketNumber int
	// CountryCode is the country code of the destination.
	CountryCode string
	// Zip is the postal code of the destination.
	Zip string
	// Service is the code of the service.
	Service string
}

func (Transoflex) carrier() string { return "Transoflex" }

// write writes the tof element.
func (t Transoflex) write(x *xmlWriter, _ Waybill) {
	x.element("tof", func() {
		x.optional("azonosito", t.ID)
		x.optional("shippingID", t.ShippingID)
		writePackets(x, t.PacketNumber)
		x.optional("countryCode", t.CountryCode)
		x.optional("zip", t.Zip)
		x.optional("service", t.Service)
	})
}

// writePackets writes the csomagszam element, unless the number is unset.
func writePackets(x *xmlWriter, number int) {
	if number != 0 {
		x.text("csomagszam", strconv.Itoa(number))
	}
}
