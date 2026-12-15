package gmail

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

func TestRevokeSendsTheTokenThatOutlivesTheOther(t *testing.T) {
	refresh := "refresh-x"
	tests := []struct {
		name       string
		connection connections.Connection
		want       string
	}{
		{"with a refresh token", connections.Connection{AccessToken: "access-x", RefreshToken: &refresh}, "refresh-x"},
		{"without a refresh token", connections.Connection{AccessToken: "access-x"}, "access-x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var method, token, query string
			google := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				method, token, query = r.Method, r.PostFormValue("token"), r.URL.RawQuery
			}))
			defer google.Close()
			if err := (&Revoker{endpoint: google.URL, client: httpclient.New(httpclient.Defaults)}).Revoke(t.Context(), tt.connection); err != nil {
				t.Fatal(err)
			}
			if method != http.MethodPost || token != tt.want {
				t.Errorf("called %s with the token %q, want POST with %q", method, token, tt.want)
			}
			if query != "" {
				t.Errorf("the query is %q, want none: a url ends up in logs", query)
			}
		})
	}
}

func TestRevokeFailsUnlessGoogleConfirms(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusServiceUnavailable} {
		google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		err := (&Revoker{endpoint: google.URL, client: httpclient.New(httpclient.Defaults)}).Revoke(t.Context(), connections.Connection{AccessToken: "access-x"})
		google.Close()
		if err == nil || strings.Contains(err.Error(), "access-x") {
			t.Errorf("Google answering %d: err = %v, want an error without the token", status, err)
		}
	}
}

// The network fails before any answer: Go's error then holds the url.
func TestRevokeOfAnUnreachableGoogleFailsWithoutTheToken(t *testing.T) {
	google := httptest.NewServer(http.NotFoundHandler())
	google.Close()
	err := (&Revoker{endpoint: google.URL, client: httpclient.New(httpclient.Defaults)}).Revoke(t.Context(), connections.Connection{AccessToken: "access-x"})
	if err == nil || strings.Contains(err.Error(), "access-x") {
		t.Errorf("err = %v, want an error without the token", err)
	}
}
