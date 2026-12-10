package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	server "github.com/EwanCz/Area/back/cmd/api/internal"
	"github.com/EwanCz/Area/back/cmd/api/internal/apitest"
)

func TestUndescribedRoute(t *testing.T) {
	tests := []struct {
		name, method, path string
		want               int
		code               string
	}{
		{"unknown path", http.MethodGet, "/api/nope", http.StatusNotFound, "route.not_found"},
		{"route without the /api prefix", http.MethodGet, "/health", http.StatusNotFound, "route.not_found"},
		{"wrong method", http.MethodPost, "/api/health", http.StatusMethodNotAllowed, "method.not_allowed"},
		{"wrong method on about.json", http.MethodPost, "/api/about.json", http.StatusMethodNotAllowed, "method.not_allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			server.NewHandler(&server.Server{}).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if p := apitest.Problem(t, rec); p["code"] != tt.code {
				t.Errorf("code = %v, want %s", p["code"], tt.code)
			}
		})
	}
}

func TestWrongMethodSaysWhichMethodsTheRouteAccepts(t *testing.T) {
	rec := httptest.NewRecorder()
	server.NewHandler(&server.Server{}).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/health", nil))
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, http.MethodGet) {
		t.Errorf("Allow = %q, want it to name GET", allow)
	}
}
