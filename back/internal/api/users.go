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
		Body: User{
			Id: u.ID, Username: u.Username, Email: u.Email,
			Confirmed: u.Confirmed(), CreatedAt: u.CreatedAt,
		},
		Headers: CreateUser201ResponseHeaders{Location: new(meLocation)},
	}, nil
}
