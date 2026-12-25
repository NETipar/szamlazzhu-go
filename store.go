package szamlazzhu

import (
	"context"
	"encoding/base64"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/storage"
)

// store keeps files on a storage disk: the PDFs of the documents, and the
// answers of the Számla Agent.
//
// A file that cannot be stored never fails the request. The document exists at
// szamlazz.hu by then, and the caller must learn its number.
type store struct {
	disk            string
	pdfPath         string
	xmlPath         string
	savePDF         bool
	saveResponseXML bool
}

func newStore(cfg Config) store {
	return store{
		disk:            cfg.StorageDisk,
		pdfPath:         cfg.StoragePDFPath,
		xmlPath:         cfg.StorageXMLPath,
		savePDF:         cfg.SavePDF,
		saveResponseXML: cfg.SaveResponseXML,
	}
}

// pdf stores the PDF of the document with the given number, when the settings
// ask for it, and returns its path on the disk, or empty text when it did not
// store it.
func (s store) pdf(ctx context.Context, number string, pdf []byte) string {
	if !s.savePDF || number == "" || len(pdf) == 0 {
		return ""
	}
	// The number comes from the answer, and must not name a file outside the
	// directory, where it could overwrite another one.
	if strings.ContainsFunc(number, func(char rune) bool { return char == '/' || char == '\\' || unicode.IsControl(char) }) {
		slog.ErrorContext(ctx, "A PDF of szamlazz.hu couldn't be stored, because the document's number isn't a file name.", "number", number)

		return ""
	}
	file := path.Join(s.pdfPath, number+".pdf")
	if !s.put(ctx, file, pdf) {
		return ""
	}

	return file
}

// answer stores an answer of the Számla Agent about subject, such as invoice,
// when the settings ask for it.
//
// An XML answer is stored as it arrived. A text answer has no document of its
// own, so its headers and its body are written into one, and so are those of an
// answer that should be XML but is not, as a refusal may be.
func (s store) answer(ctx context.Context, subject string, responseType ResponseType, res *httpclient.Response, failed bool) {
	if !s.saveResponseXML {
		return
	}

	kind := subject + "-text"
	if responseType == ResponseXML {
		kind = subject + "-xml"
	}
	if failed {
		kind = "error-" + kind
	}
	// The fraction keeps two answers of the same second apart.
	moment := strings.ReplaceAll(date.Now(ctx).Format("2006-01-02_15-04-05.000000"), ".", "-")

	contents := res.Body
	if _, err := parseXML(res.Body); err != nil || responseType != ResponseXML {
		contents = textAnswer(res)
	}
	s.put(ctx, path.Join(s.xmlPath, "response-"+kind+"-"+moment+".xml"), contents)
}

// put writes a file to the disk, and reports whether it is there.
func (s store) put(ctx context.Context, file string, contents []byte) bool {
	disk := storage.From(ctx)
	if s.disk != "" {
		// storage panics on a disk that isn't configured, and a client from
		// NewClient has not been checked for one.
		if _, ok := config.From(ctx).Filesystems.Disks[s.disk]; !ok {
			slog.ErrorContext(ctx, "A file of szamlazz.hu couldn't be stored, because the application has no such disk.", "path", file, "disk", s.disk)

			return false
		}
		disk = storage.Use(s.disk)
	}
	if err := disk.Put(ctx, file, contents); err != nil {
		slog.ErrorContext(ctx, "A file of szamlazz.hu couldn't be stored.", "path", file, "error", err)

		return false
	}
	slog.DebugContext(ctx, "Stored a file of szamlazz.hu.", "path", file)

	return true
}

// textAnswer returns a text answer as a document: its headers by their names,
// and its body. A PDF body is base64 text. The Set-Cookie headers are left out,
// because they hold the session ID.
func textAnswer(res *httpclient.Response) []byte {
	body := printable(string(res.Body))
	if isPDF(res) {
		body = base64.StdEncoding.EncodeToString(res.Body)
	}

	return plainDocument("response", func(x *xmlWriter) {
		x.element("headers", func() {
			for _, name := range slices.Sorted(maps.Keys(res.Header)) {
				element := strings.ToLower(name)
				if element == "set-cookie" || !isElementName(element) {
					continue
				}
				for _, value := range res.Header[name] {
					x.text(element, printable(value))
				}
			}
		})
		x.text("body", body)
	})
}

// isElementName reports whether a lowercase header name can be the name of an
// XML element.
func isElementName(name string) bool {
	for i, char := range name {
		letter := char >= 'a' && char <= 'z' || char == '_'
		other := char >= '0' && char <= '9' || char == '-' || char == '.'
		if !letter && (i == 0 || !other) {
			return false
		}
	}

	return name != ""
}
