package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// A trigger the engine or the event fan-out reaches through package node only.
var (
	_ node.Rechecker = Push{}
	_ node.Matcher   = Push{}
)

// readPush is testdata/push.json: the shape GitHub documents for a push, with
// the values of its pull request example, not a delivery captured from a real
// App.
func readPush(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/push.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// pushWith is the fixture with the first old replaced by new.
func pushWith(t *testing.T, old, new string) []byte {
	t.Helper()
	b := readPush(t)
	if !strings.Contains(b, old) {
		t.Fatalf("the fixture holds no %s", old)
	}
	return []byte(strings.Replace(b, old, new, 1))
}

// headCommitPattern matches the head_commit member of the fixture.
var headCommitPattern = regexp.MustCompile(`(?s)"head_commit": \{.*?\n  \},`)

// pushWithHeadMessage is the fixture whose head commit has message.
func pushWithHeadMessage(t *testing.T, message string) []byte {
	t.Helper()
	encoded, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	b := readPush(t)
	if !headCommitPattern.MatchString(b) {
		t.Fatal("the fixture holds no head_commit")
	}
	return []byte(headCommitPattern.ReplaceAllLiteralString(b, `"head_commit": {"message": `+string(encoded)+`},`))
}

// The values are those of the fixture, read in the file.
func TestParseReadsThePushOfTheFixture(t *testing.T) {
	got, err := NewReceiver("s").Parse(headers("push"), []byte(readPush(t)))
	if err != nil {
		t.Fatal(err)
	}
	want := webhook.Delivery{
		Subscription: "1",
		Resource:     "186853002",
		ID:           "186853002:refs/heads/release/1.0:9049f1265b7d61be4a8904a9a27120d2064dab3b@0d1a26e67d8f5eaf1f6ba5c57fc3c7d91ac0fd1c",
		Type:         "github.push",
		Data: node.Values{
			"repository":   "Codertocat/Hello-World",
			"branch":       "release/1.0",
			"pusher":       "Codertocat",
			"commit_count": 2.0,
			"head_message": "Update the README with new information.\n\nLong description.",
			"head_sha":     "0d1a26e67d8f5eaf1f6ba5c57fc3c7d91ac0fd1c",
			"compare_url":  "https://github.com/Codertocat/Hello-World/compare/9049f1265b7d...0d1a26e67d8f",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("delivery = %#v, want %#v", got, want)
	}
}

// A key published but not declared cannot be referenced at save time; a key
// declared but not published resolves to nothing when the workflow runs.
func TestThePushEventPublishesTheKeysOfItsTrigger(t *testing.T) {
	got, err := NewReceiver("s").Parse(headers("push"), []byte(readPush(t)))
	if err != nil {
		t.Fatal(err)
	}
	def := Push{}.Definition()
	if got.Type != def.Type {
		t.Errorf("event type = %q, trigger type = %q", got.Type, def.Type)
	}
	published := slices.Sorted(maps.Keys(got.Data))
	if declared := slices.Sorted(slices.Values(def.Keys)); !slices.Equal(published, declared) {
		t.Fatalf("published %v, declared %v", published, declared)
	}
}

// A push that deletes a branch and a push of a tag start nothing.
func TestParseIgnoresTheDeletionOfABranchAndATag(t *testing.T) {
	tests := map[string][]byte{
		"a deleted branch": pushWith(t, `"deleted": false`, `"deleted": true`),
		"a tag":            pushWith(t, `"refs/heads/release/1.0"`, `"refs/tags/v1.0"`),
		"a deleted tag":    bytes.Replace(pushWith(t, `"refs/heads/release/1.0"`, `"refs/tags/v1.0"`), []byte(`"deleted": false`), []byte(`"deleted": true`), 1),
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := NewReceiver("s").Parse(headers("push"), body); !errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want ErrIgnored", err)
			}
		})
	}
}

func TestParseRefusesAPushItCannotRead(t *testing.T) {
	tests := map[string][]byte{
		"no ref":             pushWith(t, `"ref": "refs/heads/release/1.0",`, ``),
		"an empty branch":    pushWith(t, `refs/heads/release/1.0`, `refs/heads/`),
		"no before":          pushWith(t, `"before": "9049f1265b7d61be4a8904a9a27120d2064dab3b",`, ``),
		"no after":           pushWith(t, `"after": "0d1a26e67d8f5eaf1f6ba5c57fc3c7d91ac0fd1c",`, ``),
		"no compare":         pushWith(t, `"compare": "https://github.com/Codertocat/Hello-World/compare/9049f1265b7d...0d1a26e67d8f",`, ``),
		"no installation":    pushWith(t, `"installation": {"id": 1,`, `"installation": {"idd": 1,`),
		"no repository id":   pushWith(t, `"id": 186853002,`, ``),
		"a repository id 0":  pushWith(t, `"id": 186853002,`, `"id": 0,`),
		"no full name":       pushWith(t, `"full_name": "Codertocat/Hello-World",`, ``),
		"no pusher":          pushWith(t, `"pusher": {"name": "Codertocat",`, `"pusher": {"nom": "Codertocat",`),
		"wrong type of ref":  pushWith(t, `"ref": "refs/heads/release/1.0"`, `"ref": 7`),
		"wrong type of list": pushWith(t, `"commits": [`, `"commits": {"a": [`),
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := NewReceiver("s").Parse(headers("push"), body)
			if err == nil || errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want a refusal", err)
			}
		})
	}
}

// A push with no new commit, such as a branch created on an existing commit,
// starts the trigger: its head_message is the one of the head commit, and
// empty when GitHub sends none.
func TestParseFiresOnAPushWithNoCommit(t *testing.T) {
	body := `{"ref":"refs/heads/main","before":"000","after":"abc","compare":"https://example.test/c","commits":[],"head_commit":null,` +
		`"installation":{"id":1},"repository":{"id":2,"full_name":"a/b"},"pusher":{"name":"octo"}}`
	got, err := NewReceiver("s").Parse(headers("push"), []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["commit_count"] != 0.0 || got.Data["head_message"] != "" {
		t.Fatalf("data = %#v, want commit_count 0 and an empty head_message", got.Data)
	}
}

// The message is cut at its bound, counted in characters.
func TestParseCutsAVeryLongCommitMessage(t *testing.T) {
	for name, tt := range map[string]struct{ runes, want int }{
		"one character under": {maxMessageRunes - 1, maxMessageRunes - 1},
		"the bound":           {maxMessageRunes, maxMessageRunes},
		"one character over":  {maxMessageRunes + 1, maxMessageRunes},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := NewReceiver("s").Parse(headers("push"), pushWithHeadMessage(t, strings.Repeat("é", tt.runes)))
			if err != nil {
				t.Fatal(err)
			}
			if n := len([]rune(got.Data["head_message"].(string))); n != tt.want {
				t.Fatalf("head_message holds %d characters, want %d", n, tt.want)
			}
		})
	}
}

// The text of a commit is chosen by a third party: PostgreSQL refuses U+0000.
func TestParseCleansU0000OfTheCommitMessage(t *testing.T) {
	got, err := NewReceiver("s").Parse(headers("push"), pushWithHeadMessage(t, "a\x00b"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Data["head_message"] != "a�b" || node.HasNUL(got.Data) {
		t.Fatalf("head_message = %q", got.Data["head_message"])
	}
}

// A branch name with a slash or a non-ASCII character is the branch, whole.
func TestParseKeepsTheNameOfTheBranchWhole(t *testing.T) {
	for _, branch := range []string{"feat/a/b", "fonctionnalité/été", "日本語", "v1.0", "refs/heads/x"} {
		t.Run(branch, func(t *testing.T) {
			got, err := NewReceiver("s").Parse(headers("push"), pushWith(t, `release/1.0`, branch))
			if err != nil {
				t.Fatal(err)
			}
			if got.Data["branch"] != branch {
				t.Fatalf("branch = %q, want %q", got.Data["branch"], branch)
			}
		})
	}
}

// GitHub gives a push no id: the occurrence is the repository, the reference and
// the commit the branch points at, whatever the unsigned header says, and
// never an id a pull request has.
func TestAPushIsIdentifiedByWhatTheSignedBodySays(t *testing.T) {
	id := func(body []byte, delivery string) string {
		t.Helper()
		header := headers("push")
		header.Set("X-GitHub-Delivery", delivery)
		got, err := NewReceiver("s").Parse(header, body)
		if err != nil {
			t.Fatal(err)
		}
		return got.ID
	}
	base := []byte(readPush(t))
	same := id(base, "72d3162e-cc78-11e3-81ab-4c9367dc0958")
	if id(base, "another") != same || id(base, "") != same {
		t.Error("the delivery header changed the id")
	}
	for name, other := range map[string][]byte{
		"another branch":     pushWith(t, `release/1.0`, `release/2.0`),
		"another commit":     pushWith(t, `"after": "0d1a`, `"after": "1d1a`),
		"another origin":     pushWith(t, `"before": "9049`, `"before": "1049`),
		"another repository": pushWith(t, `"id": 186853002,`, `"id": 186853003,`),
	} {
		if id(other, "x") == same {
			t.Errorf("%s has the id of the fixture", name)
		}
	}
}

func TestPushValidate(t *testing.T) {
	tests := map[string]struct {
		params node.Values
		want   []string // the parameters refused
	}{
		"a repository only":          {node.Values{"repository": "a/b"}, nil},
		"an empty branch":            {node.Values{"repository": "a/b", "branch": ""}, nil},
		"a branch":                   {node.Values{"repository": "a/b", "branch": "release/1.0"}, nil},
		"a branch of 255 characters": {node.Values{"repository": "a/b", "branch": strings.Repeat("é", maxBranchRunes)}, nil},
		"a branch of 256 characters": {node.Values{"repository": "a/b", "branch": strings.Repeat("é", maxBranchRunes+1)}, []string{"branch"}},
		"a branch that is a number":  {node.Values{"repository": "a/b", "branch": 7.0}, []string{"branch"}},
		"no repository":              {node.Values{"branch": "main"}, []string{"repository"}},
		"a repository that is a URL": {node.Values{"repository": "https://github.com/a/b"}, []string{"repository"}},
		"an undeclared parameter":    {node.Values{"repository": "a/b", "tag": "v1"}, []string{"tag"}},
		"nothing":                    {node.Values{}, []string{"repository"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, e := range (Push{}).Validate(tt.params) {
				got = append(got, e.Param)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("refused %v, want %v", got, tt.want)
			}
		})
	}
}

// The branch is compared exactly: no case folding, no prefix, no pattern.
func TestPushMatchesTheBranchExactly(t *testing.T) {
	tests := map[string]struct {
		params node.Values
		branch string
		want   bool
	}{
		"no branch chosen":             {node.Values{"repository": "a/b"}, "main", true},
		"an empty branch":              {node.Values{"branch": ""}, "main", true},
		"the same branch":              {node.Values{"branch": "main"}, "main", true},
		"another branch":               {node.Values{"branch": "main"}, "develop", false},
		"another case":                 {node.Values{"branch": "main"}, "Main", false},
		"a prefix":                     {node.Values{"branch": "release"}, "release/1.0", false},
		"a pattern is not interpreted": {node.Values{"branch": "release/*"}, "release/1.0", false},
		"a branch with a slash":        {node.Values{"branch": "release/1.0"}, "release/1.0", true},
		"a non-ASCII branch":           {node.Values{"branch": "été"}, "été", true},
		"the empty branch of a push":   {node.Values{"branch": "main"}, "", false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := (Push{}).Matches(tt.params, node.Values{"branch": tt.branch}); got != tt.want {
				t.Fatalf("Matches = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAPushTriggerIsNeverExecuted(t *testing.T) {
	if _, err := (Push{}).Execute(t.Context(), node.Input{}); err == nil {
		t.Fatal("Execute succeeded")
	}
}

// Watch and Recheck are those of the pull request trigger, tested in
// watch_test.go; this checks that a push is wired to them.
func TestPushWatchesTheRepositoryTheUserSees(t *testing.T) {
	srv, _ := fakeListings(t, account{{id: 12, login: "Octo-Org", repos: repos("Octo-Org", 5000, 3)}})
	in := commentInput(srv, node.Values{"repository": "octo-org/repo-1"})
	w, err := Push{baseURL: srv.URL}.Watch(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if want := (node.Watch{Subscription: "12", Resource: "5001"}); w != want {
		t.Fatalf("Watch = %+v, want %+v", w, want)
	}
	if err := (Push{baseURL: srv.URL}).Recheck(t.Context(), in, w); err != nil {
		t.Fatalf("Recheck = %v", err)
	}
	if _, err := (Push{baseURL: srv.URL}).Watch(t.Context(), commentInput(srv, node.Values{"repository": "octo-org/hidden"})); !errors.Is(err, node.ErrNotWatchable) {
		t.Fatalf("Watch of a repository the user cannot see = %v, want ErrNotWatchable", err)
	}
}
