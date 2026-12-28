package connectors

import (
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// fakeReceiver is what the constructor of a fake provider returns: it holds
// the secret it was given.
type fakeReceiver struct{ secret string }

func (*fakeReceiver) Verify(http.Header, []byte) error { return nil }
func (*fakeReceiver) Parse(http.Header, []byte) (webhook.Delivery, error) {
	return webhook.Delivery{}, webhook.ErrIgnored
}

func receiverProvider(service, prefix string) provider.Provider {
	p := oauth2Provider(service, prefix)
	p.Receiver = func(secret string) webhook.Receiver { return &fakeReceiver{secret} }
	return p
}

func TestReceiversOfProvidersFollowTheirDeclaration(t *testing.T) {
	list := []provider.Provider{
		fakeProvider(), // no Receiver, like core
		oauth2Provider("plain", "PLAIN"),
		receiverProvider("alpha", "ALPHA"),
		receiverProvider("beta", "BETA_APP"),
		receiverProvider("gamma", "GAMMA"),
	}
	var read []string
	getenv := func(name string) string {
		read = append(read, name)
		return map[string]string{
			"ALPHA_WEBHOOK_SECRET": "a-secret", "BETA_APP_WEBHOOK_SECRET": "b-secret",
			"PLAIN_WEBHOOK_SECRET": "stray", "GAMMA_CLIENT_SECRET": "stray",
		}[name]
	}
	receivers := receiversOf(list, getenv)
	if got, want := slices.Sorted(maps.Keys(receivers)), []string{"alpha", "beta"}; !slices.Equal(got, want) {
		t.Fatalf("receivers of %v, want %v", got, want)
	}
	if got := receivers["alpha"].(*fakeReceiver).secret; got != "a-secret" {
		t.Errorf("alpha got the secret %q, want its own", got)
	}
	if got := receivers["beta"].(*fakeReceiver).secret; got != "b-secret" {
		t.Errorf("beta got the secret %q, want its own", got)
	}
	// Only the variable of a provider that has a receiver is read.
	for _, name := range read {
		if !slices.Contains([]string{"ALPHA_WEBHOOK_SECRET", "BETA_APP_WEBHOOK_SECRET", "GAMMA_WEBHOOK_SECRET"}, name) {
			t.Errorf("read the variable %q, which no receiver names", name)
		}
	}
}

func TestReceiversOfProvidersNeedASecret(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"nothing set", nil, nil},
		{"set to the empty string", map[string]string{"ALPHA_WEBHOOK_SECRET": ""}, nil},
		{"the secret of the app is not the secret of the webhook", map[string]string{"ALPHA_CLIENT_SECRET": "s"}, nil},
		{"the secret of another service", map[string]string{"BETA_WEBHOOK_SECRET": "s"}, nil},
		{"set", map[string]string{"ALPHA_WEBHOOK_SECRET": "s"}, []string{"alpha"}},
	}
	list := []provider.Provider{receiverProvider("alpha", "ALPHA")}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			receivers := receiversOf(list, func(name string) string { return tt.env[name] })
			if got := slices.Sorted(maps.Keys(receivers)); !slices.Equal(got, tt.want) {
				t.Errorf("receivers of %v, want %v", got, tt.want)
			}
		})
	}
}

// A receiver is given the secret through the prefix of the OAuth2 client of
// its provider: without one, no variable names the secret, and none is read.
func TestAReceiverHasNoSecretWithoutAnOAuth2Prefix(t *testing.T) {
	p := receiverProvider("alpha", "ALPHA")
	p.OAuth2 = nil
	var read []string
	receivers := receiversOf([]provider.Provider{p}, func(name string) string { read = append(read, name); return "set" })
	if len(receivers) != 0 || len(read) != 0 {
		t.Errorf("receivers = %v after reading %v, want none and nothing read", receivers, read)
	}
}

func TestReceiversOfNoProviderIsEmpty(t *testing.T) {
	everythingSet := func(string) string { return "set" }
	for name, list := range map[string][]provider.Provider{"nil": nil, "empty": {}, "without a receiver": {fakeProvider(), oauth2Provider("plain", "PLAIN")}} {
		if receivers := receiversOf(list, everythingSet); receivers == nil || len(receivers) != 0 {
			t.Errorf("%s: receivers = %v, want an empty map", name, receivers)
		}
	}
}

// The name the setup guides and .env.example give for GitHub.
func TestTheGitHubReceiverReadsGITHUBWEBHOOKSECRET(t *testing.T) {
	var read []string
	receivers := Receivers(func(name string) string { read = append(read, name); return "s" })
	if _, ok := receivers["github"]; !ok || len(receivers) != 1 {
		t.Errorf("receivers = %v, want github only", receivers)
	}
	if want := []string{"GITHUB_WEBHOOK_SECRET"}; !slices.Equal(read, want) {
		t.Errorf("read %v, want %v", read, want)
	}
}

func TestEveryReceiverOfTheBuildHasAConstructorAndAPrefix(t *testing.T) {
	for _, p := range providers {
		if p.Receiver != nil && p.OAuth2 == nil {
			t.Errorf("service %q declares a receiver and no OAuth2 client, so its secret has no prefix", p.Service.ID)
		}
	}
}
