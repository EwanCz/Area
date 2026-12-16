package connectors

import (
	"maps"
	"slices"
	"testing"

	"github.com/EwanCz/Area/back/internal/httpclient"
)

func TestRevokersNeedTheWholeCredentialsOfTheirApp(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"nothing set", nil, []string{"gmail"}},
		{"no GitHub secret", map[string]string{"GITHUB_CLIENT_ID": "id"}, []string{"gmail"}},
		{"no GitHub id", map[string]string{"GITHUB_CLIENT_SECRET": "s"}, []string{"gmail"}},
		{"everything set", map[string]string{"GITHUB_CLIENT_ID": "id", "GITHUB_CLIENT_SECRET": "s"}, []string{"github", "gmail"}},
		{"no Discord secret", map[string]string{"DISCORD_CLIENT_ID": "id"}, []string{"gmail"}},
		{"Discord", map[string]string{"DISCORD_CLIENT_ID": "id", "DISCORD_CLIENT_SECRET": "s"}, []string{"discord", "gmail"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			revokers := Revokers(func(name string) string { return tt.env[name] }, httpclient.New(httpclient.Defaults))
			if got := slices.Sorted(maps.Keys(revokers)); !slices.Equal(got, tt.want) {
				t.Errorf("revokers of %v, want %v", got, tt.want)
			}
		})
	}
}
