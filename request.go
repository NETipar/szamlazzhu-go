package szamlazzhu

import (
	"strconv"

	"go.laravel.com/httpclient"
)

// request is a request document, and the form field the Számla Agent reads it
// from.
type request struct {
	field       string
	xml         []byte
	attachments []httpclient.Attachment
}

// newRequest builds the document of schema, whose XSD szamlazz.hu publishes
// under directory.
func newRequest(field, schema, directory string, children func(x *xmlWriter)) (request, error) {
	xml, err := document(schema, directory, children)

	return request{field: field, xml: xml}, err
}

// invoiceRequest is the xmlszamla document, which creates an invoice of any
// kind.
func (c Config) invoiceRequest(invoice Invoice) (request, error) {
	if err := invoice.check(); err != nil {
		return request{}, err
	}

	req, err := newRequest("action-xmlagentxmlfile", "xmlszamla", "agent", func(x *xmlWriter) {
		x.element("beallitasok", func() {
			c.writeDocumentSettings(x)
			// The agent XSD requires valaszVerzio before aggregator when it
			// creates an invoice.
			x.text("valaszVerzio", c.responseVersion())
			x.text("aggregator", c.Aggregator)
		})
		invoice.write(x)
	})
	req.attachments = invoice.Attachments

	return req, err
}

// reverseInvoiceRequest is the xmlszamlast document, which creates the reverse
// invoice of an invoice.
func (c Config) reverseInvoiceRequest(invoice ReverseInvoice) (request, error) {
	return newRequest("action-szamla_agent_st", "xmlszamlast", "agentst", func(x *xmlWriter) {
		x.element("beallitasok", func() {
			c.writeDocumentSettings(x)
			// The agentst XSD requires them the other way around.
			x.text("aggregator", c.Aggregator)
			x.text("valaszVerzio", c.responseVersion())
		})
		invoice.write(x)
	})
}

// paymentRequest is the xmlszamlakifiz document, which records payments on an
// invoice. Its answer is always a text response.
func (c Config) paymentRequest(payment InvoicePayment) (request, error) {
	if len(payment.CreditNotes) > MaxCreditNotes {
		return request{}, ErrTooManyCreditNotes
	}

	return newRequest("action-szamla_agent_kifiz", "xmlszamlakifiz", "agentkifiz", func(x *xmlWriter) {
		x.element("beallitasok", func() {
			x.text("szamlaagentkulcs", c.APIKey)
			x.text("szamlaszam", payment.InvoiceNumber)
			x.boolean("additiv", !payment.Replace)
			x.text("aggregator", c.Aggregator)
			x.text("valaszVerzio", "1")
		})
		for _, note := range payment.CreditNotes {
			note.write(x)
		}
	})
}

// proformaDeletionRequest is the xmlszamladbkdel document, which deletes a
// proforma invoice.
func (c Config) proformaDeletionRequest(proforma ProformaLookup) (request, error) {
	return newRequest("action-szamla_agent_dijbekero_torlese", "xmlszamladbkdel", "dijbekerodel", func(x *xmlWriter) {
		x.element("beallitasok", func() { x.text("szamlaagentkulcs", c.APIKey) })
		x.element("fejlec", func() { proforma.proforma(x) })
	})
}

// invoiceDataRequest is the xmlszamlaxml document, which asks for the data of
// an invoice, with its PDF when withPDF is set.
func (c Config) invoiceDataRequest(invoice InvoiceLookup, withPDF bool) (request, error) {
	number, orderNumber, externalID, err := invoice.invoice()
	if err != nil {
		return request{}, err
	}

	return newRequest("action-szamla_agent_xml", "xmlszamlaxml", "agentxml", func(x *xmlWriter) {
		x.text("szamlaagentkulcs", c.APIKey)
		x.text("szamlaszam", number)
		x.text("rendelesSzam", orderNumber)
		x.boolean("pdf", withPDF)
		x.optional("szamlaKulsoAzon", externalID)
	})
}

// invoicePDFRequest is the xmlszamlapdf document, which asks for the PDF of an
// invoice.
func (c Config) invoicePDFRequest(invoice InvoiceLookup) (request, error) {
	number, orderNumber, externalID, err := invoice.invoice()
	if err != nil {
		return request{}, err
	}

	return newRequest("action-szamla_agent_pdf", "xmlszamlapdf", "agentpdf", func(x *xmlWriter) {
		x.text("szamlaagentkulcs", c.APIKey)
		x.text("szamlaszam", number)
		x.text("rendelesSzam", orderNumber)
		x.text("valaszVerzio", c.responseVersion())
		x.optional("szamlaKulsoAzon", externalID)
	})
}

// receiptRequest is the xmlnyugtacreate document, which creates a receipt.
func (c Config) receiptRequest(receipt Receipt) (request, error) {
	if len(receipt.CreditNotes) > MaxCreditNotes {
		return request{}, ErrTooManyCreditNotes
	}

	return newRequest("action-szamla_agent_nyugta_create", "xmlnyugtacreate", "nyugtacreate", func(x *xmlWriter) {
		c.writeReceiptSettings(x)
		receipt.write(x)
	})
}

// reverseReceiptRequest is the xmlnyugtast document, which creates the reverse
// receipt of a receipt.
func (c Config) reverseReceiptRequest(receipt ReverseReceipt) (request, error) {
	return newRequest("action-szamla_agent_nyugta_storno", "xmlnyugtast", "nyugtast", func(x *xmlWriter) {
		c.writeReceiptSettings(x)
		receipt.write(x)
	})
}

// receiptEmailRequest is the xmlnyugtasend document, which emails a receipt.
func (c Config) receiptEmailRequest(email ReceiptEmail) (request, error) {
	return newRequest("action-szamla_agent_nyugta_send", "xmlnyugtasend", "nyugtasend", func(x *xmlWriter) {
		x.element("beallitasok", func() { x.text("szamlaagentkulcs", c.APIKey) })
		email.write(x)
	})
}

// receiptDataRequest is the xmlnyugtaget document, which asks for the data of a
// receipt.
func (c Config) receiptDataRequest(receipt ReceiptLookup) (request, error) {
	return newRequest("action-szamla_agent_nyugta_get", "xmlnyugtaget", "nyugtaget", func(x *xmlWriter) {
		c.writeReceiptSettings(x)
		x.element("fejlec", func() { receipt.receipt(x) })
	})
}

// taxpayerRequest is the xmltaxpayer document, which asks for the data of a
// taxpayer. The Számla Agent takes the first eight characters of the tax
// number, the taxpayer's identifier.
func (c Config) taxpayerRequest(taxNumber string) (request, error) {
	id := []rune(taxNumber)
	id = id[:min(len(id), 8)]

	return newRequest("action-szamla_agent_taxpayer", "xmltaxpayer", "taxpayer", func(x *xmlWriter) {
		x.element("beallitasok", func() { x.text("szamlaagentkulcs", c.APIKey) })
		x.text("torzsszam", string(id))
	})
}

// writeDocumentSettings writes the settings a request that creates an invoice
// starts with.
func (c Config) writeDocumentSettings(x *xmlWriter) {
	x.text("szamlaagentkulcs", c.APIKey)
	x.boolean("eszamla", true)
	x.boolean("szamlaLetoltes", c.DownloadPDF)
	x.text("szamlaLetoltesPld", "1")
}

// writeReceiptSettings writes the settings of a request that creates or returns
// a receipt.
func (c Config) writeReceiptSettings(x *xmlWriter) {
	x.element("beallitasok", func() {
		x.text("szamlaagentkulcs", c.APIKey)
		x.boolean("pdfLetoltes", c.DownloadPDF)
	})
}

// responseVersion returns the valaszVerzio code of the settings.
func (c Config) responseVersion() string {
	return strconv.Itoa(int(c.ResponseType))
}
