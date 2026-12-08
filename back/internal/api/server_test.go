package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(&Server{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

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

func TestUndescribedRoute(t *testing.T) {
	tests := []struct {
		name, method, path string
		want               int
		code               string
	}{
		{"unknown path", http.MethodGet, "/api/nope", http.StatusNotFound, "route.not_found"},
		{"route without the /api prefix", http.MethodGet, "/health", http.StatusNotFound, "route.not_found"},
		{"wrong method", http.MethodPost, "/api/health", http.StatusMethodNotAllowed, "method.not_allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			NewHandler(&Server{}).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if p := problemOf(t, rec); p["code"] != tt.code {
				t.Errorf("code = %v, want %s", p["code"], tt.code)
			}
		})
	}
}

func TestWrongMethodSaysWhichMethodsTheRouteAccepts(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler(&Server{}).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/health", nil))
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, http.MethodGet) {
		t.Errorf("Allow = %q, want it to name GET", allow)
	}
}
