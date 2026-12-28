package provider

import "testing"

func TestEnvAppNeedsTheIdAndTheSecretOfTheApp(t *testing.T) {
	tests := []struct {
		name       string
		prefix     string
		vars       map[string]string
		id, secret string
		wantOK     bool
	}{
		{"both set", "GITHUB", map[string]string{"GITHUB_CLIENT_ID": "id", "GITHUB_CLIENT_SECRET": "s"}, "id", "s", true},
		{"id only", "GITHUB", map[string]string{"GITHUB_CLIENT_ID": "id"}, "id", "", false},
		{"secret only", "GMAIL", map[string]string{"GMAIL_CLIENT_SECRET": "s"}, "", "s", false},
		{"nothing set", "DISCORD", nil, "", "", false},
		{"set to the empty string", "DISCORD", map[string]string{"DISCORD_CLIENT_ID": "", "DISCORD_CLIENT_SECRET": ""}, "", "", false},
		{"another app is not read", "GMAIL", map[string]string{"GITHUB_CLIENT_ID": "id", "GITHUB_CLIENT_SECRET": "s"}, "", "", false},
		// An empty prefix would read _CLIENT_ID, a name no app owns.
		{"no prefix", "", map[string]string{"_CLIENT_ID": "id", "_CLIENT_SECRET": "s"}, "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var read []string
			env := Env(func(name string) string {
				read = append(read, name)
				return tt.vars[name]
			})
			id, secret, ok := env.App(tt.prefix)
			if id != tt.id || secret != tt.secret || ok != tt.wantOK {
				t.Errorf("App(%q) = %q, %q, %v; want %q, %q, %v", tt.prefix, id, secret, ok, tt.id, tt.secret, tt.wantOK)
			}
			for _, name := range read {
				if name != tt.prefix+"_CLIENT_ID" && name != tt.prefix+"_CLIENT_SECRET" {
					t.Errorf("App(%q) read the variable %q, want only its id and its secret", tt.prefix, name)
				}
			}
			if tt.prefix == "" && len(read) != 0 {
				t.Errorf("App(\"\") read %v, want no variable", read)
			}
		})
	}
}

func TestEnvWebhookSecretReadsTheSecretOfTheService(t *testing.T) {
	tests := []struct {
		name       string
		prefix     string
		vars       map[string]string
		wantSecret string
		wantOK     bool
	}{
		{"set", "GITHUB", map[string]string{"GITHUB_WEBHOOK_SECRET": "s"}, "s", true},
		{"nothing set", "GITHUB", nil, "", false},
		{"set to the empty string", "GITHUB", map[string]string{"GITHUB_WEBHOOK_SECRET": ""}, "", false},
		{"the secret of another service is not read", "GMAIL", map[string]string{"GITHUB_WEBHOOK_SECRET": "s"}, "", false},
		{"the app of the service is not its webhook", "GITHUB", map[string]string{"GITHUB_CLIENT_SECRET": "s"}, "", false},
		// An empty prefix would read _WEBHOOK_SECRET, a name no service owns.
		{"no prefix", "", map[string]string{"_WEBHOOK_SECRET": "s"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var read []string
			env := Env(func(name string) string {
				read = append(read, name)
				return tt.vars[name]
			})
			secret, ok := env.WebhookSecret(tt.prefix)
			if secret != tt.wantSecret || ok != tt.wantOK {
				t.Errorf("WebhookSecret(%q) = %q, %v; want %q, %v", tt.prefix, secret, ok, tt.wantSecret, tt.wantOK)
			}
			for _, name := range read {
				if name != tt.prefix+"_WEBHOOK_SECRET" || tt.prefix == "" {
					t.Errorf("WebhookSecret(%q) read the variable %q, want only its webhook secret", tt.prefix, name)
				}
			}
		})
	}
}
