package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/workflows"
)

const createdIssueURL = "https://github.com/octo-org/hello/issues/7"

// createIssue runs the node against srv with in.
func createIssue(t *testing.T, srv *httptest.Server, in node.Input) (node.Values, error) {
	return CreateIssue{baseURL: srv.URL}.Execute(t.Context(), in)
}

func validIssue() node.Values {
	return node.Values{"repository": "octo-org/hello", "title": "The build is red", "body": "See the log."}
}

// answerCreated is a GitHub that creates issue 7.
func answerCreated(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{"id":1,"number":7,"url":"https://api.github.com/repos/octo-org/hello/issues/7","html_url":"` + createdIssueURL + `"}`))
}

func TestCreateIssueKeepsTheNodeContract(t *testing.T) {
	nodetest.Conformance(t, CreateIssue{})
}

func TestCreateIssuePostsTheIssueAsTheUser(t *testing.T) {
	for name, tt := range map[string]struct {
		body     any
		wantBody map[string]any
	}{
		"with a body": {"See the log.\n\n```\nFAIL {\"a\": 1} é😀\n```", map[string]any{"title": "The build is red", "body": "See the log.\n\n```\nFAIL {\"a\": 1} é😀\n```"}},
		"no body":     {nil, map[string]any{"title": "The build is red"}},
		"empty body":  {"", map[string]any{"title": "The build is red"}},
	} {
		t.Run(name, func(t *testing.T) {
			srv, requests := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/repos/octo-org/hello/issues" {
					t.Errorf("request = %s %s, want POST /repos/octo-org/hello/issues", r.Method, r.URL.Path)
				}
				for header, want := range map[string]string{
					"Authorization":        "Bearer " + testToken,
					"Accept":               "application/vnd.github+json",
					"X-GitHub-Api-Version": "2022-11-28",
					"Content-Type":         "application/json",
				} {
					if got := r.Header.Get(header); got != want {
						t.Errorf("%s = %q, want %q", header, got, want)
					}
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("body: %v", err)
				}
				if len(body) != len(tt.wantBody) || body["title"] != tt.wantBody["title"] || body["body"] != tt.wantBody["body"] {
					t.Errorf("body = %v, want %v", body, tt.wantBody)
				}
				answerCreated(w, r)
			})
			params := validIssue()
			params["body"] = tt.body
			got, err := createIssue(t, srv, commentInput(srv, params))
			if err != nil {
				t.Fatal(err)
			}
			if got[keyIssueURL] != createdIssueURL || got[keyIssueNumber] != 7.0 || len(got) != 2 {
				t.Errorf("published %v, want url = the html_url GitHub gave and number = 7", got)
			}
			if n := requests.Load(); n != 1 {
				t.Errorf("GitHub got %d requests, want 1", n)
			}
		})
	}
}

func TestCreateIssueWithoutTheBodyParameterSendsNoBody(t *testing.T) {
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, has := body["body"]; has || len(body) != 1 {
			t.Errorf("body = %v, want the title only", body)
		}
		answerCreated(w, r)
	})
	params := validIssue()
	delete(params, "body")
	if _, err := createIssue(t, srv, commentInput(srv, params)); err != nil {
		t.Fatal(err)
	}
}

func TestCreateIssueFailsWithAClearReason(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		header      map[string]string
		body        string
		want        string
		rateLimited bool
	}{
		{"token refused", 401, nil, `{"message":"Bad credentials"}`, "reconnect GitHub", false},
		{"permission missing", 403, nil, `{"message":"Resource not accessible by integration"}`, "lacks a permission", false},
		{"secondary rate limit", 403, map[string]string{"Retry-After": "60"}, `{"message":"You have exceeded a secondary rate limit"}`, "rate limit reached", true},
		{"primary rate limit", 403, map[string]string{"X-RateLimit-Remaining": "0"}, `{"message":"API rate limit exceeded"}`, "rate limit reached", true},
		{"too many requests", 429, nil, `{}`, "rate limit reached", true},
		{"App not installed", 404, nil, `{"message":"Not Found"}`, "not installed", false},
		{"issues disabled", 410, nil, `{"message":"Issues are disabled for this repo"}`, "issues disabled", false},
		{"refused by GitHub", 422, nil, `{"message":"Validation Failed"}`, "422 (Validation Failed)", false},
		{"GitHub unavailable", 503, nil, `{"message":"Service Unavailable"}`, "503 (Service Unavailable)", false},
		{"no address of the issue", 201, nil, `{"number":7}`, "without the address or the number", false},
		{"no number of the issue", 201, nil, `{"html_url":"` + createdIssueURL + `"}`, "without the address or the number", false},
		{"number 0", 201, nil, `{"number":0,"html_url":"` + createdIssueURL + `"}`, "without the address or the number", false},
		{"not JSON", 201, nil, `<html>`, "not the expected JSON", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) {
				for k, v := range tt.header {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})
			got, err := createIssue(t, srv, commentInput(srv, validIssue()))
			if err == nil {
				t.Fatalf("published %v, want an error", got)
			}
			if !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "creating an issue in octo-org/hello") {
				t.Errorf("error = %q, want it to name octo-org/hello and say %q", err, tt.want)
			}
			if strings.Contains(err.Error(), testToken) {
				t.Errorf("error = %q holds the token", err)
			}
			var apiErr *APIError
			if errors.As(err, &apiErr) != (tt.status != http.StatusCreated) {
				t.Fatalf("error = %#v, want an *APIError exactly when GitHub did not answer 201", err)
			}
			if apiErr != nil && (apiErr.Status != tt.status || apiErr.RateLimited != tt.rateLimited) {
				t.Errorf("APIError = %+v, want status %d and rate limited %v", apiErr, tt.status, tt.rateLimited)
			}
		})
	}
}

func TestCreateIssueGivesUpAfterTheRequestLimitOfTheSharedClient(t *testing.T) {
	release := make(chan struct{})
	srv, _ := fakeGitHub(t, func(http.ResponseWriter, *http.Request) {
		<-release // GitHub never answers
	})
	t.Cleanup(func() { close(release) }) // before srv.Close, which waits for the handler
	in := commentInput(srv, validIssue())
	in.HTTP = nodetest.LimitedClient(50 * time.Millisecond)
	start := time.Now()
	_, err := createIssue(t, srv, in)
	nodetest.WantNamedLimit(t, err, "github", 50*time.Millisecond, testToken)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("gave up after %s, want about 50ms", elapsed)
	}
}

func TestCreateIssueCallsNobodyWithoutAToken(t *testing.T) {
	blocked := errors.New("the connection is broken")
	srv, requests := fakeGitHub(t, answerCreated)
	for name, token := range map[string]func(context.Context) (string, error){
		"the token fails": func(context.Context) (string, error) { return "", blocked },
		"no token source": nil,
	} {
		t.Run(name, func(t *testing.T) {
			in := commentInput(srv, validIssue())
			in.Token = token
			_, err := createIssue(t, srv, in)
			if err == nil || (token != nil && !errors.Is(err, blocked)) {
				t.Errorf("error = %v, want one that wraps the failure of the token", err)
			}
		})
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("GitHub got %d requests, want 0", n)
	}
}

// The limits are those GitHub's validation announces, counted in characters:
// one at the limit passes, one past it is refused, both ways of writing it.
func TestCreateIssueAcceptsWhatGitHubCanHave(t *testing.T) {
	tests := []struct {
		name  string
		param string
		value any
	}{
		{"a title of 1 character", "title", "x"},
		{"a title of 256 characters", "title", strings.Repeat("a", 256)},
		{"a title of 256 two-byte characters", "title", strings.Repeat("é", 256)},
		{"a title of 256 emoji", "title", strings.Repeat("😀", 256)},
		{"a title with a reference", "title", "Follow-up: {{ trigger.title }}"},
		{"a title longer than 256 once a reference is written", "title", strings.Repeat("a", 300) + "{{ trigger.title }}"},
		{"a body of 65536 characters", "body", strings.Repeat("a", 65536)},
		{"a body of 65536 emoji", "body", strings.Repeat("😀", 65536)},
		{"a body of spaces", "body", "  \n"},
		{"an empty body", "body", ""},
		{"a null body", "body", nil},
		{"a referenced repository", "repository", "{{ trigger.repository }}"},
		{"a repository named .github", "repository", "octo-org/.github"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := validIssue()
			params[tt.param] = tt.value
			if errs := (CreateIssue{}).Validate(params); errs != nil {
				t.Errorf("errors = %v, want none", errs)
			}
		})
	}
}

func TestCreateIssueRefusesWhatGitHubCannotHave(t *testing.T) {
	tests := []struct {
		name  string
		param string
		value any
		want  string // in the error of Execute
	}{
		{"a title of 257 characters", "title", strings.Repeat("a", 257), "256 characters"},
		{"a title of 257 emoji", "title", strings.Repeat("😀", 257), "256 characters"},
		{"an empty title", "title", "", "required"},
		{"a title of spaces", "title", " \n\t", "is empty"},
		{"a title that is a number", "title", 5.0, "is not text"},
		{"a title that is a boolean", "title", true, "is not text"},
		{"a body of 65537 characters", "body", strings.Repeat("a", 65537), "65536 characters"},
		{"a body of 65537 emoji", "body", strings.Repeat("😀", 65537), "65536 characters"},
		{"a body that is a number", "body", 5.0, "is not text"},
		{"a repository that is not text", "repository", 7.0, "is not owner/name"},
		{"the name ..", "repository", "octo-org/..", "is not owner/name"},
		{"an owner only", "repository", "octo-org", "is not owner/name"},
	}
	srv, requests := fakeGitHub(t, answerCreated)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := validIssue()
			params[tt.param] = tt.value
			errs := CreateIssue{}.Validate(params)
			if len(errs) != 1 || errs[0].Param != tt.param {
				t.Errorf("Validate: errors = %v, want one error on %s", errs, tt.param)
			}
			// The same value reached through a reference is refused by Execute.
			if _, err := createIssue(t, srv, commentInput(srv, params)); err == nil || !strings.Contains(err.Error(), tt.param) {
				t.Errorf("Execute: error = %v, want one naming %s", err, tt.param)
			} else if tt.want != "required" && !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Execute: error = %v, want it to say %q", err, tt.want)
			}
		})
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("GitHub got %d requests, want 0", n)
	}
}

// A literal U+0000 cannot be stored in the workflow: the save refuses it, as for
// every node, before this one is reached.
func TestAnIssueTitleHoldingU0000IsRefusedWhenTheWorkflowIsSaved(t *testing.T) {
	r, err := node.NewRegistry([]node.Service{Service}, []node.Node{IssueOpened{}, CreateIssue{}})
	if err != nil {
		t.Fatal(err)
	}
	params := validIssue()
	params["title"] = "a\x00b"
	problems := workflows.Validate(workflows.Definition{
		Trigger:   workflows.Step{ID: "trigger", Type: IssueOpenedType, Params: map[string]any{"repository": "octo-org/hello"}},
		Reactions: []workflows.Step{{ID: "node_1", Type: createIssueDefinition.Type, Params: params}},
	}, r)
	if len(problems) != 1 || problems[0].Step != "node_1" || problems[0].Param != "title" {
		t.Fatalf("problems = %v, want one on node_1.title", problems)
	}
}

// The reaction reached the way a run reaches it: after the trigger of an opened
// issue, through the registry, with the token the engine gives for github.
func TestAnIssueIsCreatedFromAnOpenedIssueInAWorkflow(t *testing.T) {
	tests := map[string]struct {
		status       int    // of GitHub
		title        string // of the reaction
		triggerTitle string
		wantErr      string // empty: the run succeeds
		wantRequests int32
	}{
		"created":                     {http.StatusCreated, "Triage: {{ trigger.title }}", "Crash on start", "", 1},
		"refused":                     {http.StatusForbidden, "Triage: {{ trigger.title }}", "Crash on start", "lacks a permission", 1},
		"a title too long once built": {http.StatusCreated, "{{ trigger.title }} {{ trigger.title }}", strings.Repeat("t", 200), "256 characters", 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var sent map[string]any
			srv, requests := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer "+testToken {
					t.Errorf("Authorization = %q, want the token of the user for github", r.Header.Get("Authorization"))
				}
				_ = json.NewDecoder(r.Body).Decode(&sent)
				if tt.status != http.StatusCreated {
					w.WriteHeader(tt.status)
					_, _ = w.Write([]byte(`{"message":"Resource not accessible by integration"}`))
					return
				}
				answerCreated(w, r)
			})
			registry, err := node.NewRegistry([]node.Service{Service}, []node.Node{IssueOpened{}, CreateIssue{baseURL: srv.URL}})
			if err != nil {
				t.Fatal(err)
			}
			e := &engine.Engine{
				Registry: registry,
				HTTP:     srv.Client(),
				Tokens: func(_ context.Context, _ uuid.UUID, service string) (string, error) {
					if service != Service.ID {
						return "", errors.New("token asked for " + service)
					}
					return testToken, nil
				},
			}
			def := workflows.Definition{
				Trigger: workflows.Step{ID: "trigger", Type: IssueOpenedType, Params: map[string]any{"repository": "octo-org/hello"}},
				Reactions: []workflows.Step{{ID: "triage", Type: createIssueDefinition.Type, Params: map[string]any{
					"repository": "{{ trigger.repository }}",
					"title":      tt.title,
					"body":       "Reported by @{{ trigger.author }}: {{ trigger.url }}",
				}}},
			}
			res := e.Run(t.Context(), uuid.New(), def, node.Values{
				"repository": "octo-org/hello", "title": tt.triggerTitle, "author": "octocat",
				"url": "https://github.com/octo-org/hello/issues/3", "number": 3.0, "labels": "",
			})
			if n := requests.Load(); n != tt.wantRequests {
				t.Errorf("GitHub got %d requests, want %d", n, tt.wantRequests)
			}
			if tt.wantErr != "" {
				if res.Status != engine.StatusFailed || res.Err == nil || !strings.Contains(res.Err.Error(), tt.wantErr) {
					t.Fatalf("result = %+v, want failed with %q", res, tt.wantErr)
				}
				return
			}
			if res.Status != engine.StatusSucceeded || len(res.Steps) != 2 || res.Steps[1].Keys[keyIssueURL] != createdIssueURL || res.Steps[1].Keys[keyIssueNumber] != 7.0 {
				t.Fatalf("result = %+v, want succeeded with url = %s and number 7", res, createdIssueURL)
			}
			if sent["title"] != "Triage: Crash on start" || sent["body"] != "Reported by @octocat: https://github.com/octo-org/hello/issues/3" {
				t.Errorf("sent %v, want the title and the body with the keys of the trigger substituted", sent)
			}
		})
	}
}
