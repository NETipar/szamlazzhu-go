package szamlazzhu_test

import (
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// guides are the guides under docs/, each by its English and its Hungarian file.
var guides = map[string]string{
	"answers-and-errors.md": "valaszok-es-hibak.md",
	"coming-from-php.md":    "atteres-a-php-csomagrol.md",
	"configuration.md":      "konfiguracio.md",
	"connection.md":         "kapcsolat.md",
	"invoice-requests.md":   "tovabbi-szamlakeresek.md",
	"invoices.md":           "szamlak.md",
	"receipts.md":           "nyugtak.md",
	"stored-files.md":       "mentett-fajlok.md",
	"taxpayer.md":           "adozo-lekerdezes.md",
	"testing.md":            "teszteles.md",
}

// guidePackages are the packages that an example may use without importing them,
// by their names.
var guidePackages = map[string]string{
	"bytes":          "bytes",
	"cache":          "go.laravel.com/cache",
	"config":         "go.laravel.com/config",
	"context":        "context",
	"date":           "go.laravel.com/date",
	"errors":         "errors",
	"http":           "net/http",
	"httpclient":     "go.laravel.com/httpclient",
	"httpclienttest": "go.laravel.com/httpclienttest",
	"laravel":        "go.laravel.com",
	"laraveltest":    "go.laravel.com/laraveltest",
	"numeric":        "go.laravel.com/numeric",
	"queue":          "go.laravel.com/queue",
	"routing":        "go.laravel.com/routing",
	"slog":           "log/slog",
	"storage":        "go.laravel.com/storage",
	"strings":        "strings",
	"szamlazzhu":     "github.com/netipar/szamlazzhu-go",
	"testing":        "testing",
	"time":           "time",
	"web":            "go.laravel.com/web",
	"xml":            "encoding/xml",
}

// codeBlock is a fenced block of a Markdown file.
type codeBlock struct {
	language, code string
	line           int
}

var fence = regexp.MustCompile("(?ms)^```([a-z]*)\n(.*?)^```$")

func codeBlocks(t *testing.T, file string) []codeBlock {
	t.Helper()

	text := string(must(os.ReadFile(file))(t))
	var blocks []codeBlock
	for _, match := range fence.FindAllStringSubmatchIndex(text, -1) {
		blocks = append(blocks, codeBlock{
			language: text[match[2]:match[3]],
			code:     text[match[4]:match[5]],
			line:     strings.Count(text[:match[4]], "\n") + 1,
		})
	}

	return blocks
}

func TestEveryGuideIsThereInBothLanguagesWithTheSameCode(t *testing.T) {
	t.Parallel()

	readme := string(must(os.ReadFile("README.md"))(t))
	for english, hungarian := range guides {
		for _, file := range []string{"docs/en/" + english, "docs/hu/" + hungarian} {
			if !strings.Contains(readme, "("+file+")") {
				t.Errorf("the README doesn't list %s", file)
			}
		}

		en, hu := codeBlocks(t, "docs/en/"+english), codeBlocks(t, "docs/hu/"+hungarian)
		if len(en) != len(hu) {
			t.Errorf("%s has %d code blocks, and %s has %d", english, len(en), hungarian, len(hu))
			continue
		}
		for i := range en {
			if en[i].language != hu[i].language || en[i].code != hu[i].code {
				t.Errorf("the code at %s:%d and %s:%d differs", english, en[i].line, hungarian, hu[i].line)
			}
		}
	}

	files := must(filepath.Glob("docs/*/*.md"))(t)
	assertEqual(t, "the number of the guides' files", len(files), 2*len(guides))
}

// The examples of the README and the guides must compile. An example is a whole
// file, declarations, an expression, or the statements of a function that has
// ctx, r, t, app, client and err.
func TestTheExamplesCompile(t *testing.T) {
	t.Parallel()

	fileSet := token.NewFileSet()
	packages := packageImporter(t, fileSet)
	for _, file := range append(must(filepath.Glob("docs/en/*.md"))(t), "README.md") {
		for _, block := range codeBlocks(t, file) {
			if block.language != "go" {
				continue
			}
			name := fmt.Sprintf("%s:%d", file, block.line)
			parsed, err := parseExample(fileSet, name, block.code)
			if err != nil {
				t.Errorf("%s doesn't parse: %v", name, err)
				continue
			}

			check := types.Config{Importer: packages, Error: func(err error) {
				// A soft error is an unused variable or import, which an excerpt
				// may have.
				if failure, ok := errors.AsType[types.Error](err); !ok || !failure.Soft {
					t.Errorf("%s doesn't compile: %v", name, err)
				}
			}}
			_, _ = check.Check("example", fileSet, []*ast.File{parsed}, nil)
		}
	}
}

// parseExample parses an example, completed to a file.
func parseExample(fileSet *token.FileSet, name, code string) (*ast.File, error) {
	if strings.HasPrefix(code, "package ") || strings.Contains(code, "\npackage ") {
		return parser.ParseFile(fileSet, name, code, 0)
	}

	const statements = "func _(ctx context.Context, r *web.Request, t *testing.T, app *laraveltest.Client, client *szamlazzhu.Client, err error) {\n"

	body := statements + code + "}\n"
	if expression, err := parser.ParseExpr(code); err == nil {
		// A call may stand alone, and may return several values.
		if _, ok := expression.(*ast.CallExpr); !ok {
			body = statements + "_ = " + code + "}\n"
		}
	} else if _, err := parser.ParseFile(token.NewFileSet(), name, "package example\n"+code, 0); err == nil {
		body = code
	}

	excerpt, err := parser.ParseFile(token.NewFileSet(), name, "package example\n"+body, 0)
	if err != nil {
		return nil, err
	}
	imports := map[string]bool{}
	ast.Inspect(excerpt, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if name, ok := selector.X.(*ast.Ident); ok && guidePackages[name.Name] != "" {
				imports[name.Name] = true
			}
		}

		return true
	})

	source := "package example\n"
	for name := range imports {
		source += fmt.Sprintf("import %s %q\n", name, guidePackages[name])
	}

	return parser.ParseFile(fileSet, name, source+body, 0)
}

// packageImporter imports the packages of the examples from the export data the
// go command builds of them.
func packageImporter(t *testing.T, fileSet *token.FileSet) types.Importer {
	t.Helper()

	paths := []string{}
	for _, path := range guidePackages {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	list := exec.CommandContext(t.Context(), "go", append([]string{"list", "-export", "-deps", "-f", "{{if .Export}}{{.ImportPath}}\t{{.Export}}{{end}}"}, paths...)...)
	list.Stderr = os.Stderr
	exports := map[string]string{}
	for line := range strings.Lines(string(must(list.Output())(t))) {
		path, export, _ := strings.Cut(strings.TrimSpace(line), "\t")
		exports[path] = export
	}

	return importer.ForCompiler(fileSet, "gc", func(name string) (io.ReadCloser, error) {
		export, ok := exports[name]
		if !ok {
			return nil, fmt.Errorf("add %s to guidePackages, to use %s in an example", name, path.Base(name))
		}

		return os.Open(export)
	})
}
