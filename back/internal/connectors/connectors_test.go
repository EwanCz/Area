package connectors

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/workflows"
)

func TestEveryRegisteredNodeKeepsTheContract(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range r.Nodes() {
		t.Run(n.Definition().Type, func(t *testing.T) { nodetest.Conformance(t, n) })
	}
}

func TestRegistryHoldsTheCondition(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("core.condition")
	if err != nil {
		t.Fatal(err)
	}
	if got := n.Definition().Service(); got != "core" {
		t.Errorf("service = %q, want core", got)
	}
	if _, ok := r.Service("core"); !ok {
		t.Error("the service core is not registered")
	}
}

// A user connects Discord from the services screen, which lists the services
// of about.json that ask for an account.
func TestRegistryListsDiscordAsAnOAuth2Service(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	s, ok := r.Service("discord")
	if !ok || s.Auth != node.AuthOAuth2 || s.Name != "Discord" || s.Description == "" {
		t.Errorf("Service(discord) = %+v, %v; want Discord, with a description, connected with OAuth2", s, ok)
	}
}

func TestRegistryHoldsTheGmailReaction(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("gmail.send_email")
	if err != nil {
		t.Fatal(err)
	}
	if d := n.Definition(); d.Kind != node.KindReaction || d.Service() != "gmail" {
		t.Errorf("gmail.send_email is a %s of %q, want a reaction of gmail", d.Kind, d.Service())
	}
}

// The reaction posts in the channel of the connection: it takes the text only,
// and publishes the address of the message.
func TestRegistryHoldsTheDiscordReaction(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("discord.post_message")
	if err != nil {
		t.Fatal(err)
	}
	d := n.Definition()
	if d.Kind != node.KindReaction || d.Service() != "discord" {
		t.Errorf("discord.post_message is a %s of %q, want a reaction of discord", d.Kind, d.Service())
	}
	if len(d.Params) != 1 || d.Params[0].Name != "text" || !d.Params[0].Required || !slices.Equal(d.Keys, []string{"message_url"}) {
		t.Errorf("params %+v, keys %v; want the required text, and message_url", d.Params, d.Keys)
	}
}

// A service users connect but that is not registered is missing from
// about.json, so no client offers to connect it, and the reverse offers one
// that always fails.
func TestTheServicesUsersConnectAreTheOnesRegisteredWithOAuth2(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	var registered []string
	for _, s := range r.Services() {
		if s.Auth == node.AuthOAuth2 {
			registered = append(registered, s.ID)
		}
	}
	everythingSet := func(string) string { return "set" }
	connectable := slices.Sorted(maps.Keys(OAuth2Configs(everythingSet)))
	if len(registered) == 0 || !slices.Equal(registered, connectable) {
		t.Errorf("registered with OAuth2: %v, connectable: %v, want the same services", registered, connectable)
	}
}

// openedKeys are the keys the issue asks the trigger of an opened pull request
// to publish, with repository and draft added for the reactions after it.
var openedKeys = []string{"author", "base_branch", "draft", "number", "repository", "title", "url"}

// What about.json shows the clients for the trigger of the MVP workflow.
func TestRegistryHoldsTheTriggerOfAnOpenedPullRequest(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("github.pull_request_opened")
	if err != nil {
		t.Fatal(err)
	}
	d := n.Definition()
	if d.Service() != "github" || d.Kind != node.KindAction || d.Detection != node.DetectionWebhook {
		t.Errorf("service %q, kind %q, detection %q; want github, action, webhook", d.Service(), d.Kind, d.Detection)
	}
	if len(d.Params) != 1 || d.Params[0].Name != "repository" || d.Params[0].Type != node.TypeString || !d.Params[0].Required {
		t.Errorf("params = %+v, want only a required string repository", d.Params)
	}
	if got := slices.Sorted(slices.Values(d.Keys)); !slices.Equal(got, openedKeys) {
		t.Errorf("keys = %v, want %v", got, openedKeys)
	}
	if _, ok := n.(node.Watcher); !ok {
		t.Error("the trigger does not check the repository an enabled workflow watches")
	}
}

// A workflow is saved only when its references name keys the trigger
// publishes. The registry of this build gets the reaction of the tests, whose
// one parameter takes any text, so every key is tried in it.
func TestAWorkflowReferencesTheKeysOfAnOpenedPullRequest(t *testing.T) {
	fake := node.Service{ID: "fake", Name: "Fake", Description: "Exists only in tests.", Auth: node.AuthNone}
	r, err := node.NewRegistry(append(slices.Clone(services), fake), append(slices.Clone(nodes), nodetest.Reaction("send")))
	if err != nil {
		t.Fatal(err)
	}
	definition := func(to string) workflows.Definition {
		return workflows.Definition{
			Trigger: workflows.Step{ID: "trigger", Type: "github.pull_request_opened", Params: map[string]any{"repository": "EwanCz/Area"}},
			Reactions: []workflows.Step{
				{ID: "node_1", Type: "fake.send", Params: map[string]any{"to": to}},
			},
		}
	}
	for _, key := range openedKeys {
		if problems := workflows.Validate(definition("{{ trigger."+key+" }}"), r); problems != nil {
			t.Errorf("{{ trigger.%s }}: problems = %v, want none", key, problems)
		}
	}
	problems := workflows.Validate(definition("{{ trigger.body }}"), r)
	if len(problems) != 1 || problems[0].Step != "node_1" || problems[0].Param != "to" {
		t.Fatalf("{{ trigger.body }}: problems = %v, want one on node_1.to", problems)
	}
}

// issueKeys are the keys the issue asks the trigger of an opened issue to
// publish, with repository added for the reactions after it.
var issueKeys = []string{"author", "labels", "number", "repository", "title", "url"}

// What about.json shows the clients for the trigger of an opened issue.
func TestRegistryHoldsTheTriggerOfAnOpenedIssue(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("github.issue_opened")
	if err != nil {
		t.Fatal(err)
	}
	d := n.Definition()
	if d.Service() != "github" || d.Kind != node.KindAction || d.Detection != node.DetectionWebhook {
		t.Errorf("service %q, kind %q, detection %q; want github, action, webhook", d.Service(), d.Kind, d.Detection)
	}
	if len(d.Params) != 1 || d.Params[0].Name != "repository" || d.Params[0].Type != node.TypeString || !d.Params[0].Required {
		t.Errorf("params = %+v, want only a required string repository", d.Params)
	}
	if got := slices.Sorted(slices.Values(d.Keys)); !slices.Equal(got, issueKeys) {
		t.Errorf("keys = %v, want %v", got, issueKeys)
	}
	if _, ok := n.(node.Rechecker); !ok {
		t.Error("the trigger does not check again the repository an enabled workflow watches")
	}
}

// A workflow is saved only when its references name keys the trigger
// publishes.
func TestAWorkflowReferencesTheKeysOfAnOpenedIssue(t *testing.T) {
	fake := node.Service{ID: "fake", Name: "Fake", Description: "Exists only in tests.", Auth: node.AuthNone}
	r, err := node.NewRegistry(append(slices.Clone(services), fake), append(slices.Clone(nodes), nodetest.Reaction("send")))
	if err != nil {
		t.Fatal(err)
	}
	definition := func(to string) workflows.Definition {
		return workflows.Definition{
			Trigger: workflows.Step{ID: "trigger", Type: "github.issue_opened", Params: map[string]any{"repository": "EwanCz/Area"}},
			Reactions: []workflows.Step{
				{ID: "node_1", Type: "fake.send", Params: map[string]any{"to": to}},
			},
		}
	}
	for _, key := range issueKeys {
		if problems := workflows.Validate(definition("{{ trigger."+key+" }}"), r); problems != nil {
			t.Errorf("{{ trigger.%s }}: problems = %v, want none", key, problems)
		}
	}
	for _, key := range []string{"body", "base_branch", "draft"} { // the keys of a pull request, or of no trigger
		problems := workflows.Validate(definition("{{ trigger."+key+" }}"), r)
		if len(problems) != 1 || problems[0].Step != "node_1" || problems[0].Param != "to" {
			t.Errorf("{{ trigger.%s }}: problems = %v, want one on node_1.to", key, problems)
		}
	}
	if problems := workflows.Validate(definition("EwanCz/.."), r); problems != nil {
		t.Errorf("a literal text: problems = %v, want none", problems)
	}
	bad := definition("x")
	bad.Trigger.Params["repository"] = "EwanCz/.."
	if problems := workflows.Validate(bad, r); len(problems) != 1 || problems[0].Step != "trigger" || problems[0].Param != "repository" {
		t.Errorf("EwanCz/..: problems = %v, want one on trigger.repository", problems)
	}
}

// What about.json shows the clients for the reaction of the MVP workflow, and
// how that workflow wires it to its trigger.
func TestAWorkflowCommentsOnTheOpenedPullRequest(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("github.comment_pull_request")
	if err != nil {
		t.Fatal(err)
	}
	d := n.Definition()
	var params []string
	for _, p := range d.Params {
		params = append(params, fmt.Sprintf("%s %s %v", p.Name, p.Type, p.Required))
	}
	want := []string{"repository string true", "number number true", "text string true"}
	if d.Service() != "github" || d.Kind != node.KindReaction || !slices.Equal(params, want) {
		t.Errorf("service %q, kind %q, params %v; want a github reaction with the params %v", d.Service(), d.Kind, params, want)
	}
	if !slices.Equal(d.Keys, []string{"comment_url"}) {
		t.Errorf("keys = %v, want [comment_url]", d.Keys)
	}

	definition := func(repository string) workflows.Definition {
		return workflows.Definition{
			Trigger: workflows.Step{ID: "trigger", Type: "github.pull_request_opened", Params: map[string]any{"repository": "EwanCz/Area"}},
			Reactions: []workflows.Step{{ID: "node_1", Type: "github.comment_pull_request", Params: map[string]any{
				"repository": repository, "number": "{{ trigger.number }}", "text": "Thanks @{{ trigger.author }}",
			}}},
		}
	}
	if problems := workflows.Validate(definition("{{ trigger.repository }}"), r); problems != nil {
		t.Errorf("problems = %v, want none", problems)
	}
	problems := workflows.Validate(definition("EwanCz/.."), r)
	if len(problems) != 1 || problems[0].Step != "node_1" || problems[0].Param != "repository" {
		t.Errorf("EwanCz/..: problems = %v, want one on node_1.repository", problems)
	}
}

// What about.json shows the clients for the reaction that creates an issue, and
// how a workflow wires it to the trigger of an opened issue.
func TestAWorkflowCreatesAnIssueFromAnOpenedIssue(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Node("github.create_issue")
	if err != nil {
		t.Fatal(err)
	}
	d := n.Definition()
	var params []string
	for _, p := range d.Params {
		params = append(params, fmt.Sprintf("%s %s %v", p.Name, p.Type, p.Required))
	}
	want := []string{"repository string true", "title string true", "body string false"}
	if d.Service() != "github" || d.Kind != node.KindReaction || !slices.Equal(params, want) {
		t.Errorf("service %q, kind %q, params %v; want a github reaction with the params %v", d.Service(), d.Kind, params, want)
	}
	if got := slices.Sorted(slices.Values(d.Keys)); !slices.Equal(got, []string{"number", "url"}) {
		t.Errorf("keys = %v, want [number url]", got)
	}

	definition := func(title string, body any) workflows.Definition {
		return workflows.Definition{
			Trigger: workflows.Step{ID: "trigger", Type: "github.issue_opened", Params: map[string]any{"repository": "EwanCz/Area"}},
			Reactions: []workflows.Step{{ID: "node_1", Type: "github.create_issue", Params: map[string]any{
				"repository": "{{ trigger.repository }}", "title": title, "body": body,
			}}},
		}
	}
	if problems := workflows.Validate(definition("Follow-up of #{{ trigger.number }}: {{ trigger.title }}", "{{ trigger.url }} ({{ trigger.labels }}) by {{ trigger.author }}"), r); problems != nil {
		t.Errorf("problems = %v, want none", problems)
	}
	if problems := workflows.Validate(definition("{{ trigger.title }}", nil), r); problems != nil {
		t.Errorf("without a body: problems = %v, want none", problems)
	}
	for name, def := range map[string]workflows.Definition{
		"an undeclared key":   definition("{{ trigger.body }}", "x"),
		"an empty title":      definition("  ", "x"),
		"a title of 257":      definition(strings.Repeat("a", 257), "x"),
		"a body of 65537":     definition("x", strings.Repeat("a", 65537)),
		"a number as a title": definition("x", 3.0),
	} {
		problems := workflows.Validate(def, r)
		if len(problems) != 1 || problems[0].Step != "node_1" {
			t.Errorf("%s: problems = %v, want one on node_1", name, problems)
		}
	}
}

// core.condition compares strictly typed values (ADR 0009): standalone
// references from the trigger keep their string, number and boolean types.
func TestConditionComparesResolvedTriggerValues(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	triggerData := node.Values{
		"base_branch": "main",
		"number":      42.0,
		"draft":       false,
	}
	cases := []struct {
		name       string
		params     map[string]any
		wantBranch engine.Branch
	}{
		{"string equals", map[string]any{"left": "{{ trigger.base_branch }}", "operator": "equals", "right": "main"}, engine.BranchThen},
		{"number greater_than", map[string]any{"left": "{{ trigger.number }}", "operator": "greater_than", "right": 10.0}, engine.BranchThen},
		{"boolean equals", map[string]any{"left": "{{ trigger.draft }}", "operator": "equals", "right": true}, engine.BranchElse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			def := workflows.Definition{
				Trigger: workflows.Step{ID: "trigger", Type: "github.pull_request_opened", Params: map[string]any{"repository": "EwanCz/Area"}},
				Condition: &workflows.Condition{
					Step: workflows.Step{ID: "cond", Type: "core.condition", Params: tc.params},
				},
			}
			res := (&engine.Engine{Registry: r}).Run(t.Context(), uuid.New(), def, triggerData)
			if res.Status != engine.StatusSucceeded || res.Branch != tc.wantBranch {
				t.Fatalf("got status %q branch %q err %v, want succeeded and %q", res.Status, res.Branch, res.Err, tc.wantBranch)
			}
		})
	}
}
