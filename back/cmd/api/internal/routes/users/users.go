// Package users signs users up and shows them their account.
package users

import (
	"context"
	"errors"
	"net/http"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/cmd/api/internal/routes"
	"github.com/EwanCz/Area/back/cmd/api/internal/session"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/users"
)

// meLocation is where a new account is read once its user is logged in.
const meLocation = routes.BasePath + "/users/me"

// Handler implements the operations on accounts.
type Handler struct {
	Store *users.Store
}

// CreateUser signs a visitor up; the account starts unconfirmed.
func (h Handler) CreateUser(ctx context.Context, req api.CreateUserRequestObject) (api.CreateUserResponseObject, error) {
	u, err := h.Store.SignUp(ctx, req.Body.Username, req.Body.Email, req.Body.Password, languageOf(req.Params.AcceptLanguage))

	var invalid *users.ValidationError
	switch {
	case errors.As(err, &invalid):
		return nil, problem.New(http.StatusUnprocessableEntity, api.CodeUserInvalid, "The sign-up breaks a rule.",
			api.ProblemField{Field: new(invalid.Field), Detail: invalid.Rule})
	case errors.Is(err, users.ErrUsernameTaken):
		return nil, problem.New(http.StatusConflict, api.CodeUserUsernameTaken, "Another account already has this username.")
	case errors.Is(err, users.ErrEmailTaken):
		return nil, problem.New(http.StatusConflict, api.CodeUserEmailTaken, "Another account already has this email.")
	case err != nil:
		return nil, err
	}
	return api.CreateUser201JSONResponse{
		Body:    Body(u),
		Headers: api.CreateUser201ResponseHeaders{Location: new(meLocation)},
	}, nil
}

// ConfirmAccount confirms the account the token of a confirmation link names.
func (h Handler) ConfirmAccount(ctx context.Context, req api.ConfirmAccountRequestObject) (api.ConfirmAccountResponseObject, error) {
	err := h.Store.Confirm(ctx, req.Body.Token)
	if errors.Is(err, users.ErrNoConfirmation) {
		return nil, problem.New(http.StatusNotFound, api.CodeConfirmationNotFound,
			"This link is unknown, already used, expired or replaced by a newer one.")
	}
	if err != nil {
		return nil, err
	}
	return api.ConfirmAccount204Response{}, nil
}

// SendConfirmationEmail queues a new confirmation link for an account that
// waits for one, and answers the same whether it did or not.
func (h Handler) SendConfirmationEmail(ctx context.Context, req api.SendConfirmationEmailRequestObject) (api.SendConfirmationEmailResponseObject, error) {
	if err := h.Store.RequestConfirmation(ctx, req.Body.Email, languageOf(req.Params.AcceptLanguage)); err != nil {
		return nil, err
	}
	return api.SendConfirmationEmail202Response{}, nil
}

// languageOf is the language of the emails a request asks for in its
// Accept-Language header.
func languageOf(acceptLanguage *api.AcceptLanguage) users.Language {
	var header string
	if acceptLanguage != nil {
		header = *acceptLanguage
	}
	return users.LanguageOf(header)
}

// GetMe answers the account of the session.
func (h Handler) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	return api.GetMe200JSONResponse(Body(session.Caller(ctx))), nil
}

// Body is u as the API shows it: without its password hash.
func Body(u users.User) api.User {
	return api.User{Id: u.ID, Username: u.Username, Email: u.Email, Confirmed: u.Confirmed(), CreatedAt: u.CreatedAt}
}
