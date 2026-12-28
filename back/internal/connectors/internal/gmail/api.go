package gmail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
)

// maxAnswer bounds what is read of Gmail's answer: an id, a page of ids, the
// headers of one message, or an error.
const maxAnswer = 64 << 10

// errUnreadable is wrapped by the error of an answer of 200 that cannot be
// decoded, such as one cut at maxAnswer.
var errUnreadable = errors.New("unreadable answer")

// apiError is Gmail answering anything but 200.
type apiError struct {
	status int
	reason string
}

func (e *apiError) Error() string { return fmt.Sprintf("gmail answered %d (%s)", e.status, e.reason) }

// isNotFound reports whether err is Gmail answering 404.
func isNotFound(err error) bool {
	var api *apiError
	return errors.As(err, &api) && api.status == http.StatusNotFound
}

// accessToken returns the user's token for Gmail, or the reason there is none.
func accessToken(ctx context.Context, in node.Input) (string, error) {
	if in.Token == nil {
		return "", errors.New("gmail: no access token for the user")
	}
	token, err := in.Token(ctx)
	if err != nil {
		return "", fmt.Errorf("gmail: %w", err)
	}
	return token, nil
}

// call sends req with token and returns Gmail's answer, at most maxAnswer
// bytes. Gmail answering anything but 200 is an *apiError. Every error is free
// of the token, which travels in a header and never in the url, where a
// *url.Error would hold it.
func call(ctx context.Context, client *http.Client, token string, req *http.Request) ([]byte, error) {
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gmail: %w", httpclient.Explain(ctx, client, err))
	}
	defer func() { _ = res.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return nil, fmt.Errorf("gmail: reading its answer: %w", httpclient.Explain(ctx, client, err))
	}
	if res.StatusCode != http.StatusOK {
		return nil, &apiError{status: res.StatusCode, reason: reason(answer)}
	}
	return answer, nil
}
