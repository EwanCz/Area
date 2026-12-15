package discord

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

const (
	webhookJSON = `{"id":"123","token":"webhook-secret","channel_id":"456","guild_id":"789"}`
	refresh     = "refresh-secret"
	access      = "access-secret"
)

func connection() connections.Connection {
	webhook, refresh := webhookJSON, refresh
	return connections.Connection{AccessToken: access, RefreshToken: &refresh, Webhook: &webhook}
}

// call is a request the fake Discord received.
type call struct {
	method, path, body string
	id, secret         string
}

// discord answers each request with status(path) and records it.
type discordAPI struct {
	mu    sync.Mutex
	calls []call
	url   string
}

func fakeDiscord(t *testing.T, status func(path string) int) *discordAPI {
	t.Helper()
	d := &discordAPI{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		id, secret, _ := r.BasicAuth()
		d.mu.Lock()
		d.calls = append(d.calls, call{r.Method, r.URL.Path, string(b), id, secret})
		d.mu.Unlock()
		w.WriteHeader(status(r.URL.Path))
	}))
	t.Cleanup(server.Close)
	d.url = server.URL
	return d
}

func (d *discordAPI) revoker() *Revoker {
	r := NewRevoker("app-id", "app-secret", httpclient.NoRedirect(httpclient.New(httpclient.Defaults)))
	r.baseURL = d.url
	return r
}

func ok(path string) int {
	if strings.HasPrefix(path, "/webhooks/") {
		return http.StatusNoContent
	}
	return http.StatusOK
}

func TestRevokeDeletesTheWebhookThenTheTokens(t *testing.T) {
	d := fakeDiscord(t, ok)
	if err := d.revoker().Revoke(t.Context(), connection()); err != nil {
		t.Fatal(err)
	}
	want := []call{
		{"DELETE", "/webhooks/123/webhook-secret", "", "", ""},
		{"POST", "/oauth2/token/revoke", url.Values{"token": {refresh}}.Encode(), "app-id", "app-secret"},
	}
	if len(d.calls) != len(want) {
		t.Fatalf("Discord got %+v, want %+v", d.calls, want)
	}
	for i := range want {
		if d.calls[i] != want[i] {
			t.Errorf("call %d = %+v, want %+v", i, d.calls[i], want[i])
		}
	}
}

func TestRevokeUsesTheAccessTokenWhenThereIsNoRefreshToken(t *testing.T) {
	d := fakeDiscord(t, ok)
	c := connection()
	c.RefreshToken = nil
	if err := d.revoker().Revoke(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	want := url.Values{"token": {access}}.Encode()
	if got := d.calls[1].body; got != want {
		t.Errorf("revoked %q, want %q, the access token", got, want)
	}
}

func TestRevokeRevokesTheTokensWhenTheWebhookCannotBeDeleted(t *testing.T) {
	d := fakeDiscord(t, func(path string) int {
		if strings.HasPrefix(path, "/webhooks/") {
			return http.StatusInternalServerError
		}
		return http.StatusOK
	})
	err := d.revoker().Revoke(t.Context(), connection())
	if err == nil || !strings.Contains(err.Error(), "answered 500") {
		t.Errorf("Revoke() = %v, want the failure of the webhook", err)
	}
	if len(d.calls) != 2 || d.calls[1].path != "/oauth2/token/revoke" {
		t.Errorf("Discord got %+v, want the tokens revoked after the failed delete", d.calls)
	}
}

func TestRevokeDeletesTheWebhookWhenTheTokensCannotBeRevoked(t *testing.T) {
	d := fakeDiscord(t, func(path string) int {
		if strings.HasPrefix(path, "/webhooks/") {
			return http.StatusNoContent
		}
		return http.StatusUnauthorized
	})
	err := d.revoker().Revoke(t.Context(), connection())
	if err == nil || !strings.Contains(err.Error(), "answered 401") {
		t.Errorf("Revoke() = %v, want the failure of the tokens", err)
	}
	if len(d.calls) != 2 || d.calls[0].method != "DELETE" {
		t.Errorf("Discord got %+v, want the webhook deleted", d.calls)
	}
}

// Replacing a connection frees the webhook, never the grant of the new one.
func TestDiscardDeletesOnlyTheWebhook(t *testing.T) {
	for status, wantErr := range map[int]bool{
		http.StatusNoContent: false, http.StatusNotFound: false, // already gone
		http.StatusUnauthorized: true, http.StatusTooManyRequests: true, http.StatusInternalServerError: true, http.StatusOK: true,
	} {
		d := fakeDiscord(t, func(string) int { return status })
		err := d.revoker().Discard(t.Context(), connection())
		if (err != nil) != wantErr {
			t.Errorf("Discord answering %d: Discard() = %v, want an error: %v", status, err, wantErr)
		}
		if len(d.calls) != 1 || d.calls[0].method != "DELETE" || d.calls[0].path != "/webhooks/123/webhook-secret" {
			t.Errorf("Discord answering %d got %+v, want one DELETE of the webhook", status, d.calls)
		}
	}
}

func TestDiscardWithoutAWebhookCallsNothing(t *testing.T) {
	d := fakeDiscord(t, ok)
	c := connection()
	c.Webhook = nil
	if err := d.revoker().Discard(t.Context(), c); err != nil || len(d.calls) != 0 {
		t.Errorf("Discard() = %v after %+v, want no error and no call", err, d.calls)
	}
}

func TestDiscardRefusesAWebhookItCannotRead(t *testing.T) {
	d := fakeDiscord(t, ok)
	for _, stored := range []string{`not json`, `{}`, `{"id":"123"}`, `{"token":"webhook-secret"}`} {
		c := connection()
		c.Webhook = &stored
		err := d.revoker().Discard(t.Context(), c)
		if err == nil || strings.Contains(err.Error(), "webhook-secret") {
			t.Errorf("Discard() of %s = %v, want an error without the webhook", stored, err)
		}
	}
	if len(d.calls) != 0 {
		t.Errorf("Discord got %+v, want no call", d.calls)
	}
}

// The token of the webhook is in the address of the call, which Go's errors
// repeat: no error may hold it, nor a token, nor the secret of the app.
func TestNoErrorHoldsACredential(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close() // connections to its address are refused
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://other.invalid/"+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(redirecting.Close)
	for name, address := range map[string]string{"nobody listens": closed.URL, "a redirect": redirecting.URL} {
		r := NewRevoker("app-id", "app-secret", httpclient.NoRedirect(httpclient.New(httpclient.Defaults)))
		r.baseURL = address
		for _, call := range map[string]func() error{
			"Discard": func() error { return r.Discard(t.Context(), connection()) },
			"Revoke":  func() error { return r.Revoke(t.Context(), connection()) },
		} {
			err := call()
			if err == nil {
				t.Errorf("%s: no error", name)
				continue
			}
			for _, secret := range []string{"webhook-secret", refresh, access, "app-secret", "other.invalid"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("%s: the error %q holds %q", name, err, secret)
				}
			}
		}
	}
}
