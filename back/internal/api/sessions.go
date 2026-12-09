package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/EwanCz/Area/back/internal/users"
)

const (
	// sessionCookie carries the session token; openapi.yaml names it in the
	// securityScheme session.
	sessionCookie   = "area_session"
	sessionLocation = basePath + "/sessions/current"
)

// publicOperations answer without a session: the operations of openapi.yaml
// marked `security: []`. Every other operation requires one, so an operation
// missing here is refused to anonymous callers, never opened to them.
var publicOperations = map[string]bool{
	"GetHealth":     true,
	"CreateUser":    true,
	"CreateSession": true,
	"DeleteSession": true,
	// A service calls it, authenticated by the signature of its body.
	"ReceiveWebhook": true,
}

type callerKey struct{}

// caller is the user of the session of the request; requireSession set it.
func caller(ctx context.Context) users.User {
	u, _ := ctx.Value(callerKey{}).(users.User)
	return u
}

// requireSession answers 401 to a request for a non-public operation that
// carries no live session, and otherwise gives the handler its caller.
func (s *Server) requireSession(f StrictHandlerFunc, operationID string) StrictHandlerFunc {
	if publicOperations[operationID] {
		return f
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			return nil, errUnauthenticated
		}
		u, err := s.Users.Authenticate(ctx, cookie.Value)
		if errors.Is(err, users.ErrNoSession) {
			return nil, errUnauthenticated
		}
		if err != nil {
			return nil, err
		}
		return f(context.WithValue(ctx, callerKey{}, u), w, r, req)
	}
}

var errUnauthenticated = NewError(http.StatusUnauthorized, CodeAuthSessionRequired,
	"This operation needs a live session: log in with POST /api/sessions.")

// sessionCookieHeader is the Set-Cookie of token for maxAge seconds; a
// negative maxAge drops the cookie.
func sessionCookieHeader(token string, maxAge int) string {
	c := http.Cookie{
		Name: sessionCookie, Value: token, Path: basePath, MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
	return c.String()
}

func (s *Server) CreateSession(ctx context.Context, req CreateSessionRequestObject) (CreateSessionResponseObject, error) {
	login, err := s.Users.LogIn(ctx, req.Body.Username, req.Body.Password)
	switch {
	case errors.Is(err, users.ErrInvalidCredentials):
		return nil, NewError(http.StatusUnauthorized, CodeAuthInvalidCredentials, "The username or the password is wrong.")
	case errors.Is(err, users.ErrUnconfirmed):
		return nil, NewError(http.StatusForbidden, CodeAuthAccountUnconfirmed,
			"Confirm the account with the link sent by email first.")
	case err != nil:
		return nil, err
	}
	return CreateSession201JSONResponse{
		Body: Session{User: userBody(login.User), ExpiresAt: login.ExpiresAt},
		Headers: CreateSession201ResponseHeaders{
			Location:  new(sessionLocation),
			SetCookie: sessionCookieHeader(login.Token, int(users.SessionLifetime.Seconds())),
		},
	}, nil
}

// DeleteSession logs out: it ends the session of the cookie, if any, and drops
// the cookie.
func (s *Server) DeleteSession(ctx context.Context, req DeleteSessionRequestObject) (DeleteSessionResponseObject, error) {
	if req.Params.AreaSession != nil {
		if err := s.Users.LogOut(ctx, *req.Params.AreaSession); err != nil {
			return nil, err
		}
	}
	return DeleteSession204Response{
		Headers: DeleteSession204ResponseHeaders{SetCookie: sessionCookieHeader("", -1)},
	}, nil
}
