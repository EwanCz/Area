package connectors

import (
	"maps"
	"slices"
	"testing"

	"golang.org/x/oauth2"
)

func TestOAuth2ConfigsNeedTheWholeCredentialsOfTheirApp(t *testing.T) {
	github := map[string]string{"GITHUB_CLIENT_ID": "id", "GITHUB_CLIENT_SECRET": "s"}
	gmail := map[string]string{"GMAIL_CLIENT_ID": "id", "GMAIL_CLIENT_SECRET": "s"}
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
