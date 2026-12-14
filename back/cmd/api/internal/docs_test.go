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
)

// serve answers one request with the handler the api binary serves.
func serve(method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	server.NewHandler(&server.Server{}).ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestTheDescriptionIsTheCommittedFile(t *testing.T) {
	want, err := os.ReadFile("../../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	rec := serve(http.MethodGet, "/api/openapi.yaml")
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
	rec := serve(http.MethodGet, "/docs/")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("status %d, Content-Type %q; want 200 and text/html", rec.Code, rec.Header().Get("Content-Type"))
	}
	page := rec.Body.String()
	if !strings.Contains(page, `"swaggerJsonUrl":"/api/openapi.yaml"`) {
		t.Error("the page does not read the description from /api/openapi.yaml")
	}
	scripts := scriptPattern.FindAllStringSubmatch(page, -1)
	if len(scripts) == 0 {
		t.Fatal("the page loads no script from /docs/")
	}
	for _, s := range scripts {
		got := serve(http.MethodGet, s[1])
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
			rec := serve(tt.method, tt.path)
			if rec.Code != tt.want || rec.Header().Get("Location") != tt.location {
				t.Errorf("status %d, Location %q; want %d and %q", rec.Code, rec.Header().Get("Location"), tt.want, tt.location)
			}
		})
	}
}
