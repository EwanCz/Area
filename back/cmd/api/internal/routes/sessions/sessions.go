// Package sessions logs users in and out.
package sessions

import (
	"context"
	"errors"
	"net/http"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
	userroutes "github.com/EwanCz/Area/back/cmd/api/internal/routes/users"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/users"
)

// location is the session a login opens, which DELETE ends.
const location = routes.BasePath + "/sessions/current"

// Handler implements the operations on sessions.
type Handler struct {
	Store *users.Store
}

// cookieHeader is the Set-Cookie of token for maxAge seconds; a
// negative maxAge drops the cookie.
func cookieHeader(token string, maxAge int) string {
	c := http.Cookie{
		Name: session.CookieName, Value: token, Path: routes.BasePath, MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
	return c.String()
}

func (h Handler) CreateSession(ctx context.Context, req api.CreateSessionRequestObject) (api.CreateSessionResponseObject, error) {
	login, err := h.Store.LogIn(ctx, req.Body.Username, req.Body.Password)
	switch {
	case errors.Is(err, users.ErrInvalidCredentials):
		return nil, problem.New(http.StatusUnauthorized, api.CodeAuthInvalidCredentials, "The username or the password is wrong.")
	case errors.Is(err, users.ErrUnconfirmed):
		return nil, problem.New(http.StatusForbidden, api.CodeAuthAccountUnconfirmed,
			"Confirm the account with the link sent by email first.")
	case err != nil:
		return nil, err
	}
	return api.CreateSession201JSONResponse{
		Body: api.Session{User: userroutes.Body(login.User), ExpiresAt: login.ExpiresAt},
		Headers: api.CreateSession201ResponseHeaders{
			Location:  new(location),
			SetCookie: cookieHeader(login.Token, int(users.SessionLifetime.Seconds())),
		},
	}, nil
}

// DeleteSession logs out: it ends the session of the cookie, if any, and drops
// the cookie.
func (h Handler) DeleteSession(ctx context.Context, req api.DeleteSessionRequestObject) (api.DeleteSessionResponseObject, error) {
	if req.Params.AreaSession != nil {
		if err := h.Store.LogOut(ctx, *req.Params.AreaSession); err != nil {
			return nil, err
		}
	}
	return api.DeleteSession204Response{
		Headers: api.DeleteSession204ResponseHeaders{SetCookie: cookieHeader("", -1)},
	}, nil
}
