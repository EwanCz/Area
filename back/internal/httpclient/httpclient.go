// Package httpclient builds the one HTTP client every call to a third party
// goes through: the nodes of the connectors, their hooks, the refresh of an
// OAuth2 token and the revocation of one. It bounds what each of them waits
// for, and says which limit was reached.
//
// No other package creates an HTTP client (TestNoCodeCreatesItsOwnHTTPClient),
// so a partner that never answers can never hold a worker.
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/EwanCz/Area/back/internal/envvar"
)

// The environment variables that set the limits, and what they bound.
const (
	// EnvConnect names the variable of Limits.Connect.
	EnvConnect = "HTTP_CONNECT_TIMEOUT"
	// EnvRequest names the variable of Limits.Request.
	EnvRequest = "HTTP_REQUEST_TIMEOUT"
)

// Limits are the two bounds of every call to a third party.
type Limits struct {
	// Connect bounds opening the TCP connection to the partner. A partner
	// that accepts it and then says nothing is bounded by Request.
	Connect time.Duration
	// Request bounds the whole call, from its start to the last byte of the
	// answer, the redirects it follows included: a partner that sends its
	// headers at once and its body never is bounded too.
	Request time.Duration
}

// Defaults are the limits when the environment sets none.
var Defaults = Limits{Connect: 5 * time.Second, Request: 15 * time.Second}

// ReadLimits reads EnvConnect and EnvRequest with getenv (os.Getenv outside
// tests), as Go durations ("5s", "500ms"). An unset variable takes its value of
// Defaults; one that is not a positive duration is an error naming it.
func ReadLimits(getenv func(string) string) (Limits, error) {
	var l Limits
	var err error
	if l.Connect, err = envvar.Duration(getenv, EnvConnect, Defaults.Connect); err != nil {
		return Limits{}, err
	}
	if l.Request, err = envvar.Duration(getenv, EnvRequest, Defaults.Request); err != nil {
		return Limits{}, err
	}
	return l, nil
}

// FromEnv returns the client that applies the limits ReadLimits reads with
// getenv: what the entry point of a process builds, once.
func FromEnv(getenv func(string) string) (*http.Client, error) {
	l, err := ReadLimits(getenv)
	if err != nil {
		return nil, err
	}
	return New(l), nil
}

// Default returns the client of the process for a caller that was given none:
// the default limits, and one connection pool for all of them, whatever the
// number of callers.
var Default = sync.OnceValue(func() *http.Client { return New(Defaults) })

// New returns the client that applies l. It is safe for concurrent use and
// meant to be shared: it keeps the connections it opened, so build it once, at
// the start of the process.
func New(l Limits) *http.Client {
	return build(l, (&net.Dialer{}).DialContext)
}

// dialFunc opens a connection; a test replaces the one of the network.
type dialFunc = func(ctx context.Context, network, address string) (net.Conn, error)

func build(l Limits, dial dialFunc) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dialCtx, cancel := context.WithTimeout(ctx, l.Connect)
		defer cancel()
		conn, err := dial(dialCtx, network, address)
		if err != nil && ctx.Err() == nil && dialCtx.Err() != nil {
			return nil, &LimitError{Limit: l.Connect, Variable: EnvConnect, what: "no connection", err: err}
		}
		return conn, err
	}
	// The default 10 s would be a third limit nobody configures: the
	// handshake is bounded by Request.
	transport.TLSHandshakeTimeout = 0
	return &http.Client{Timeout: l.Request, Transport: transport}
}

// NoRedirect returns a copy of c, with its limits and its connections, that
// follows no redirect: it answers the 3xx itself. A request that holds a token
// or a client secret must not be handed to another address.
func NoRedirect(c *http.Client) *http.Client {
	plain := *c
	plain.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &plain
}

// LimitError says that a call to a third party reached a limit of the client
// built by New. Its text names the limit and the variable that sets it, and
// never the address called; the caller adds the service.
type LimitError struct {
	Limit    time.Duration
	Variable string // the environment variable that sets Limit
	what     string
	err      error
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("%s within %s (%s)", e.what, e.Limit, e.Variable)
}

// Unwrap returns the error of the HTTP client, a timeout, which wraps
// context.DeadlineExceeded when the limit was Request.
func (e *LimitError) Unwrap() error { return e.err }

// Timeout makes a LimitError a net.Error that timed out.
func (e *LimitError) Timeout() bool { return true }

// Explain returns err, an error of a call made with c (a client built by New)
// or of reading its answer, as a *LimitError when the call gave up because of
// the Request limit; a connect limit is a *LimitError already. Every other
// error comes back as it is: a deadline or a cancellation of ctx, a refusal
// of the partner, an error of a client built otherwise.
func Explain(ctx context.Context, c *http.Client, err error) error {
	var limit *LimitError
	var timeout interface{ Timeout() bool }
	switch {
	case err == nil, errors.As(err, &limit), ctx.Err() != nil, c.Timeout <= 0:
		return err
	case errors.As(err, &timeout) && timeout.Timeout(), isClientTimeoutText(err):
		return &LimitError{Limit: c.Timeout, Variable: EnvRequest, what: "no complete answer", err: err}
	}
	return err
}

// ReadAnswer reads the body of res, the answer to a call made with c, and
// returns its first limit bytes: what the partner sends beyond is neither read
// nor kept, so an answer the partner makes endless costs limit bytes of memory
// and no more. A body that cannot be read is an error as Explain gives it.
func ReadAnswer(ctx context.Context, c *http.Client, res *http.Response, limit int64) ([]byte, error) {
	answer, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if err != nil {
		return nil, Explain(ctx, c, err)
	}
	return answer, nil
}

// WithoutAddress returns the cause of the *url.Error in err, which holds the
// address of the request, or err when it holds none. A call whose address is a
// credential (a Discord webhook's token is part of its path) reports its
// errors through it: net/http repeats the address in every error it returns.
func WithoutAddress(err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		return failed.Err
	}
	return err
}

// isClientTimeoutText recognises the timeout of an HTTP client in an error
// that a library kept only as text: golang.org/x/oauth2 reports a body it
// could not read with "%v", which drops the type of the error. The text is
// the one net/http gives such an error, which no other error has.
func isClientTimeoutText(err error) bool {
	return strings.Contains(err.Error(), "(Client.Timeout ")
}
