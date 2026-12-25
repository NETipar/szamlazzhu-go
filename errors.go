package szamlazzhu

import (
	"errors"
	"fmt"
)

// The errors a request fails with before it is sent. The messages are in
// Hungarian, as in the szamlazz.hu SDK.
var (
	// ErrSimpleItemsNotAllowed is returned for a delivery note or a corrective
	// invoice that asks for simplified items.
	ErrSimpleItemsNotAllowed = errors.New("Egyszerűsített számlaképet szállítólevél és helyesbítő számla esetén nem lehet használni")
	// ErrTooManyAttachments is returned for an invoice with more than
	// [MaxAttachments] files.
	ErrTooManyAttachments = errors.New("Egy számlához legfeljebb 5 fájl csatolható")
	// ErrTooManyCreditNotes is returned for a receipt, or a payment request,
	// with more than [MaxCreditNotes] payments.
	ErrTooManyCreditNotes = errors.New("Egy kérésben legfeljebb 5 jóváírás rögzíthető")
	// ErrCarrierMissing is returned for a waybill without a carrier.
	ErrCarrierMissing = errors.New("A fuvarlevélhez nincs futárszolgálat megadva")
	// ErrExternalIDEmpty is returned for a query by an empty [ExternalID].
	ErrExternalIDEmpty = errors.New("A külső számlaazonosító üres")
)

// The errors of an answer that is not the Számla Agent's.
var (
	// ErrSystemDown is returned while szamlazz.hu is under maintenance.
	ErrSystemDown = errors.New("Az oldal jelenleg karbantartás alatt áll. Kérjük, látogass vissza pár perc múlva.")
	// ErrEmptyResponse is returned for an answer without a body.
	ErrEmptyResponse = errors.New("A Számla Agent válaszában nincs tartalom!")
	// ErrInvalidResponse is returned for an answer that isn't the Számla
	// Agent's, such as the error page of a server in between. The request may
	// have reached szamlazz.hu all the same.
	ErrInvalidResponse = errors.New("Érvénytelen válasz!")
)

// AgentError is a request the Számla Agent refused:
//
//	if refused, ok := errors.AsType[*szamlazzhu.AgentError](err); ok {
//		slog.WarnContext(r, "The invoice was refused.", "code", refused.Code)
//	}
type AgentError struct {
	// Code is the Számla Agent's error code, or zero when it sent none.
	Code int
	// Message is the Számla Agent's error message, in Hungarian.
	Message string
}

// Error formats the refusal with its code and message.
func (e *AgentError) Error() string {
	code := ""
	if e.Code != 0 {
		code = fmt.Sprint(e.Code)
	}

	return "Agent hiba: [" + code + "], " + e.Message
}

// TaxpayerError is a taxpayer query that failed at the tax authority. Its
// codes are words, such as INVALID_REQUEST, not numbers.
type TaxpayerError struct {
	// Code is the error code of the query, or empty when it has none.
	Code string
	// Message is the error message of the query.
	Message string
}

// Error formats the failure with its code and message.
func (e *TaxpayerError) Error() string {
	return "Agent hiba: [" + e.Code + "], " + e.Message
}

// InvalidXMLError is a request with a value that XML cannot carry, such as one
// with a control character. The request is not sent.
type InvalidXMLError struct {
	// Element is the XML element whose value holds the character.
	Element string
}

// Error names the element.
func (e *InvalidXMLError) Error() string {
	return "Az összeállított XML nem érvényes: tiltott karakter a(z) `" + e.Element + "` elemben"
}

// ResponseXMLError is an answer whose XML body cannot be read.
type ResponseXMLError struct {
	// Err is why it cannot be read.
	Err error
}

// Error formats the failure with its reason.
func (e *ResponseXMLError) Error() string {
	return "A válasz XML feldolgozása sikertelen: " + e.Err.Error()
}

// Unwrap returns why the body cannot be read.
func (e *ResponseXMLError) Unwrap() error {
	return e.Err
}

// CertificateError is a certificate file of the settings that cannot be read,
// or that holds no certificate. It stops the application from starting.
type CertificateError struct {
	// Path is the path of the file.
	Path string
	// Err is why the file cannot be used.
	Err error
}

// Error names the file and the reason.
func (e *CertificateError) Error() string {
	return "A megadott certifikációs fájl nem használható (" + e.Path + "): " + e.Err.Error()
}

// Unwrap returns why the file cannot be used.
func (e *CertificateError) Unwrap() error {
	return e.Err
}

// ConnectionError is a request that got no answer from szamlazz.hu, or that
// could not be sent as it is, such as one with an attachment that cannot be
// read. Err is a *httpclient.ConnectionError when the request may have reached
// szamlazz.hu, so the document may exist there.
type ConnectionError struct {
	// Err is the HTTP client's error.
	Err error
}

// Error formats the failure with its reason.
func (e *ConnectionError) Error() string {
	return "Sikertelen kapcsolódás - " + e.Err.Error()
}

// Unwrap returns the HTTP client's error.
func (e *ConnectionError) Unwrap() error {
	return e.Err
}
