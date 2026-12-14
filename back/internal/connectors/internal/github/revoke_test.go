package github

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

func TestRevokeDeletesTheTokenAtGitHub(t *testing.T) {
	var got *http.Request
	var body string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, body = r, string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer api.Close()
	r := NewRevoker("Iv1.abc", "s3cret", httpclient.New(httpclient.Defaults))
	r.baseURL = api.URL
	if err := r.Revoke(t.Context(), connections.Connection{AccessToken: "gho_x"}); err != nil {
		t.Fatal(err)
	}
	if got.Method != http.MethodDelete || got.URL.Path != "/applications/Iv1.abc/token" {
		t.Errorf("called %s %s, want DELETE /applications/Iv1.abc/token", got.Method, got.URL.Path)
	}
	if id, secret, _ := got.BasicAuth(); id != "Iv1.abc" || secret != "s3cret" {
		t.Errorf("basic auth = %q, %q, want the id and the secret of the app", id, secret)
	}
	if body != `{"access_token":"gho_x"}` {
		t.Errorf("body = %s, want the access token", body)
	}
}

func TestRevokeFailsUnlessGitHubConfirms(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusInternalServerError} {
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		r := NewRevoker("id", "s3cret", httpclient.New(httpclient.Defaults))
		r.baseURL = api.URL
		err := r.Revoke(t.Context(), connections.Connection{AccessToken: "gho_x"})
		api.Close()
		if err == nil || strings.Contains(err.Error(), "gho_x") || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("GitHub answering %d: err = %v, want an error without the token nor the secret", status, err)
		}
	}
}
