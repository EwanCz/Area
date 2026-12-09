package github

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// The secret and body of the example in GitHub's "Validating webhook
// deliveries"; the digest is the one openssl computes for them.
const (
	docSecret    = "It's a Secret to Everybody"
	docBody      = "Hello, World!"
	docSignature = "sha256=757107ea0eb2509fc211221cce984b8a37570b6d7586c22c46f4379c8b043e17"
)

func TestVerifyAcceptsTheSignatureOfTheGitHubDocumentation(t *testing.T) {
	header := http.Header{}
	header.Set("X-Hub-Signature-256", docSignature)
	if err := NewReceiver(docSecret).Verify(header, []byte(docBody)); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRefusesAWrongSignature(t *testing.T) {
	tests := map[string]struct{ secret, signature, body string }{
		"no header":                  {docSecret, "", docBody},
		"no prefix":                  {docSecret, strings.TrimPrefix(docSignature, "sha256="), docBody},
		"sha1 prefix":                {docSecret, "sha1=" + strings.TrimPrefix(docSignature, "sha256="), docBody},
		"not hexadecimal":            {docSecret, "sha256=zz", docBody},
		"truncated":                  {docSecret, docSignature[:len(docSignature)-2], docBody},
		"empty digest":               {docSecret, "sha256=", docBody},
		"body changed by one byte":   {docSecret, docSignature, docBody + " "},
		"signed with another secret": {"another secret", docSignature, docBody},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			header := http.Header{}
			header.Set("X-Hub-Signature-256", tt.signature)
			if err := NewReceiver(tt.secret).Verify(header, []byte(tt.body)); err == nil {
				t.Fatal("Verify accepted it")
			}
		})
	}
}

const (
	opened = `{"action":"opened","number":7,"installation":{"id":42},"repository":{"full_name":"EwanCz/Area"},` +
		`"pull_request":{"id":1001,"title":"Add hooks","user":{"login":"octocat"},"base":{"ref":"main"}}}`
)

func headers(event string) http.Header {
	header := http.Header{}
	header.Set("X-GitHub-Event", event)
	return header
}

func TestParseReadsAnOpenedPullRequest(t *testing.T) {
	got, err := NewReceiver("s").Parse(headers("pull_request"), []byte(opened))
	if err != nil {
		t.Fatal(err)
	}
	want := webhook.Delivery{
		Subscription: "42",
		ID:           "1001",
		Type:         "github.pull_request_opened",
		Data: node.Values{
			"repository": "EwanCz/Area", "number": 7.0, "title": "Add hooks", "author": "octocat", "base_branch": "main",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("delivery = %#v, want %#v", got, want)
	}
}

func TestParseIgnoresWhatFiresNoTrigger(t *testing.T) {
	tests := map[string]struct{ event, body string }{
		"ping":                  {"ping", `{"zen":"Design for failure."}`},
		"installation":          {"installation", `{"action":"created","installation":{"id":42}}`},
		"a closed pull request": {"pull_request", strings.Replace(opened, `"opened"`, `"closed"`, 1)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := NewReceiver("s").Parse(headers(tt.event), []byte(tt.body)); !errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want ErrIgnored", err)
			}
		})
	}
}

func TestParseRefusesWhatItCannotRead(t *testing.T) {
	tests := map[string]struct{ event, body string }{
		"form encoded ping":    {"ping", "payload=%7B%7D"},
		"empty body":           {"pull_request", ""},
		"no event header":      {"", opened},
		"no pull request id":   {"pull_request", strings.Replace(opened, `"id":1001,`, "", 1)},
		"wrong type of member": {"pull_request", strings.Replace(opened, `"number":7`, `"number":"7"`, 1)},
		"an issue sent as a pull request": {"pull_request",
			`{"action":"opened","installation":{"id":42},"repository":{"full_name":"a/b"},"issue":{"number":1}}`},
		"no installation": {"pull_request", strings.Replace(opened, `"installation":{"id":42},`, "", 1)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := NewReceiver("s").Parse(headers(tt.event), []byte(tt.body))
			if err == nil || errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want a refusal", err)
			}
		})
	}
}

// GitHub does not sign X-GitHub-Delivery: an occurrence is identified by what the
// signed body says, so the header can be anything.
func TestParseGivesTheSameIDWhateverTheDeliveryHeader(t *testing.T) {
	var ids []string
	for _, delivery := range []string{"72d3162e-cc78-11e3-81ab-4c9367dc0958", "another", ""} {
		header := headers("pull_request")
		header.Set("X-GitHub-Delivery", delivery)
		got, err := NewReceiver("s").Parse(header, []byte(opened))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, got.ID)
	}
	if ids[0] != "1001" || ids[1] != ids[0] || ids[2] != ids[0] {
		t.Fatalf("ids = %v, want 1001 every time", ids)
	}
}
