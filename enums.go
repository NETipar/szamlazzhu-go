package szamlazzhu

import (
	"strconv"

	"go.laravel.com/numeric"
)

// Currency is the currency of a document.
type Currency string

// The currencies szamlazz.hu knows.
const (
	CurrencyFt  Currency = "Ft"
	CurrencyHUF Currency = "HUF"
	CurrencyEUR Currency = "EUR"
	CurrencyCHF Currency = "CHF"
	CurrencyUSD Currency = "USD"
	CurrencyAED Currency = "AED"
	CurrencyAUD Currency = "AUD"
	CurrencyBGN Currency = "BGN"
	CurrencyBRL Currency = "BRL"
	CurrencyCAD Currency = "CAD"
	CurrencyCNY Currency = "CNY"
	CurrencyCZK Currency = "CZK"
	CurrencyDKK Currency = "DKK"
	CurrencyEEK Currency = "EEK"
	CurrencyGBP Currency = "GBP"
	CurrencyHKD Currency = "HKD"
	CurrencyHRK Currency = "HRK"
	CurrencyIDR Currency = "IDR"
	CurrencyILS Currency = "ILS"
	CurrencyINR Currency = "INR"
	CurrencyISK Currency = "ISK"
	CurrencyJPY Currency = "JPY"
	CurrencyKRW Currency = "KRW"
	CurrencyLTL Currency = "LTL"
	CurrencyLVL Currency = "LVL"
	CurrencyMXN Currency = "MXN"
	CurrencyMYR Currency = "MYR"
	CurrencyNOK Currency = "NOK"
	CurrencyNZD Currency = "NZD"
	CurrencyPHP Currency = "PHP"
	CurrencyPLN Currency = "PLN"
	CurrencyRON Currency = "RON"
	CurrencyRSD Currency = "RSD"
	CurrencyRUB Currency = "RUB"
	CurrencySEK Currency = "SEK"
	CurrencySGD Currency = "SGD"
	CurrencyTHB Currency = "THB"
	CurrencyTRY Currency = "TRY"
	CurrencyUAH Currency = "UAH"
	CurrencyVND Currency = "VND"
	CurrencyZAR Currency = "ZAR"
)

// Language is the language a document is issued in.
type Language string

// The languages szamlazz.hu issues documents in.
const (
	LanguageHungarian Language = "hu"
	LanguageEnglish   Language = "en"
	LanguageGerman    Language = "de"
	LanguageItalian   Language = "it"
	LanguageRomanian  Language = "ro"
	LanguageSlovak    Language = "sk"
	LanguageCroatian  Language = "hr"
	LanguageFrench    Language = "fr"
	LanguageSpanish   Language = "es"
	LanguageCzech     Language = "cz"
	LanguagePolish    Language = "pl"
	LanguageBulgarian Language = "bg"
	LanguageDutch     Language = "nl"
	LanguageRussian   Language = "ru"
	LanguageSlovenian Language = "si"
)

// InvoiceTemplate is the layout of the invoice image.
type InvoiceTemplate string

// The layouts szamlazz.hu has.
const (
	TemplateDefault     InvoiceTemplate = "SzlaMost"
	TemplateTraditional InvoiceTemplate = "SzlaNoEnv"
	TemplateEnvFriendly InvoiceTemplate = "SzlaAlap"
	TemplateThermal8cm  InvoiceTemplate = "Szla8cm"
	TemplateRetro       InvoiceTemplate = "SzlaTomb"
)

// PaymentMethod is how a document is paid. szamlazz.hu prints the text on the
// document as it is, so any other text works too, such as
// PaymentMethod("Stripe").
type PaymentMethod string

// The payment methods szamlazz.hu names.
const (
	PaymentBankTransfer   PaymentMethod = "átutalás"
	PaymentCash           PaymentMethod = "készpénz"
	PaymentCreditCard     PaymentMethod = "bankkártya"
	PaymentCheck          PaymentMethod = "csekk"
	PaymentCashOnDelivery PaymentMethod = "utánvét"
	PaymentPayPal         PaymentMethod = "PayPal"
	PaymentSZEPCard       PaymentMethod = "SZÉP kártya"
	PaymentOTPSimple      PaymentMethod = "OTP Simple"
	PaymentCompensation   PaymentMethod = "kompenzáció"
	PaymentVoucher        PaymentMethod = "utalvány"
	PaymentBarion         PaymentMethod = "Barion"
	PaymentOther          PaymentMethod = "egyéb"
)

// VATRate is the VAT rate of an item: a percentage from [VATPercent] or
// [VATDecimal], or one of the codes szamlazz.hu names.
type VATRate string

// The VAT codes szamlazz.hu names.
const (
	VATTAM     VATRate = "TAM"
	VATAAM     VATRate = "AAM"
	VATEU      VATRate = "EU"
	VATEUK     VATRate = "EUK"
	VATMAA     VATRate = "MAA"
	VATFAFA    VATRate = "F.AFA"
	VATKAFA    VATRate = "K.AFA"
	VATAKK     VATRate = "ÁKK"
	VATTAHK    VATRate = "TAHK"
	VATEUT     VATRate = "EUT"
	VATEUKT    VATRate = "EUKT"
	VATKBAET   VATRate = "KBAET"
	VATKBAUK   VATRate = "KBAUK"
	VATEAM     VATRate = "EAM"
	VATATK     VATRate = "ATK"
	VATEUFAD37 VATRate = "EUFAD37"
	VATEUFADE  VATRate = "EUFADE"
	VATEUE     VATRate = "EUE"
	VATHO      VATRate = "HO"
)

// VATPercent returns a percentage rate, such as VATPercent(27).
func VATPercent(rate int) VATRate {
	return VATRate(strconv.Itoa(rate))
}

// VATDecimal returns a percentage rate that may be a fraction, such as the
// 25.5 percent of Finland, or that comes from a decimal column.
func VATDecimal(rate numeric.Decimal) VATRate {
	return VATRate(plain(rate))
}
