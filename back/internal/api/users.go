package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/EwanCz/Area/back/internal/users"
)

// meLocation is where a new account is read once its user is logged in.
const meLocation = basePath + "/users/me"

// CreateUser signs a visitor up; the account starts unconfirmed.
func (s *Server) CreateUser(ctx context.Context, req CreateUserRequestObject) (CreateUserResponseObject, error) {
	u, err := s.Users.SignUp(ctx, req.Body.Username, req.Body.Email, req.Body.Password)

	var invalid *users.ValidationError
	switch {
	case errors.As(err, &invalid):
		return nil, NewError(http.StatusUnprocessableEntity, CodeUserInvalid, "The sign-up breaks a rule.",
			ProblemField{Field: new(invalid.Field), Detail: invalid.Rule})
	case errors.Is(err, users.ErrUsernameTaken):
		return nil, NewError(http.StatusConflict, CodeUserUsernameTaken, "Another account already has this username.")
	case errors.Is(err, users.ErrEmailTaken):
		return nil, NewError(http.StatusConflict, CodeUserEmailTaken, "Another account already has this email.")
	case err != nil:
		return nil, err
	}
	return CreateUser201JSONResponse{
		Body:    userBody(u),
		Headers: CreateUser201ResponseHeaders{Location: new(meLocation)},
	}, nil
}

func (s *Server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	return GetMe200JSONResponse(userBody(caller(ctx))), nil
}

// userBody is u as the API shows it: without its password hash.
func userBody(u users.User) User {
	return User{Id: u.ID, Username: u.Username, Email: u.Email, Confirmed: u.Confirmed(), CreatedAt: u.CreatedAt}
}
