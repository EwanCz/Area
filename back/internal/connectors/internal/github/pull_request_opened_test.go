package github

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/EwanCz/Area/back/internal/node"
)

// A trigger the engine or the event fan-out reaches through package node only.
var _ node.Watcher = PullRequestOpened{}

func TestValidateAcceptsARepositoryGitHubAllows(t *testing.T) {
	for _, repository := range []string{
		"a/b",
		"EwanCz/Area",
		"octo-org/hello.world_2",
		"a/.github",
		strings.Repeat("o", 39) + "/b",
		"a/" + strings.Repeat("n", 100),
	} {
		t.Run(repository, func(t *testing.T) {
			if errs := (PullRequestOpened{}).Validate(node.Values{"repository": repository}); errs != nil {
				t.Fatalf("errors = %v, want none", errs)
			}
		})
	}
}

func TestValidateRefusesWhatIsNotARepository(t *testing.T) {
	tests := map[string]node.Values{
		"missing":                   {},
		"empty":                     {"repository": ""},
		"null":                      {"repository": nil},
		"a number":                  {"repository": 7.0},
		"a boolean":                 {"repository": true},
		"an owner only":             {"repository": "EwanCz"},
		"no owner":                  {"repository": "/Area"},
		"no name":                   {"repository": "EwanCz/"},
		"three parts":               {"repository": "a/b/c"},
		"the name .":                {"repository": "a/."},
		"the name ..":               {"repository": "a/.."},
		"an owner starting with -":  {"repository": "-a/b"},
		"a space":                   {"repository": "a/b c"},
		"an owner of 40 characters": {"repository": strings.Repeat("o", 40) + "/b"},
		"a name of 101 characters":  {"repository": "a/" + strings.Repeat("n", 101)},
		"a URL":                     {"repository": "https://github.com/EwanCz/Area"},
		"a {{ }} reference":         {"repository": "{{ trigger.repository }}"},
	}
	for name, params := range tests {
		t.Run(name, func(t *testing.T) {
			errs := PullRequestOpened{}.Validate(params)
			if len(errs) != 1 || errs[0].Param != "repository" {
				t.Fatalf("errors = %v, want one error on repository", errs)
			}
		})
	}
}

func TestValidateRefusesAnUndeclaredParameter(t *testing.T) {
	errs := PullRequestOpened{}.Validate(node.Values{"repository": "a/b", "branch": "main"})
	if len(errs) != 1 || errs[0].Param != "branch" {
		t.Fatalf("errors = %v, want one error on branch", errs)
	}
}

func TestATriggerIsNeverExecuted(t *testing.T) {
	if _, err := (PullRequestOpened{}).Execute(t.Context(), node.Input{}); err == nil {
		t.Fatal("Execute succeeded")
	}
}

// A key published but not declared cannot be referenced at save time; a key
// declared but not published resolves to nothing when the workflow runs.
func TestTheEventOfAnOpenedPullRequestPublishesTheKeysOfItsTrigger(t *testing.T) {
	got, err := NewReceiver("s").Parse(headers("pull_request"), readFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	def := PullRequestOpened{}.Definition()
	if got.Type != def.Type {
		t.Errorf("event type = %q, trigger type = %q", got.Type, def.Type)
	}
	published := slices.Sorted(maps.Keys(got.Data))
	if declared := slices.Sorted(slices.Values(def.Keys)); !slices.Equal(published, declared) {
		t.Fatalf("published %v, declared %v", published, declared)
	}
}
