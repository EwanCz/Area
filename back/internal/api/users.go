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
		return CreateUser422ApplicationProblemPlusJSONResponse{invalidField(invalid)}, nil
	case errors.Is(err, users.ErrUsernameTaken):
		return CreateUser409ApplicationProblemPlusJSONResponse{
			Type: ProblemUsernameTaken, Code: CodeUsernameTaken, Title: "Username taken", Status: http.StatusConflict,
			Detail: new("another account already has this username"),
		}, nil
	case errors.Is(err, users.ErrEmailTaken):
		return CreateUser409ApplicationProblemPlusJSONResponse{
			Type: ProblemEmailTaken, Code: CodeEmailTaken, Title: "Email taken", Status: http.StatusConflict,
			Detail: new("another account already has this email"),
		}, nil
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
