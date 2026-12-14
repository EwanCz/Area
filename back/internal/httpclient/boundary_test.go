package httpclient_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Only httpclient may build an HTTP client or transport; every other package
// is handed the shared one, so that no call to a third party escapes the
// limits. The test reads the Go files of the whole back end, the same way the
// boundary tests of the connectors do.
const (
	backEnd  = "../.."               // the folder of back/go.mod
	ownFiles = "internal/httpclient" // the one folder allowed
)

// ownClient lists what in src (the text of one Go file) builds or reaches an
// HTTP client other than the shared one, as "line: what".
func ownClient(t *testing.T, name, src string) []string {
	t.Helper()
	if !strings.Contains(src, `"net/http"`) {
		return nil // nothing to parse: no client without the package
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	pkg := "" // the name net/http is imported as
	for _, spec := range f.Imports {
		if path, _ := strconv.Unquote(spec.Path.Value); path == "net/http" {
			pkg = "http"
			if spec.Name != nil {
				pkg = spec.Name.Name
			}
		}
	}
	if pkg == "" {
		return nil
	}
	isHTTP := func(e ast.Expr, names ...string) (string, bool) {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			return "", false
		}
		id, ok := sel.X.(*ast.Ident)
		return sel.Sel.Name, ok && id.Name == pkg && slices.Contains(names, sel.Sel.Name)
	}
	var found []string
	report := func(n ast.Node, what string) {
		found = append(found, strconv.Itoa(fset.Position(n.Pos()).Line)+": "+what)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit: // http.Client{...}, http.Transport{...}
			if name, ok := isHTTP(n.Type, "Client", "Transport"); ok {
				report(n, "http."+name+" literal")
			}
		case *ast.CallExpr:
			if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "new" && len(n.Args) == 1 { // new(http.Client)
				if name, ok := isHTTP(n.Args[0], "Client", "Transport"); ok {
					report(n, "new(http."+name+")")
				}
			}
			if name, ok := isHTTP(n.Fun, "Get", "Head", "Post", "PostForm"); ok { // http.Get(...) uses the default client
				report(n, "http."+name+" call")
			}
		case *ast.SelectorExpr:
			if name, ok := isHTTP(n, "DefaultClient", "DefaultTransport"); ok {
				report(n, "http."+name)
			}
		}
		return true
	})
	return found
}

func TestOwnClientSeesEveryWayToGetAnotherClient(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		src  string
		want []string
	}{
		"a literal":              {`http.Client{Timeout: 1}`, []string{"5: http.Client literal"}},
		"a pointer to a literal": {`&http.Client{}`, []string{"5: http.Client literal"}},
		"a transport":            {`&http.Transport{}`, []string{"5: http.Transport literal"}},
		"new":                    {`new(http.Client)`, []string{"5: new(http.Client)"}},
		"the default client":     {`http.DefaultClient`, []string{"5: http.DefaultClient"}},
		"the default transport":  {`http.DefaultTransport`, []string{"5: http.DefaultTransport"}},
		"a call that uses it":    {`http.Get("x")`, []string{"5: http.Get call"}},
		"a post":                 {`http.PostForm("x", nil)`, []string{"5: http.PostForm call"}},
		"the shared client":      {`httpclient.New(httpclient.Defaults)`, nil},
		"a client received":      {`func(c *http.Client) { _ = c }`, nil},
		"another literal":        {`http.Cookie{}`, nil},
		"a request":              {`http.NewRequest("GET", "x", nil)`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src := "package p\n\nimport \"net/http\"\n\nvar _ = " + tt.src + "\n"
			if got := ownClient(t, "p.go", src); !slices.Equal(got, tt.want) {
				t.Errorf("ownClient(%s) = %v, want %v", tt.src, got, tt.want)
			}
		})
	}
	t.Run("an import under another name", func(t *testing.T) {
		t.Parallel()
		src := "package p\n\nimport h \"net/http\"\n\nvar _ = &h.Client{}\n"
		if got := ownClient(t, "p.go", src); !slices.Equal(got, []string{"5: http.Client literal"}) {
			t.Errorf("ownClient() = %v, want the literal found through the alias", got)
		}
	})
	t.Run("no import of net/http", func(t *testing.T) {
		t.Parallel()
		src := "package p\n\nvar http struct{ Client int }\n\nvar _ = http.Client\n"
		if got := ownClient(t, "p.go", src); got != nil {
			t.Errorf("ownClient() = %v, want nothing: this http is not net/http", got)
		}
	})
}

func TestNoCodeCreatesItsOwnHTTPClient(t *testing.T) {
	t.Parallel()
	var checked int
	err := filepath.WalkDir(backEnd, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(backEnd, path)
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir() && (rel == ownFiles || rel != "." && strings.HasPrefix(d.Name(), ".")):
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(b)
		if strings.Contains(src[:min(len(src), 400)], "Code generated") { // a header, before the package clause
			return nil
		}
		checked++
		for _, f := range ownClient(t, path, src) {
			t.Errorf("%s:%s: builds or reaches an HTTP client of its own; take the shared one (httpclient.New) from the caller", rel, f)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 50 {
		t.Errorf("read %d Go files, want the whole back end: is %s still the folder of go.mod?", checked, backEnd)
	}
}
