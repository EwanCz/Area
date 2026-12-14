package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/EwanCz/Area/back/internal/engine"
	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/node/nodetest"
	"github.com/EwanCz/Area/back/internal/workflows"
)

const testToken = "ghu_secret-of-the-user"

// fakeGitHub serves handler as the GitHub API and counts the requests it gets.
func fakeGitHub(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &requests
}

func commentInput(srv *httptest.Server, params node.Values) node.Input {
	return node.Input{
		Params: params,
		HTTP:   srv.Client(),
		Token:  func(context.Context) (string, error) { return testToken, nil },
	}
}

// comment runs the node against srv with in.
func comment(t *testing.T, srv *httptest.Server, in node.Input) (node.Values, error) {
	return CommentPullRequest{baseURL: srv.URL}.Execute(t.Context(), in)
}

func validComment() node.Values {
	return node.Values{"repository": "octo-org/hello", "number": 12.0, "text": "Thanks @octocat"}
}

func TestCommentKeepsTheNodeContract(t *testing.T) {
	nodetest.Conformance(t, CommentPullRequest{})
}

func TestCommentPostsAnIssueCommentAsTheUser(t *testing.T) {
	const page = "https://github.com/octo-org/hello/pull/12#issuecomment-1"
	for name, number := range map[string]any{"a JSON number": 12.0, "decimal text": "12"} {
		t.Run(name, func(t *testing.T) {
			srv, requests := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/repos/octo-org/hello/issues/12/comments" {
					t.Errorf("request = %s %s, want POST /repos/octo-org/hello/issues/12/comments", r.Method, r.URL.Path)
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
				if len(body) != 1 || body["body"] != "Thanks @octocat" {
					t.Errorf("body = %v, want only the text of the comment under body", body)
				}
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":1,"url":"https://api.github.com/repos/octo-org/hello/issues/comments/1","html_url":"` + page + `"}`))
			})
			params := validComment()
			params["number"] = number
			got, err := comment(t, srv, commentInput(srv, params))
			if err != nil {
				t.Fatal(err)
			}
			if got[keyCommentURL] != page || len(got) != 1 {
				t.Errorf("published %v, want only comment_url = the html_url GitHub gave", got)
			}
			// GitHub posts a comment on a closed pull request as on an open one,
			// so the node posts without asking for the state first: one request.
			if n := requests.Load(); n != 1 {
				t.Errorf("GitHub got %d requests, want 1", n)
			}
		})
	}
}

func TestCommentFailsWithAClearReason(t *testing.T) {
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
		{"refused by GitHub", 422, nil, `{"message":"Validation Failed"}`, "422 (Validation Failed)", false},
		{"no address of the comment", 201, nil, `{"id":1}`, "without the address of the comment", false},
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
			got, err := comment(t, srv, commentInput(srv, validComment()))
			if err == nil {
				t.Fatalf("published %v, want an error", got)
			}
			if !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "octo-org/hello#12") {
				t.Errorf("error = %q, want it to name octo-org/hello#12 and say %q", err, tt.want)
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

// limited is the client of the process with limits a test can wait for.
func limited(request time.Duration) *http.Client {
	return httpclient.New(httpclient.Limits{Connect: time.Second, Request: request})
}

// wantNamedLimit fails unless err names github and the request limit that was
// reached, and is still a deadline for the code that checks it.
func wantNamedLimit(t *testing.T, err error, limit string) {
	t.Helper()
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want one wrapping context.DeadlineExceeded", err)
	}
	for _, want := range []string{"github", "no complete answer within " + limit, "HTTP_REQUEST_TIMEOUT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not hold %q", err, want)
		}
	}
	if strings.Contains(err.Error(), testToken) {
		t.Errorf("error holds the token: %v", err)
	}
}

func TestCommentGivesUpAfterTheRequestLimitOfTheSharedClient(t *testing.T) {
	release := make(chan struct{})
	srv, _ := fakeGitHub(t, func(http.ResponseWriter, *http.Request) {
		<-release // GitHub never answers
	})
	t.Cleanup(func() { close(release) }) // before srv.Close, which waits for the handler
	in := commentInput(srv, validComment())
	in.HTTP = limited(50 * time.Millisecond)
	start := time.Now()
	_, err := comment(t, srv, in)
	wantNamedLimit(t, err, "50ms")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("gave up after %s, want about 50ms", elapsed)
	}
}

func TestCommentGivesUpOnABodyThatNeverEnds(t *testing.T) {
	release := make(chan struct{})
	srv, _ := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"html_url":`))
		w.(http.Flusher).Flush() // the headers are there; the body never ends
		<-release
	})
	t.Cleanup(func() { close(release) })
	in := commentInput(srv, validComment())
	in.HTTP = limited(100 * time.Millisecond)
	start := time.Now()
	_, err := comment(t, srv, in)
	wantNamedLimit(t, err, "100ms")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("gave up after %s, want about 100ms", elapsed)
	}
}

// The limit is where an answer stops being accepted: one a quarter second
// under it posts the comment, one a quarter second over it fails the node.
func TestCommentAcceptsAnAnswerJustUnderTheLimitAndRefusesOneJustOver(t *testing.T) {
	const limit = 500 * time.Millisecond
	for name, tt := range map[string]struct {
		delay   time.Duration
		wantErr bool
	}{"just under": {limit - 250*time.Millisecond, false}, "just over": {limit + 250*time.Millisecond, true}} {
		t.Run(name, func(t *testing.T) {
			srv, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-time.After(tt.delay):
					w.WriteHeader(http.StatusCreated)
					_, _ = w.Write([]byte(`{"html_url":"https://github.com/o/r/pull/1#issuecomment-1"}`))
				case <-r.Context().Done():
				}
			})
			in := commentInput(srv, validComment())
			in.HTTP = limited(limit)
			_, err := comment(t, srv, in)
			if tt.wantErr {
				wantNamedLimit(t, err, "500ms")
			} else if err != nil {
				t.Errorf("an answer after %s with a limit of %s: %v, want the comment posted", tt.delay, limit, err)
			}
		})
	}
}

func TestCommentCallsNobodyWithoutAToken(t *testing.T) {
	blocked := errors.New("the connection is broken")
	srv, requests := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) })
	for name, token := range map[string]func(context.Context) (string, error){
		"the token fails": func(context.Context) (string, error) { return "", blocked },
		"no token source": nil,
	} {
		t.Run(name, func(t *testing.T) {
			in := commentInput(srv, validComment())
			in.Token = token
			_, err := comment(t, srv, in)
			if err == nil || (token != nil && !errors.Is(err, blocked)) {
				t.Errorf("error = %v, want one that wraps the failure of the token", err)
			}
		})
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("GitHub got %d requests, want 0", n)
	}
}

func TestCommentAcceptsWhatGitHubCanHave(t *testing.T) {
	tests := []struct {
		name  string
		param string
		value any
	}{
		{"the largest number", "number", 2147483647.0},
		{"number 1", "number", 1.0},
		{"a number as text", "number", "12"},
		{"a referenced number", "number", "{{ trigger.number }}"},
		{"a referenced repository", "repository", "{{ trigger.repository }}"},
		{"a text with a reference", "text", "Thanks @{{ trigger.author }}"},
		{"a repository named .github", "repository", "octo-org/.github"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := validComment()
			params[tt.param] = tt.value
			if errs := (CommentPullRequest{}).Validate(params); errs != nil {
				t.Errorf("errors = %v, want none", errs)
			}
		})
	}
}

func TestCommentRefusesWhatGitHubCannotHave(t *testing.T) {
	tests := []struct {
		name  string
		param string
		value any
	}{
		{"the name ..", "repository", "octo-org/.."},
		{"an owner only", "repository", "octo-org"},
		{"a repository that is not text", "repository", 7.0},
		{"number 0", "number", 0.0},
		{"a negative number", "number", -1.0},
		{"a fraction", "number", 1.5},
		{"an unclosed reference", "number", "{{ trigger.number"},
		{"one past the largest number", "number", 2147483648.0},
		{"a number as words", "number", "twelve"},
		{"a boolean number", "number", true},
		{"a text of spaces", "text", " \n\t"},
		{"a text that is a number", "text", 5.0},
	}
	srv, requests := fakeGitHub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"html_url":"https://github.com/x"}`))
	})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := validComment()
			params[tt.param] = tt.value
			errs := CommentPullRequest{}.Validate(params)
			if len(errs) != 1 || errs[0].Param != tt.param {
				t.Errorf("Validate: errors = %v, want one error on %s", errs, tt.param)
			}
			// The same value reached through a reference is refused by Execute.
			if _, err := comment(t, srv, commentInput(srv, params)); err == nil || !strings.Contains(err.Error(), tt.param) {
				t.Errorf("Execute: error = %v, want one naming %s", err, tt.param)
			}
		})
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("GitHub got %d requests, want 0", n)
	}
}

// The reaction reached the way a run reaches it: through the registry, with
// the token the engine gives for github.
func TestACommentRunsInAWorkflow(t *testing.T) {
	const page = "https://github.com/octo-org/hello/pull/12#issuecomment-1"
	for name, status := range map[string]int{"posted": http.StatusCreated, "refused": http.StatusForbidden} {
		t.Run(name, func(t *testing.T) {
			srv, _ := fakeGitHub(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer "+testToken {
					t.Errorf("Authorization = %q, want the token of the user for github", r.Header.Get("Authorization"))
				}
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"html_url":"` + page + `","message":"Resource not accessible by integration"}`))
			})
			registry, err := node.NewRegistry([]node.Service{Service}, []node.Node{PullRequestOpened{}, CommentPullRequest{baseURL: srv.URL}})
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
				Trigger:   workflows.Step{ID: "trigger", Type: PullRequestOpenedType, Params: map[string]any{"repository": "octo-org/hello"}},
				Reactions: []workflows.Step{{ID: "thanks", Type: commentDefinition.Type, Params: validComment()}},
			}
			res := e.Run(t.Context(), uuid.New(), def, node.Values{"number": 12.0})
			if status == http.StatusCreated {
				if res.Status != engine.StatusSucceeded || len(res.Steps) != 2 || res.Steps[1].Keys[keyCommentURL] != page {
					t.Fatalf("result = %+v, want succeeded with comment_url = %s", res, page)
				}
				return
			}
			if res.Status != engine.StatusFailed || res.Err == nil || !strings.Contains(res.Err.Error(), "lacks a permission") {
				t.Fatalf("result = %+v, want failed with the reason", res)
			}
		})
	}
}
