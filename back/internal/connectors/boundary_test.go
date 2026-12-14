package connectors

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/EwanCz/Area/back/internal/httpclient"
)

// engineAndValidator are the folders that must work for any node type: the
// engine, the save-time validation of a workflow, and the worker that turns
// events into runs.
var engineAndValidator = []string{"../engine", "../workflows", "../../cmd/worker"}

// serviceIDs returns the id of every service this package names: the services
// of the registry, and the keys of every map it builds by service, which name
// services that have no node yet (github and gmail today).
func serviceIDs(t *testing.T) []string {
	t.Helper()
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, s := range r.Services() {
		ids[s.ID] = true
	}
	configured := func(string) string { return "set" } // every service gets its client
	for id := range OAuth2Configs(configured) {
		ids[id] = true
	}
	for id := range Receivers(configured) {
		ids[id] = true
	}
	for id := range Revokers(configured, httpclient.New(httpclient.Defaults)) {
		ids[id] = true
	}
	return slices.Sorted(maps.Keys(ids))
}

// words splits text into lowercase words: at every character that is not a
// letter or a digit, and before every capital that follows a lowercase letter
// or a digit, so "gmail.send", "GmailToken" and "gmail_token" all hold the
// word "gmail".
func words(text string) []string {
	var out []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			out = append(out, strings.ToLower(string(word)))
			word = word[:0]
		}
	}
	for _, r := range text {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && len(word) > 0 && !unicode.IsUpper(word[len(word)-1]):
			flush()
			word = append(word, r)
		default:
			word = append(word, r)
		}
	}
	flush()
	return out
}

// namesIn returns, as "file:line: text", every string and identifier of the
// non-test Go files of dir that holds one of ids as a word. Import paths and
// comments are skipped: they name modules and explain, they decide nothing.
func namesIn(t *testing.T, dir string, ids []string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no Go file in %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	var found []string
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			var text string
			switch n := n.(type) {
			case *ast.ImportSpec:
				return false
			case *ast.BasicLit:
				if n.Kind != token.STRING {
					return true
				}
				text, _ = strconv.Unquote(n.Value)
			case *ast.Ident:
				text = n.Name
			default:
				return true
			}
			for _, w := range words(text) {
				if slices.Contains(ids, w) {
					found = append(found, fset.Position(n.Pos()).String()+": "+text)
					break
				}
			}
			return true
		})
	}
	return found
}

func TestTheEngineAndTheValidatorNameNoService(t *testing.T) {
	ids := serviceIDs(t)
	for _, dir := range engineAndValidator {
		for _, hit := range namesIn(t, dir, ids) {
			t.Errorf("%s names a service; code for one service belongs to its node (services: %v)", hit, ids)
		}
	}
}

// The search above passes when it finds nothing, so it is checked here on the
// one package that must name every service.
func TestTheSearchFindsTheServicesWhereTheyAreNamed(t *testing.T) {
	ids := serviceIDs(t)
	for _, want := range []string{"core", "github", "gmail"} {
		if !slices.Contains(ids, want) {
			t.Errorf("service %q is not collected; collected: %v", want, ids)
		}
	}
	found := strings.Join(namesIn(t, ".", ids), "\n")
	for _, want := range ids {
		if !slices.Contains(words(found), want) {
			t.Errorf("the search finds no %q in package connectors, which names it", want)
		}
	}
}

func TestWords(t *testing.T) {
	for text, want := range map[string][]string{
		"gmail.send":   {"gmail", "send"},
		"GmailToken":   {"gmail", "token"},
		"gmail_token":  {"gmail", "token"},
		"OAuth2Config": {"oauth2", "config"},
		"Score":        {"score"},
		"":             nil,
	} {
		if got := words(text); !slices.Equal(got, want) {
			t.Errorf("words(%q) = %q, want %q", text, got, want)
		}
	}
}
