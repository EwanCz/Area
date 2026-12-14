package github

import (
	"errors"
	"net/http"
	"os"
	"reflect"
	"strconv"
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
	openedURL = "https://github.com/EwanCz/Area/pull/7"
	opened    = `{"action":"opened","number":7,"installation":{"id":42},"repository":{"id":6001,"full_name":"EwanCz/Area"},` +
		`"pull_request":{"id":1001,"title":"Add hooks","html_url":"` + openedURL + `","draft":false,` +
		`"user":{"login":"octocat"},"base":{"ref":"main"}}}`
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
		Resource:     "6001",
		ID:           "1001",
		Type:         "github.pull_request_opened",
		Data: node.Values{
			"repository": "EwanCz/Area", "number": 7.0, "title": "Add hooks", "author": "octocat", "base_branch": "main",
			"url": openedURL, "draft": false,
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
		"no html_url":     {"pull_request", strings.Replace(opened, `"html_url":"`+openedURL+`",`, "", 1)},
		// The repository id is what an enabled workflow watches: an event
		// without it could start none, or the wrong ones.
		"no repository id":   {"pull_request", strings.Replace(opened, `"id":6001,`, "", 1)},
		"a repository id 0":  {"pull_request", strings.Replace(opened, `"id":6001,`, `"id":0,`, 1)},
		"a repository id -1": {"pull_request", strings.Replace(opened, `"id":6001,`, `"id":-1,`, 1)},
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

// fixture is readFixture with every occurrence of old replaced by new.
func fixture(t *testing.T, old, new string) []byte {
	t.Helper()
	b := string(readFixture(t))
	if !strings.Contains(b, old) {
		t.Fatalf("the fixture holds no %s", old)
	}
	return []byte(strings.ReplaceAll(b, old, new))
}

// readFixture is testdata/pull_request_opened.json as GitHub documents it.
func readFixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/pull_request_opened.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The values are those of the fixture's pull_request, read in the file.
func TestParseReadsTheFixtureOfAnOpenedPullRequest(t *testing.T) {
	for name, draft := range map[string]bool{"ready": false, "draft": true} {
		t.Run(name, func(t *testing.T) {
			body := fixture(t, `"draft": false`, `"draft": `+strconv.FormatBool(draft))
			got, err := NewReceiver("s").Parse(headers("pull_request"), body)
			if err != nil {
				t.Fatal(err)
			}
			want := webhook.Delivery{
				Subscription: "1",
				Resource:     "186853002", // repository.id of the fixture
				ID:           "279147437",
				Type:         "github.pull_request_opened",
				Data: node.Values{
					"repository":  "Codertocat/Hello-World",
					"number":      2.0,
					"title":       "Update the README with new information.",
					"author":      "Codertocat",
					"base_branch": "master",
					"url":         "https://github.com/Codertocat/Hello-World/pull/2",
					"draft":       draft,
				},
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("delivery = %#v, want %#v", got, want)
			}
		})
	}
}

// Only "opened" starts the trigger: a draft made ready for review was already
// counted when it was opened.
func TestParseIgnoresEveryOtherActionOfThePullRequest(t *testing.T) {
	for _, action := range []string{"closed", "edited", "synchronize", "reopened", "ready_for_review", "converted_to_draft"} {
		t.Run(action, func(t *testing.T) {
			body := fixture(t, `"action": "opened"`, `"action": "`+action+`"`)
			if _, err := NewReceiver("s").Parse(headers("pull_request"), body); !errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want ErrIgnored", err)
			}
		})
	}
}
