package health_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
)

func TestGetHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	server.NewHandler(&server.Server{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	// Decoded as a plain string, so the expected value comes from
	// openapi.yaml and not from the generated constant under test.
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Status != "pass" {
		t.Errorf("status = %q, want %q", body.Status, "pass")
	}
}
