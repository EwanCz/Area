package api_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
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
