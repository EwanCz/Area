package api_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
)

// descriptionURL is where the server answers back/openapi.yaml.
const descriptionURL = routes.BasePath + "/openapi.yaml"

// serve answers one request with the handler the api binary serves.
func serve(t *testing.T, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	return apitest.Send(t, server.NewHandler(&server.Server{}), method, path, "", nil)
}

func TestTheDescriptionIsTheCommittedFile(t *testing.T) {
	want, err := os.ReadFile(descriptionPath)
	if err != nil {
		t.Fatal(err)
	}
	rec := serve(t, http.MethodGet, descriptionURL)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/yaml" {
		t.Fatalf("status %d, Content-Type %q; want 200 and application/yaml", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Errorf("the body (%d bytes) is not back/openapi.yaml (%d bytes)", rec.Body.Len(), len(want))
	}
}

// scriptPattern finds the scripts the page of Swagger UI loads.
var scriptPattern = regexp.MustCompile(`src="(/docs/[^"]+\.js)"`)

func TestDocsServeSwaggerUIReadingTheDescription(t *testing.T) {
	rec := serve(t, http.MethodGet, "/docs/")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("status %d, Content-Type %q; want 200 and text/html", rec.Code, rec.Header().Get("Content-Type"))
	}
	page := rec.Body.String()
	if !strings.Contains(page, `"swaggerJsonUrl":"`+descriptionURL+`"`) {
		t.Errorf("the page does not read the description from %s", descriptionURL)
	}
	scripts := scriptPattern.FindAllStringSubmatch(page, -1)
	if len(scripts) == 0 {
		t.Fatal("the page loads no script from /docs/")
	}
	for _, s := range scripts {
		got := serve(t, http.MethodGet, s[1])
		if got.Code != http.StatusOK || got.Body.Len() == 0 {
			t.Errorf("%s: status %d, %d bytes; want 200 and a script", s[1], got.Code, got.Body.Len())
		}
	}
}

func TestDocsAnswerOnlyWhatTheyServe(t *testing.T) {
	tests := []struct {
		name, method, path string
		want               int
		location           string // the redirect, when there is one
	}{
		{"the path without its slash", http.MethodGet, "/docs", http.StatusTemporaryRedirect, "/docs/"},
		{"another method", http.MethodPost, "/docs/", http.StatusMethodNotAllowed, ""},
		{"a file that is not there", http.MethodGet, "/docs/nope.js", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, tt.method, tt.path)
			if rec.Code != tt.want || rec.Header().Get("Location") != tt.location {
				t.Errorf("status %d, Location %q; want %d and %q", rec.Code, rec.Header().Get("Location"), tt.want, tt.location)
			}
		})
	}
}
