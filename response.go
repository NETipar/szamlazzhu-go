package szamlazzhu

import (
	"bytes"
	"encoding/base64"
	"strconv"
	"strings"

	"go.laravel.com/httpclient"
	"go.laravel.com/numeric"
)

const (
	// notificationFailed is the Számla Agent's error code for an invoice it
	// created but could not email to the buyer.
	notificationFailed = 56
	// refusedWithoutReason is the message of a refusal that gives none.
	refusedWithoutReason = "A Számla Agent elutasította a kérést"
)

// InvoiceResponse is a document szamlazz.hu created: its number, its totals and
// its PDF.
type InvoiceResponse struct {
	// Number is the number of the document. It is empty for a preview.
	Number string
	// ID is the identifier of the document at szamlazz.hu, or zero when it sent
	// none.
	ID int64
	// BuyerAccountURL is where the buyer reaches the document in their
	// szamlazz.hu account.
	BuyerAccountURL string
	// NetTotal is the net total of the document, or nil when szamlazz.hu sent
	// none.
	NetTotal *numeric.Decimal
	// GrossTotal is the gross total of the document, or nil when szamlazz.hu
	// sent none.
	GrossTotal *numeric.Decimal
	// Receivables is the amount the buyer still owes, or nil when szamlazz.hu
	// sent none.
	Receivables *numeric.Decimal
	// PDF is the PDF of the document, when [Config.DownloadPDF] asks for it.
	PDF []byte
	// StoredPDF is the path of the PDF on the storage disk, or empty when the
	// client did not store it.
	StoredPDF string
	// NotificationFailed tells that szamlazz.hu created the document but could
	// not email it to the buyer.
	NotificationFailed bool
}

// InvoiceData is the data of an invoice, as szamlazz.hu describes it.
type InvoiceData struct {
	// Number is the number of the invoice.
	Number string
	// XML is the document that holds the invoice's data.
	XML []byte
	// PDF is the PDF of the invoice, when the query asked for it.
	PDF []byte
	// StoredPDF is the path of the PDF on the storage disk, or empty when the
	// client did not store it.
	StoredPDF string
}

// ReceiptResponse is a receipt, as szamlazz.hu describes it in its answer.
type ReceiptResponse struct {
	// Number is the number of the receipt.
	Number string
	// ID is the identifier of the receipt at szamlazz.hu, or zero when it sent
	// none.
	ID int64
	// Type is the type code of the receipt, such as NY for a receipt and SN for
	// a reverse receipt.
	Type string
	// Reversed tells that the receipt has been reversed.
	Reversed bool
	// ReversedReceiptNumber is the number of the receipt that a reverse receipt
	// reverses.
	ReversedReceiptNumber string
	// Created is the date of issue, as szamlazz.hu writes it.
	Created string
	// PaymentMethod is the payment method, as szamlazz.hu writes it.
	PaymentMethod PaymentMethod
	// Currency is the currency, as szamlazz.hu writes it.
	Currency Currency
	// Test tells that a test account created the receipt.
	Test bool
	// PDF is the PDF of the receipt, when [Config.DownloadPDF] asks for it.
	PDF []byte
	// StoredPDF is the path of the PDF on the storage disk, or empty when the
	// client did not store it.
	StoredPDF string
	// XML is the document of the answer, which also holds the receipt's items,
	// totals and payments.
	XML []byte
}

// TaxpayerResponse is what the tax authority's registry holds about a taxpayer.
type TaxpayerResponse struct {
	// Valid tells whether the tax number belongs to a valid taxpayer.
	Valid bool
	// HasData tells whether the answer holds the taxpayer's data, such as its
	// name and address.
	HasData bool
	// RequestID is the identifier of the query at the tax authority.
	RequestID string
	// Timestamp is when the tax authority answered, as it writes it.
	Timestamp string
	// RequestVersion is the version of the tax authority's interface.
	RequestVersion string
	// XML is the document of the answer, which holds the taxpayer's data.
	XML []byte
}

// readInvoice reads the answer to an invoice request. The details come from the
// szlahu_* response headers in both response types, and only the place of the
// PDF differs. A refusal may come in an XML body alone, whatever the response
// type.
func readInvoice(res *httpclient.Response, responseType ResponseType, downloadPDF bool) (*InvoiceResponse, error) {
	if err := checkAnswered(res); err != nil {
		return nil, err
	}

	var answer xmlAnswer
	var pdf []byte
	if responseType == ResponseXML {
		var err error
		if answer, err = readXMLUnlessRefused(res); err != nil {
			return nil, err
		}
		if !fromAgent(res) && !answer.fromAgent {
			return nil, ErrInvalidResponse
		}
		pdf = answer.pdf
	} else {
		// The body of a text response is the PDF, or a line of text. A query
		// that fails is answered with an XML document all the same.
		if isPDF(res) {
			pdf = res.Body
		} else if read, err := readXML(res.Body); err == nil {
			answer = read
		}
		if !fromAgent(res) && answer.refusal == nil {
			return nil, ErrInvalidResponse
		}
	}

	number := header(res, "szlahu_szamlaszam")
	if number == "" {
		number = answer.number
	}
	refusal := refusalOf(res, answer)
	failedNotification := refusal != nil && refusal.Code == notificationFailed && number != ""
	if refusal != nil && !failedNotification {
		return nil, refusal
	}

	id, _ := strconv.ParseInt(strings.TrimSpace(header(res, "szlahu_id")), 10, 64)
	invoice := &InvoiceResponse{
		Number:             number,
		ID:                 id,
		BuyerAccountURL:    percentDecode(header(res, "szlahu_vevoifiokurl"), false),
		NetTotal:           total(res, "szlahu_nettovegosszeg"),
		GrossTotal:         total(res, "szlahu_bruttovegosszeg"),
		Receivables:        total(res, "szlahu_kintlevoseg"),
		NotificationFailed: failedNotification,
	}
	if downloadPDF {
		invoice.PDF = pdf
	}

	return invoice, nil
}

// readInvoiceData reads the answer to an invoice data query, which is always an
// XML response: the data of the invoice, or a document that tells why the query
// failed.
func readInvoiceData(res *httpclient.Response, withPDF bool) (*InvoiceData, error) {
	if err := checkAnswered(res); err != nil {
		return nil, err
	}
	answer, err := readXMLUnlessRefused(res)
	if err != nil {
		return nil, err
	}
	if !fromAgent(res) && !answer.fromAgent {
		return nil, ErrInvalidResponse
	}
	if refusal := refusalOf(res, answer); refusal != nil {
		return nil, refusal
	}

	data := &InvoiceData{Number: header(res, "szlahu_szamlaszam"), XML: res.Body}
	if data.Number == "" {
		data.Number = answer.number
	}
	if withPDF {
		data.PDF = answer.pdf
	}

	return data, nil
}

// readReceipt reads the answer to a receipt request. It is an XML document in
// both response types, and it reports success and errors itself, not in the
// headers.
func readReceipt(res *httpclient.Response, downloadPDF bool) (*ReceiptResponse, error) {
	root, err := readDocument(res, "sikeres")
	if err != nil {
		return nil, err
	}
	if root.text("sikeres") != "true" {
		return nil, refusalOf(res, xmlAnswer{refusal: refusalIn(root)})
	}

	base := root.child("nyugta").child("alap")
	id, _ := strconv.ParseInt(base.text("id"), 10, 64)
	receipt := &ReceiptResponse{
		Number:                base.text("nyugtaszam"),
		ID:                    id,
		Type:                  base.text("tipus"),
		Reversed:              base.text("stornozott") == "true",
		ReversedReceiptNumber: base.text("stornozottNyugtaszam"),
		Created:               base.text("kelt"),
		PaymentMethod:         PaymentMethod(base.text("fizmod")),
		Currency:              Currency(base.text("penznem")),
		Test:                  base.text("teszt") == "true",
		XML:                   res.Body,
	}
	if downloadPDF {
		if receipt.PDF, err = decodeBase64(root.child("nyugtaPdf")); err != nil {
			return nil, err
		}
	}

	return receipt, nil
}

// readTaxpayer reads the answer to a taxpayer query, the tax authority's XML
// document.
func readTaxpayer(res *httpclient.Response) (*TaxpayerResponse, error) {
	root, err := readDocument(res, "result")
	if err != nil {
		return nil, err
	}
	result := root.child("result")
	if result.text("funcCode") != "OK" {
		return nil, &TaxpayerError{Code: result.text("errorCode"), Message: result.text("message")}
	}

	head, data := root.child("header"), root.child("taxpayerData")

	return &TaxpayerResponse{
		Valid:          root.text("taxpayerValidity") == "true",
		HasData:        data != nil && len(data.children) > 0,
		RequestID:      head.text("requestId"),
		Timestamp:      head.text("timestamp"),
		RequestVersion: head.text("requestVersion"),
		XML:            res.Body,
	}, nil
}

// checkDone reads the answer to a request that only succeeds or fails, such as
// a deletion.
func checkDone(res *httpclient.Response) error {
	if err := checkAnswered(res); err != nil {
		return err
	}
	answer, err := readXML(res.Body)
	if err != nil {
		answer = xmlAnswer{}
	}
	if !fromAgent(res) && !answer.fromAgent {
		return ErrInvalidResponse
	}
	if refusal := refusalOf(res, answer); refusal != nil {
		return refusal
	}

	return nil
}

// readDocument returns the root of an answer that is an XML document with the
// given element. Any other answer fails, with the refusal it carries if it has
// one.
func readDocument(res *httpclient.Response, element string) (*xmlNode, error) {
	if err := checkAnswered(res); err != nil {
		return nil, err
	}
	root, err := parseXML(res.Body)
	if err == nil && root.child(element) != nil {
		return root, nil
	}

	var answer xmlAnswer
	if err == nil && root.text("sikeres") == "false" {
		answer.refusal = refusalIn(root)
	}
	if refusal := refusalOf(res, answer); refusal != nil {
		return nil, refusal
	}
	if err != nil {
		return nil, err
	}

	return nil, ErrInvalidResponse
}

// xmlAnswer is what the XML body of an answer to an invoice request tells
// besides the headers.
type xmlAnswer struct {
	// fromAgent tells that the document is one the Számla Agent sends, and not,
	// say, the XHTML error page of a server in between.
	fromAgent bool
	// refusal is the error of an xmlszamlavalasz document that says the request
	// did not succeed.
	refusal *AgentError
	// number is the number of the invoice: of the one an xmlszamlavalasz
	// document reports, or of the one a szamla document describes.
	number string
	// pdf is the PDF the document holds in its pdf element, as base64 text.
	pdf []byte
}

func readXML(body []byte) (xmlAnswer, error) {
	root, err := parseXML(body)
	if err != nil {
		return xmlAnswer{}, err
	}

	answer := xmlAnswer{
		fromAgent: root.child("sikeres") != nil || root.name == "szamla",
		number:    root.text("szamlaszam"),
	}
	if answer.number == "" {
		answer.number = root.child("alap").text("szamlaszam")
	}
	if root.text("sikeres") == "false" {
		answer.refusal = refusalIn(root)
	}
	answer.pdf, err = decodeBase64(root.find("pdf"))

	return answer, err
}

// readXMLUnlessRefused reads the body of an answer that is an XML document.
// When the headers already tell an error, the body need not be one: the refusal
// is the headers' to tell.
func readXMLUnlessRefused(res *httpclient.Response) (xmlAnswer, error) {
	answer, err := readXML(res.Body)
	if err != nil && refusalInHeaders(res) != nil {
		return xmlAnswer{}, nil
	}

	return answer, err
}

// checkAnswered checks that szamlazz.hu is up and that it sent a body.
func checkAnswered(res *httpclient.Response) error {
	switch {
	case header(res, "szlahu_down") != "":
		return ErrSystemDown
	case len(res.Body) == 0:
		return ErrEmptyResponse
	}

	return nil
}

// refusalOf returns the error the Számla Agent reported, or nil: in the
// headers, where most requests carry it, or in the XML body, where a query
// carries it alone.
func refusalOf(res *httpclient.Response, answer xmlAnswer) *AgentError {
	refusal := refusalInHeaders(res)
	if refusal == nil {
		refusal = answer.refusal
	}
	if refusal != nil && refusal.Code == 0 && refusal.Message == "" {
		refusal.Message = refusedWithoutReason
	}

	return refusal
}

// refusalInHeaders returns the error of the szlahu_error* headers, or nil.
func refusalInHeaders(res *httpclient.Response) *AgentError {
	code, message := header(res, "szlahu_error_code"), header(res, "szlahu_error")
	if code == "" && message == "" {
		return nil
	}

	return &AgentError{Code: errorCode(code), Message: percentDecode(message, true)}
}

// refusalIn returns the error of a document that says the request did not
// succeed.
func refusalIn(root *xmlNode) *AgentError {
	return &AgentError{Code: errorCode(root.text("hibakod")), Message: root.text("hibauzenet")}
}

// errorCode reads an error code, or returns zero when it isn't a number.
func errorCode(text string) int {
	code, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0
	}

	return code
}

// fromAgent reports whether the answer has any of the Számla Agent's headers.
func fromAgent(res *httpclient.Response) bool {
	for name := range res.Header {
		if strings.HasPrefix(strings.ToLower(name), "szlahu_") {
			return true
		}
	}

	return false
}

// header returns a header's value as valid text, whatever bytes it holds.
func header(res *httpclient.Response, name string) string {
	return strings.ToValidUTF8(res.Header.Get(name), "\uFFFD")
}

// total reads an amount from a header, or returns nil when it has none.
func total(res *httpclient.Response, name string) *numeric.Decimal {
	amount, err := numeric.Parse(strings.TrimSpace(header(res, name)))
	if err != nil {
		return nil
	}

	return &amount
}

// isPDF reports whether the body of a text response is the PDF of the document.
func isPDF(res *httpclient.Response) bool {
	return strings.HasPrefix(strings.ToLower(header(res, "Content-Type")), "application/pdf") ||
		strings.Contains(strings.ToLower(header(res, "Content-Disposition")), "pdf")
}

// decodeBase64 decodes the base64 text of an element, which szamlazz.hu may
// break into lines. It returns nil when there is no element, or an empty one.
func decodeBase64(node *xmlNode) ([]byte, error) {
	if node == nil {
		return nil, nil
	}
	encoded := bytes.Join(bytes.Fields(node.value), nil)
	if len(encoded) == 0 {
		return nil, nil
	}
	decoded, err := base64.StdEncoding.AppendDecode(nil, encoded)
	if err != nil {
		return nil, &ResponseXMLError{Err: err}
	}

	return decoded, nil
}

// percentDecode decodes the percent-encoding szamlazz.hu applies to header
// values, and leaves what isn't encoded as it is. With plusAsSpace, a + is a
// space, as in a query string.
func percentDecode(value string, plusAsSpace bool) string {
	decoded := make([]byte, 0, len(value))
	for i := 0; i < len(value); i++ {
		switch {
		case value[i] == '%' && i+2 < len(value):
			char, err := strconv.ParseUint(value[i+1:i+3], 16, 8)
			if err != nil {
				decoded = append(decoded, value[i])
				continue
			}
			decoded = append(decoded, byte(char))
			i += 2
		case value[i] == '+' && plusAsSpace:
			decoded = append(decoded, ' ')
		default:
			decoded = append(decoded, value[i])
		}
	}

	return strings.ToValidUTF8(string(decoded), "\uFFFD")
}
