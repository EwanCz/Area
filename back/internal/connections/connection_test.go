package connections_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/connections"
)

func TestBlocksNamesEachServiceMissingOrBroken(t *testing.T) {
	t.Parallel()
	reason := "provider.refused"
	github := connections.Connection{Service: "github"}
	brokenGmail := connections.Connection{Service: "gmail", BrokenReason: &reason}
	tests := []struct {
		name      string
		connected []connections.Connection
		services  []string
		want      []connections.Block
	}{
		{"no service needed, nothing connected", nil, nil, nil},
		{"no service needed, a broken connection", []connections.Connection{brokenGmail}, nil, nil},
		{"a connected service", []connections.Connection{github}, []string{"github"}, nil},
		{"a missing service", nil, []string{"github"}, []connections.Block{{Service: "github", Reason: "connection.missing"}}},
		{"a broken service", []connections.Connection{brokenGmail}, []string{"gmail"},
			[]connections.Block{{Service: "gmail", Reason: "connection.broken"}}},
		{"one of each", []connections.Connection{github, brokenGmail}, []string{"discord", "github", "gmail"},
			[]connections.Block{{Service: "discord", Reason: "connection.missing"}, {Service: "gmail", Reason: "connection.broken"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := connections.Blocks(tt.connected, tt.services); !slices.Equal(got, tt.want) {
				t.Errorf("Blocks() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAConnectionIsEncodedWithoutItsTokens(t *testing.T) {
	t.Parallel()
	refresh := "refresh-secret"
	body, err := json.Marshal(connections.Connection{Service: "github", AccessToken: "access-secret", RefreshToken: &refresh})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "secret") {
		t.Errorf("a connection is encoded as %s, with a token", body)
	}
}
