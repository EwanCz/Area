// Package session protects the operations of the API that need a logged-in user.
package session

import (
	"context"
	"errors"
	"net/http"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/users"
)

// CookieName is the cookie that carries the session token; openapi.yaml names
// it in the securityScheme session.
const CookieName = "area_session"

// publicOperations answer without a session: the operations of openapi.yaml
// marked `security: []`. Every other operation requires one, so an operation
// missing here is refused to anonymous callers, never opened to them.
var publicOperations = map[string]bool{
	"GetHealth":      true,
	"GetAbout":       true,
	"GetDescription": true,
	"CreateUser":     true,
	"CreateSession":  true,
	"DeleteSession":  true,
	// The link of the email is the proof: the account cannot log in yet.
	"ConfirmAccount":        true,
	"SendConfirmationEmail": true,
	// A service calls it, authenticated by the signature of its body.
	"ReceiveWebhook": true,
}

// optionalOperations answer without a session too: the operations of
// openapi.yaml marked `security: [session, {}]`. Their handler must expect a
// Caller without id.
var optionalOperations = map[string]bool{
	// A browser calls it, which must not be shown a problem document.
	"FinishConnection": true,
}

type callerKey struct{}

// Caller is the user of the session of the request, set by Require; it is the
// zero User when there is none.
func Caller(ctx context.Context) users.User {
	u, _ := ctx.Value(callerKey{}).(users.User)
	return u
}

// Require answers 401 to a request that carries no live session in store,
// unless the operation is public or its session optional, and otherwise gives
// the handler its caller.
func Require(store *users.Store) api.StrictMiddlewareFunc {
	return func(f api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
		if publicOperations[operationID] {
			return f
		}
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
			var u users.User
			cookie, err := r.Cookie(CookieName)
			if err == nil {
				u, err = store.Authenticate(ctx, cookie.Value)
			}
			if errors.Is(err, http.ErrNoCookie) || errors.Is(err, users.ErrNoSession) {
				if !optionalOperations[operationID] {
					return nil, errUnauthenticated
				}
				err = nil
			}
			if err != nil {
				return nil, err
			}
			return f(context.WithValue(ctx, callerKey{}, u), w, r, req)
		}
	}
}

var errUnauthenticated = problem.New(http.StatusUnauthorized, api.CodeAuthSessionRequired,
	"This operation needs a live session: log in with POST /api/sessions.")
