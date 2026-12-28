package connectors

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

// fakeRevoker is what the constructor of a fake provider returns: it holds
// what the constructor was given.
type fakeRevoker struct {
	id, secret string
	client     *http.Client
}

func (*fakeRevoker) Revoke(context.Context, connections.Connection) error { return nil }

// fakeDiscarder is a fakeRevoker that also frees what a connection left.
type fakeDiscarder struct{ fakeRevoker }

func (*fakeDiscarder) Discard(context.Context, connections.Connection) error { return nil }

// revokerProvider is a provider named service whose revoker needs the app of
// its OAuth2 prefix, or none.
func revokerProvider(service, prefix string, needsApp bool) provider.Provider {
	p := oauth2Provider(service, prefix)
	p.Revoker = &provider.Revoker{
		NeedsApp: needsApp,
		New: func(id, secret string, client *http.Client) connections.Revoker {
			return &fakeRevoker{id, secret, client}
		},
	}
	return p
}

func TestRevokersOfProvidersFollowTheirDeclaration(t *testing.T) {
	list := []provider.Provider{
		fakeProvider(), // no Revoker, like core
		oauth2Provider("plain", "PLAIN"),
		revokerProvider("alpha", "ALPHA", true),
		revokerProvider("beta", "BETA_APP", true),
		revokerProvider("free", "FREE", false),
	}
	var read []string
	getenv := func(name string) string {
		read = append(read, name)
		return map[string]string{
			"ALPHA_CLIENT_ID": "a-id", "ALPHA_CLIENT_SECRET": "a-secret",
			"BETA_APP_CLIENT_ID": "b-id", "BETA_APP_CLIENT_SECRET": "b-secret",
			"PLAIN_CLIENT_ID": "stray", "PLAIN_CLIENT_SECRET": "stray",
			"FREE_CLIENT_ID": "stray", "FREE_CLIENT_SECRET": "stray",
		}[name]
	}
	base := httpclient.New(httpclient.Defaults)
	revokers := revokersOf(list, getenv, base)
	if got, want := slices.Sorted(maps.Keys(revokers)), []string{"alpha", "beta", "free"}; !slices.Equal(got, want) {
		t.Fatalf("revokers of %v, want %v", got, want)
	}
	alpha, beta, free := revokers["alpha"].(*fakeRevoker), revokers["beta"].(*fakeRevoker), revokers["free"].(*fakeRevoker)
	if alpha.id != "a-id" || alpha.secret != "a-secret" || beta.id != "b-id" || beta.secret != "b-secret" {
		t.Errorf("alpha = %+v, beta = %+v, want the app of each", alpha, beta)
	}
	// A revoker that needs no app is given none: the app of its prefix is not read.
	if free.id != "" || free.secret != "" {
		t.Errorf("free = %+v, want no id and no secret", free)
	}
	for _, name := range read {
		if !slices.Contains([]string{"ALPHA_CLIENT_ID", "ALPHA_CLIENT_SECRET", "BETA_APP_CLIENT_ID", "BETA_APP_CLIENT_SECRET"}, name) {
			t.Errorf("read the variable %q, which no revoker that needs an app names", name)
		}
	}
	// One client, made to follow no redirect, for every provider: a request
	// that holds a token goes to one address.
	if alpha.client != beta.client || alpha.client != free.client {
		t.Errorf("the providers got different clients: %p %p %p", alpha.client, beta.client, free.client)
	}
	if alpha.client == base || alpha.client.CheckRedirect == nil ||
		!errors.Is(alpha.client.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Errorf("the client given to the revokers follows redirects, want a copy that follows none")
	}
	if base.CheckRedirect != nil {
		t.Errorf("the shared client of the process was changed")
	}
}

func TestRevokersOfProvidersThatNeedTheirAppNeedTheWholeApp(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"nothing set", nil, []string{"free"}},
		{"id only", map[string]string{"ALPHA_CLIENT_ID": "id"}, []string{"free"}},
		{"secret only", map[string]string{"ALPHA_CLIENT_SECRET": "s"}, []string{"free"}},
		{"empty id and secret", map[string]string{"ALPHA_CLIENT_ID": "", "ALPHA_CLIENT_SECRET": ""}, []string{"free"}},
		{"the app of another service", map[string]string{"BETA_CLIENT_ID": "id", "BETA_CLIENT_SECRET": "s"}, []string{"free"}},
		{"id and secret", map[string]string{"ALPHA_CLIENT_ID": "id", "ALPHA_CLIENT_SECRET": "s"}, []string{"alpha", "free"}},
	}
	list := []provider.Provider{revokerProvider("alpha", "ALPHA", true), revokerProvider("free", "FREE", false)}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			revokers := revokersOf(list, func(name string) string { return tt.env[name] }, httpclient.New(httpclient.Defaults))
			if got := slices.Sorted(maps.Keys(revokers)); !slices.Equal(got, tt.want) {
				t.Errorf("revokers of %v, want %v", got, tt.want)
			}
		})
	}
}

// A revoker that needs the app is read through the prefix of the OAuth2 client
// of its provider: without one, no variable names the app, and none is read.
func TestARevokerThatNeedsAnAppHasNoneWithoutAnOAuth2Prefix(t *testing.T) {
	p := revokerProvider("alpha", "ALPHA", true)
	p.OAuth2 = nil
	var read []string
	revokers := revokersOf([]provider.Provider{p}, func(name string) string { read = append(read, name); return "set" }, httpclient.New(httpclient.Defaults))
	if len(revokers) != 0 || len(read) != 0 {
		t.Errorf("revokers = %v after reading %v, want none and nothing read", revokers, read)
	}
}

func TestRevokersOfNoProviderIsEmpty(t *testing.T) {
	everythingSet := func(string) string { return "set" }
	for name, list := range map[string][]provider.Provider{"nil": nil, "empty": {}, "without a revoker": {fakeProvider(), oauth2Provider("plain", "PLAIN")}} {
		if revokers := revokersOf(list, everythingSet, httpclient.New(httpclient.Defaults)); revokers == nil || len(revokers) != 0 {
			t.Errorf("%s: revokers = %v, want an empty map", name, revokers)
		}
	}
}

// The connections route frees what a replaced connection left at its provider
// through connections.Discarder, which it asserts on the revoker of the
// service: the constructor of the descriptor may return one.
func TestARevokerOfAProviderKeepsTheDiscarderItImplements(t *testing.T) {
	p := revokerProvider("alpha", "ALPHA", false)
	p.Revoker.New = func(string, string, *http.Client) connections.Revoker { return &fakeDiscarder{} }
	revokers := revokersOf([]provider.Provider{p, revokerProvider("beta", "BETA", false)}, func(string) string { return "" }, httpclient.New(httpclient.Defaults))
	if _, ok := revokers["alpha"].(connections.Discarder); !ok {
		t.Errorf("the revoker of alpha is a %T, want one that discards", revokers["alpha"])
	}
	if _, ok := revokers["beta"].(connections.Discarder); ok {
		t.Errorf("the revoker of beta discards, want it to be a revoker only")
	}
}

// Discord's webhook is deleted when a new connection replaces the connection,
// and Google's revocation ends the whole grant, so only Discord discards.
func TestOnlyDiscordOfTheBuildDiscards(t *testing.T) {
	revokers := Revokers(func(string) string { return "set" }, httpclient.New(httpclient.Defaults))
	for id, r := range revokers {
		_, discards := r.(connections.Discarder)
		if want := id == "discord"; discards != want {
			t.Errorf("the revoker of %s discards: %v, want %v", id, discards, want)
		}
	}
	if _, ok := revokers["discord"]; !ok {
		t.Fatalf("revokers of %v, want discord", slices.Sorted(maps.Keys(revokers)))
	}
}

// What a provider that revokes must declare to be read.
func TestEveryRevokerOfTheBuildHasAConstructorAndTheAppItNeeds(t *testing.T) {
	for _, p := range providers {
		if p.Revoker == nil {
			continue
		}
		if p.Revoker.New == nil {
			t.Errorf("service %q declares a revoker without a constructor", p.Service.ID)
		}
		if p.Revoker.NeedsApp && p.OAuth2 == nil {
			t.Errorf("service %q declares a revoker that needs its app and no OAuth2 client, so the app has no prefix", p.Service.ID)
		}
	}
}
