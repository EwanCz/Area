package connectors

import (
	"maps"
	"regexp"
	"slices"
	"testing"

	"golang.org/x/oauth2"

	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
	"github.com/EwanCz/Area/back/internal/node"
)

func oauth2Provider(service, prefix string) provider.Provider {
	return provider.Provider{
		Service: node.Service{ID: service, Name: service, Description: "Exists only in tests.", Auth: node.AuthOAuth2},
		OAuth2: &provider.OAuth2{
			Prefix:   prefix,
			Endpoint: oauth2.Endpoint{AuthURL: "https://" + service + ".example/authorize", TokenURL: "https://" + service + ".example/token", AuthStyle: oauth2.AuthStyleInHeader},
			Scopes:   []string{service + ".read"},
		},
	}
}

// The loop reads each provider's declaration, whatever the service: the fakes
// below are named by none of them.
func TestOAuth2ConfigsOfProvidersFollowTheirDeclaration(t *testing.T) {
	list := []provider.Provider{
		fakeProvider(), // no OAuth2, like core
		oauth2Provider("alpha", "ALPHA"),
		oauth2Provider("beta", "BETA_APP"),
	}
	var read []string
	getenv := func(name string) string {
		read = append(read, name)
		return map[string]string{
			"ALPHA_CLIENT_ID": "a-id", "ALPHA_CLIENT_SECRET": "a-secret", "ALPHA_REDIRECT_URL": "https://area.example/alpha",
			"BETA_APP_CLIENT_ID": "b-id", "BETA_APP_CLIENT_SECRET": "b-secret",
			"FAKE_CLIENT_ID": "stray", "FAKE_CLIENT_SECRET": "stray",
		}[name]
	}
	configs := oauth2Configs(list, getenv)
	if got, want := slices.Sorted(maps.Keys(configs)), []string{"alpha", "beta"}; !slices.Equal(got, want) {
		t.Fatalf("configs of %v, want %v", got, want)
	}
	alpha := configs["alpha"]
	want := oauth2.Config{
		ClientID: "a-id", ClientSecret: "a-secret", RedirectURL: "https://area.example/alpha", Scopes: []string{"alpha.read"},
		Endpoint: oauth2.Endpoint{AuthURL: "https://alpha.example/authorize", TokenURL: "https://alpha.example/token", AuthStyle: oauth2.AuthStyleInParams},
	}
	if alpha.ClientID != want.ClientID || alpha.ClientSecret != want.ClientSecret || alpha.RedirectURL != want.RedirectURL ||
		!slices.Equal(alpha.Scopes, want.Scopes) || alpha.Endpoint != want.Endpoint {
		t.Errorf("alpha = %+v, want %+v", alpha, want)
	}
	// A client with no redirect URL still exists: it refreshes tokens.
	if beta := configs["beta"]; beta.ClientID != "b-id" || beta.RedirectURL != "" {
		t.Errorf("beta = %+v, want its id and no redirect URL", beta)
	}
	// Only the variables of a declared prefix are read.
	for _, name := range read {
		if !slices.Contains([]string{
			"ALPHA_CLIENT_ID", "ALPHA_CLIENT_SECRET", "ALPHA_REDIRECT_URL",
			"BETA_APP_CLIENT_ID", "BETA_APP_CLIENT_SECRET", "BETA_APP_REDIRECT_URL",
		}, name) {
			t.Errorf("read the variable %q, which no OAuth2 declaration names", name)
		}
	}
}

func TestOAuth2ConfigsOfProvidersNeedTheWholeApp(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"nothing set", nil, nil},
		{"id only", map[string]string{"ALPHA_CLIENT_ID": "id"}, nil},
		{"secret only", map[string]string{"ALPHA_CLIENT_SECRET": "s"}, nil},
		{"empty id and secret", map[string]string{"ALPHA_CLIENT_ID": "", "ALPHA_CLIENT_SECRET": ""}, nil},
		{"redirect URL only", map[string]string{"ALPHA_REDIRECT_URL": "https://area.example"}, nil},
		{"the app of another service", map[string]string{"BETA_CLIENT_ID": "id", "BETA_CLIENT_SECRET": "s"}, nil},
		{"id and secret", map[string]string{"ALPHA_CLIENT_ID": "id", "ALPHA_CLIENT_SECRET": "s"}, []string{"alpha"}},
	}
	list := []provider.Provider{oauth2Provider("alpha", "ALPHA")}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configs := oauth2Configs(list, func(name string) string { return tt.env[name] })
			if got := slices.Sorted(maps.Keys(configs)); !slices.Equal(got, tt.want) {
				t.Errorf("configs of %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOAuth2ConfigsOfNoProviderIsEmpty(t *testing.T) {
	everythingSet := func(string) string { return "set" }
	for name, list := range map[string][]provider.Provider{"nil": nil, "empty": {}, "without OAuth2": {fakeProvider()}} {
		if configs := oauth2Configs(list, everythingSet); configs == nil || len(configs) != 0 {
			t.Errorf("%s: configs = %v, want an empty map", name, configs)
		}
	}
}

// A prefix shared by two services makes them share one app, and an empty or
// lowercase one names a variable no .env.example holds.
func TestEveryOAuth2ProviderOfTheBuildHasItsOwnPrefix(t *testing.T) {
	name := regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$`)
	seen := map[string]string{}
	for _, p := range providers {
		if (p.Service.Auth == node.AuthOAuth2) != (p.OAuth2 != nil) {
			t.Errorf("service %q has the auth mode %q and OAuth2 %+v, want an OAuth2 client exactly for node.AuthOAuth2", p.Service.ID, p.Service.Auth, p.OAuth2)
		}
		if p.OAuth2 == nil {
			continue
		}
		prefix := p.OAuth2.Prefix
		if !name.MatchString(prefix) {
			t.Errorf("service %q has the prefix %q, want capital letters, digits and underscores", p.Service.ID, prefix)
		}
		if other, ok := seen[prefix]; ok {
			t.Errorf("services %q and %q share the prefix %q", other, p.Service.ID, prefix)
		}
		seen[prefix] = p.Service.ID
	}
}
