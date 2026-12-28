package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/webhook"
)

// A trigger the engine or the event fan-out reaches through package node only.
var _ node.Rechecker = IssueOpened{}

// issuePayload is testdata/issues_opened.json, the payload GitHub documents for
// an opened issue, after change edited the decoded object.
func issuePayload(t *testing.T, change func(payload, issue map[string]any)) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/issues_opened.json")
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(b, &payload); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(payload, payload["issue"].(map[string]any))
	}
	out, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func parseIssueEvent(t *testing.T, body []byte) (webhook.Delivery, error) {
	t.Helper()
	return NewReceiver("s").Parse(headers("issues"), body)
}

// The values are those of the fixture, read in the file: issue 1, id
// 444500041, of Codertocat/Hello-World, under installation 1, with one label.
func TestParseReadsTheFixtureOfAnOpenedIssue(t *testing.T) {
	got, err := parseIssueEvent(t, issuePayload(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := webhook.Delivery{
		Subscription: "1",
		Resource:     "186853002", // repository.id of the fixture
		ID:           "issue:444500041",
		Type:         "github.issue_opened",
		Data: node.Values{
			"repository": "Codertocat/Hello-World",
			"number":     1.0,
			"title":      "Spelling error in the README file",
			"author":     "Codertocat",
			"url":        "https://github.com/Codertocat/Hello-World/issues/1",
			"labels":     "bug",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("delivery = %#v, want %#v", got, want)
	}
}

func TestTheLabelsOfAnIssueAreTheirNamesJoinedByACommaAndASpace(t *testing.T) {
	label := func(name any) map[string]any { return map[string]any{"id": 1, "name": name} }
	many := make([]any, 100)
	names := make([]string, 100)
	for i := range many {
		names[i] = fmt.Sprintf("label-%d", i)
		many[i] = label(names[i])
	}
	tests := map[string]struct {
		labels any
		want   string
	}{
		"one":              {[]any{label("bug")}, "bug"},
		"two":              {[]any{label("bug"), label("help wanted")}, "bug, help wanted"},
		"none":             {[]any{}, ""},
		"null":             {nil, ""},
		"a label of 100":   {many, strings.Join(names, ", ")},
		"a nameless label": {[]any{label(nil), label("bug"), label("")}, "bug"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := parseIssueEvent(t, issuePayload(t, func(_, issue map[string]any) { issue["labels"] = tt.labels }))
			if err != nil {
				t.Fatal(err)
			}
			if got.Data["labels"] != tt.want {
				t.Errorf("labels = %q, want %q", got.Data["labels"], tt.want)
			}
		})
	}
	t.Run("absent", func(t *testing.T) {
		got, err := parseIssueEvent(t, issuePayload(t, func(_, issue map[string]any) { delete(issue, "labels") }))
		if err != nil || got.Data["labels"] != "" {
			t.Errorf("labels = %#v, %v; want an empty text", got.Data["labels"], err)
		}
	})
}

// Only "opened" starts the trigger: an issue edited, closed or labeled was
// already counted when it was opened.
func TestParseIgnoresEveryOtherActionOfTheIssue(t *testing.T) {
	for _, action := range []string{"edited", "closed", "reopened", "deleted", "transferred", "labeled", "unlabeled", "assigned", "locked", "pinned", "milestoned", ""} {
		t.Run(action, func(t *testing.T) {
			body := issuePayload(t, func(payload, _ map[string]any) { payload["action"] = action })
			if _, err := parseIssueEvent(t, body); !errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want ErrIgnored", err)
			}
		})
	}
}

// GitHub's API shows a pull request as an issue; the trigger of an opened issue
// never starts for one, whatever the shape of the member.
func TestParseIgnoresAPullRequestSeenAsAnIssue(t *testing.T) {
	for name, member := range map[string]any{
		"with its address": map[string]any{"url": "https://api.github.com/repos/Codertocat/Hello-World/pulls/1"},
		"empty object":     map[string]any{},
	} {
		t.Run(name, func(t *testing.T) {
			body := issuePayload(t, func(_, issue map[string]any) { issue["pull_request"] = member })
			if _, err := parseIssueEvent(t, body); !errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want ErrIgnored", err)
			}
		})
	}
	t.Run("null is an issue", func(t *testing.T) {
		body := issuePayload(t, func(_, issue map[string]any) { issue["pull_request"] = nil })
		if _, err := parseIssueEvent(t, body); err != nil {
			t.Fatalf("error = %v, want the issue read", err)
		}
	})
}

// absent marks a member to remove from the payload.
var absent = new(struct{})

func TestParseRefusesAnIssuePayloadItCannotRead(t *testing.T) {
	// edit sets the member at path, or removes it when value is absent.
	edit := func(value any, path ...string) func(payload, issue map[string]any) {
		return func(payload, _ map[string]any) {
			m := payload
			for _, p := range path[:len(path)-1] {
				m = m[p].(map[string]any)
			}
			if value == absent {
				delete(m, path[len(path)-1])
				return
			}
			m[path[len(path)-1]] = value
		}
	}
	without := func(path ...string) func(payload, issue map[string]any) { return edit(absent, path...) }
	set := edit
	tests := map[string]func(payload, issue map[string]any){
		"no issue id":          without("issue", "id"),
		"an issue id 0":        set(0, "issue", "id"),
		"an issue id -1":       set(-1, "issue", "id"),
		"no installation":      without("installation"),
		"an installation id 0": set(0, "installation", "id"),
		"no number":            without("issue", "number"),
		"a number 0":           set(0, "issue", "number"),
		"a number as text":     set("1", "issue", "number"),
		"no repository id":     without("repository", "id"),
		"a repository id 0":    set(0, "repository", "id"),
		"a repository id -1":   set(-1, "repository", "id"),
		"no full_name":         without("repository", "full_name"),
		"no author":            without("issue", "user", "login"),
		"no html_url":          without("issue", "html_url"),
		"no issue":             without("issue"),
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := parseIssueEvent(t, issuePayload(t, change))
			if err == nil || errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want a refusal", err)
			}
		})
	}
	for name, body := range map[string]string{"an empty body": "", "form encoded": "payload=%7B%7D", "a list": "[]"} {
		t.Run(name, func(t *testing.T) {
			_, err := parseIssueEvent(t, []byte(body))
			if err == nil || errors.Is(err, webhook.ErrIgnored) {
				t.Fatalf("error = %v, want a refusal", err)
			}
		})
	}
}

// A title is copied: GitHub forbids an empty one, but a delivery is not refused
// for a value that is only passed on, as for a pull request.
func TestParseCopiesTheTitleAsItIs(t *testing.T) {
	for name, title := range map[string]string{"empty": "", "of 10,000 characters": strings.Repeat("é", 10000), "with a reference": "{{ trigger.url }}"} {
		t.Run(name, func(t *testing.T) {
			got, err := parseIssueEvent(t, issuePayload(t, func(_, issue map[string]any) { issue["title"] = title }))
			if err != nil || got.Data["title"] != title {
				t.Fatalf("title = %q, %v; want it copied", got.Data["title"], err)
			}
		})
	}
}

// GitHub does not sign X-GitHub-Delivery: an occurrence is identified by what
// the signed body says, so the header can be anything.
func TestParseGivesTheSameIDToAnIssueWhateverTheDeliveryHeader(t *testing.T) {
	var ids []string
	for _, delivery := range []string{"72d3162e-cc78-11e3-81ab-4c9367dc0958", "another", ""} {
		header := headers("issues")
		header.Set("X-GitHub-Delivery", delivery)
		got, err := NewReceiver("s").Parse(header, issuePayload(t, nil))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, got.ID)
	}
	if ids[0] != "issue:444500041" || ids[1] != ids[0] || ids[2] != ids[0] {
		t.Fatalf("ids = %v, want issue:444500041 every time", ids)
	}
}

// An event is identified by its installation and its id alone, whatever its
// type: a pull request and an issue of the same number must be two events.
func TestAnIssueAndAPullRequestOfTheSameNumberHaveTwoIDs(t *testing.T) {
	pr, err := NewReceiver("s").Parse(headers("pull_request"), []byte(opened))
	if err != nil {
		t.Fatal(err)
	}
	issue, err := parseIssueEvent(t, issuePayload(t, func(_, issue map[string]any) { issue["id"] = 1001 }))
	if err != nil {
		t.Fatal(err)
	}
	if pr.ID == issue.ID {
		t.Fatalf("a pull request and an issue of id 1001 share the event id %q", pr.ID)
	}
}

// A key published but not declared cannot be referenced at save time; a key
// declared but not published resolves to nothing when the workflow runs.
func TestTheEventOfAnOpenedIssuePublishesTheKeysOfItsTrigger(t *testing.T) {
	got, err := parseIssueEvent(t, issuePayload(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	def := IssueOpened{}.Definition()
	if got.Type != def.Type {
		t.Errorf("event type = %q, trigger type = %q", got.Type, def.Type)
	}
	published := slices.Sorted(maps.Keys(got.Data))
	if declared := slices.Sorted(slices.Values(def.Keys)); !slices.Equal(published, declared) {
		t.Fatalf("published %v, declared %v", published, declared)
	}
}

func TestAnOpenedIssueTriggerKeepsTheNodeContract(t *testing.T) {
	nodetest.Conformance(t, IssueOpened{})
}

// The repository is checked as for every trigger of the service.
func TestIssueOpenedValidatesItsRepository(t *testing.T) {
	for _, repository := range []string{"a/b", "EwanCz/Area", strings.Repeat("o", 39) + "/b", "a/" + strings.Repeat("n", 100)} {
		if errs := (IssueOpened{}).Validate(node.Values{"repository": repository}); errs != nil {
			t.Errorf("%q: errors = %v, want none", repository, errs)
		}
	}
	for _, repository := range []any{"", "EwanCz", "a/..", strings.Repeat("o", 40) + "/b", "a/" + strings.Repeat("n", 101), "{{ trigger.repository }}", 7.0} {
		errs := IssueOpened{}.Validate(node.Values{"repository": repository})
		if len(errs) != 1 || errs[0].Param != "repository" {
			t.Errorf("%v: errors = %v, want one error on repository", repository, errs)
		}
	}
}

func TestAnIssueTriggerIsNeverExecuted(t *testing.T) {
	if _, err := (IssueOpened{}).Execute(t.Context(), node.Input{}); err == nil {
		t.Fatal("Execute succeeded")
	}
}

// Watching is shared with the trigger of a pull request; the trigger of an
// issue reaches the same listings, as the user of the token.
func TestAnIssueTriggerWatchesTheRepositoryTheUserSees(t *testing.T) {
	srv, _ := fakeListings(t, account{{id: 1, login: "a", repos: []listedRepository{{ID: 5, FullName: "a/new-name"}}}})
	in := commentInput(srv, node.Values{"repository": "A/New-Name"})
	got, err := IssueOpened{baseURL: srv.URL}.Watch(t.Context(), in)
	if err != nil || got != (node.Watch{Subscription: "1", Resource: "5"}) {
		t.Fatalf("Watch = %+v, %v; want installation 1, repository 5", got, err)
	}
	if err := (IssueOpened{baseURL: srv.URL}).Recheck(t.Context(), in, got); err != nil {
		t.Fatalf("Recheck = %v, want nil", err)
	}

	in.Params = node.Values{"repository": "a/private"}
	if _, err := (IssueOpened{baseURL: srv.URL}).Watch(t.Context(), in); !errors.Is(err, node.ErrNotWatchable) {
		t.Fatalf("Watch of a repository the user cannot see: %v, want node.ErrNotWatchable", err)
	}
	if err := (IssueOpened{baseURL: srv.URL}).Recheck(t.Context(), in, node.Watch{Subscription: "1", Resource: "99"}); !errors.Is(err, node.ErrNotWatchable) {
		t.Fatalf("Recheck of a repository no longer visible: %v, want node.ErrNotWatchable", err)
	}
	// An answer of GitHub that is not a refusal is an error, not a refusal.
	failing, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	_, err = IssueOpened{baseURL: failing.URL}.Watch(t.Context(), commentInput(failing, node.Values{"repository": "a/b"}))
	var answer *APIError
	if err == nil || errors.Is(err, node.ErrNotWatchable) || !errors.As(err, &answer) || answer.Status != http.StatusBadGateway {
		t.Fatalf("Watch with GitHub down: %v, want an *APIError 502", err)
	}
}
