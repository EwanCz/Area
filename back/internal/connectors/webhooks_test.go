package connectors

import "testing"

func TestReceiversNeedASecret(t *testing.T) {
	none := Receivers(func(string) string { return "" })
	if len(none) != 0 {
		t.Fatalf("receivers without any secret = %v, want none", none)
	}
	configured := Receivers(func(name string) string {
		if name == "GITHUB_WEBHOOK_SECRET" {
			return "s"
		}
		return ""
	})
	if _, ok := configured["github"]; !ok || len(configured) != 1 {
		t.Fatalf("receivers = %v, want github only", configured)
	}
}
