package connectors

import (
	"maps"
	"net/url"
	"slices"
	"testing"

	"golang.org/x/oauth2"
)

func TestOAuth2ConfigsNeedTheWholeCredentialsOfTheirApp(t *testing.T) {
	github := map[string]string{"GITHUB_CLIENT_ID": "id", "GITHUB_CLIENT_SECRET": "s"}
	gmail := map[string]string{"GMAIL_CLIENT_ID": "id", "GMAIL_CLIENT_SECRET": "s"}
	discord := map[string]string{"DISCORD_CLIENT_ID": "id", "DISCORD_CLIENT_SECRET": "s"}
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"nothing set", nil, nil},
		{"no GitHub secret", map[string]string{"GITHUB_CLIENT_ID": "id"}, nil},
		{"no Gmail id", map[string]string{"GMAIL_CLIENT_SECRET": "s"}, nil},
		{"GitHub", github, []string{"github"}},
		{"Gmail", gmail, []string{"gmail"}},
		{"no Discord secret", map[string]string{"DISCORD_CLIENT_ID": "id"}, nil},
		{"Discord", discord, []string{"discord"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configs := OAuth2Configs(func(name string) string { return tt.env[name] })
			if got := slices.Sorted(maps.Keys(configs)); !slices.Equal(got, tt.want) {
				t.Errorf("configs of %v, want %v", got, tt.want)
			}
			for service, c := range configs {
				if c.ClientID != "id" || c.ClientSecret != "s" || c.Endpoint.AuthStyle != oauth2.AuthStyleInParams {
					t.Errorf("config of %s = %+v, want its id and secret sent in the body", service, c)
				}
			}
		})
	}
}

// The address a user is sent to holds what each provider documents.
func TestOAuth2ConfigsAskEachProviderForWhatItsServiceNeeds(t *testing.T) {
	configs := OAuth2Configs(func(name string) string { return "the " + name })
	if got := configs["discord"].Endpoint.TokenURL; got != "https://discord.com/api/oauth2/token" {
		t.Errorf("discord: the code is exchanged at %s, want https://discord.com/api/oauth2/token", got)
	}
	for service, want := range map[string]struct {
		page  string
		query url.Values
	}{
		// The user picks a server and a channel there, and Discord answers the
		// exchange with the webhook of that channel.
		"discord": {"https://discord.com/oauth2/authorize", url.Values{
			"redirect_uri": {"the DISCORD_REDIRECT_URL"}, "scope": {"webhook.incoming"},
		}},
		"github": {"https://github.com/login/oauth/authorize", url.Values{"redirect_uri": {"the GITHUB_REDIRECT_URL"}}},
		"gmail": {"https://accounts.google.com/o/oauth2/auth", url.Values{
			"redirect_uri": {"the GMAIL_REDIRECT_URL"}, "access_type": {"offline"}, "prompt": {"consent"},
			"scope": {"https://www.googleapis.com/auth/gmail.send https://www.googleapis.com/auth/gmail.readonly"},
		}},
	} {
		u, err := url.Parse(configs[service].AuthCodeURL("the state"))
		if err != nil {
			t.Fatal(err)
		}
		got := u.Query()
		for name := range want.query {
			if got.Get(name) != want.query.Get(name) {
				t.Errorf("%s: %s = %q, want %q", service, name, got.Get(name), want.query.Get(name))
			}
		}
		if u.Scheme+"://"+u.Host+u.Path != want.page || got.Has("scope") != want.query.Has("scope") {
			t.Errorf("%s: users are sent to %s, want %s with the scopes %q", service, u, want.page, want.query.Get("scope"))
		}
	}
}
