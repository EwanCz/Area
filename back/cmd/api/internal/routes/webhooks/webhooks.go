// Package webhooks receives the events the services push.
package webhooks

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/EwanCz/Area/back/cmd/api/internal/problem"
	"github.com/EwanCz/Area/back/internal/api"
	"github.com/EwanCz/Area/back/internal/events"
	"github.com/EwanCz/Area/back/internal/node"
	"github.com/EwanCz/Area/back/internal/webhook"
)

const (
	// maxWebhookBody bounds what an unauthenticated caller can make the server
	// read: the body is needed to check the signature.
	maxWebhookBody = 5 << 20
	// saveTimeout answers 503 before GitHub's 10 s limit when the database
	// does not answer.
	saveTimeout = 5 * time.Second
)

// EventStore keeps the events the webhooks report; events.Store implements it.
type EventStore interface {
	// Save stores the event and queues its job, and reports false for an
	// occurrence already stored.
	Save(ctx context.Context, e *events.Event) (bool, error)
}

// headerKey is the context key of the request headers: the signature of a
// webhook is in a header that depends on the service, so openapi.yaml declares
// none and the generated request does not carry them.
type headerKey struct{}

// WithHeader gives ReceiveWebhook the headers of its request.
func WithHeader(next api.StrictHandlerFunc, _ string) api.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		return next(context.WithValue(ctx, headerKey{}, r.Header), w, r, request)
	}
}

// Handler implements the reception of webhooks.
type Handler struct {
	Receivers map[string]webhook.Receiver // by service id
	Events    EventStore                  // used only when a receiver exists
}

// ReceiveWebhook verifies a webhook, stores its event and queues it. Nothing
// else runs inside the request.
func (h Handler) ReceiveWebhook(ctx context.Context, request api.ReceiveWebhookRequestObject) (api.ReceiveWebhookResponseObject, error) {
	receiver, ok := h.Receivers[request.Service]
	if !ok {
		return nil, problem.New(http.StatusNotFound, api.CodeWebhookNotConfigured, "no webhook is configured for this service")
	}
	// One byte more than allowed tells a body at the limit from a larger one.
	body, err := io.ReadAll(io.LimitReader(request.Body, maxWebhookBody+1))
	if err != nil {
		return nil, problem.New(http.StatusBadRequest, api.CodeWebhookUnreadable, "the body could not be read")
	}
	if len(body) > maxWebhookBody {
		return nil, problem.New(http.StatusRequestEntityTooLarge, api.CodeWebhookBodyTooLarge, "the body is larger than 5 MiB")
	}
	header, _ := ctx.Value(headerKey{}).(http.Header)
	if err := receiver.Verify(header, body); err != nil {
		slog.WarnContext(ctx, "webhook refused", "service", request.Service, "err", err)
		return nil, problem.New(http.StatusUnauthorized, api.CodeWebhookSignatureInvalid, err.Error())
	}

	delivery, err := receiver.Parse(header, body)
	if errors.Is(err, webhook.ErrIgnored) {
		return api.ReceiveWebhook200Response{}, nil
	}
	if err != nil {
		slog.WarnContext(ctx, "webhook unreadable", "service", request.Service, "err", err)
		return nil, problem.New(http.StatusBadRequest, api.CodeWebhookUnreadable, "the payload cannot be read; the server log tells why")
	}

	// Checked here for every service: left to the database, it would answer 503
	// for an event that can never be stored.
	if node.HasNUL(delivery.Subscription) || node.HasNUL(delivery.Resource) || node.HasNUL(delivery.ID) || node.HasNUL(delivery.Data) {
		return nil, problem.New(http.StatusBadRequest, api.CodeWebhookUnreadable, "the payload holds the character U+0000, which cannot be stored")
	}

	ctx, cancel := context.WithTimeout(ctx, saveTimeout)
	defer cancel()
	created, err := h.Events.Save(ctx, &events.Event{
		Service:      request.Service,
		Subscription: delivery.Subscription,
		Resource:     delivery.Resource,
		ProviderID:   delivery.ID,
		Type:         delivery.Type,
		Data:         delivery.Data,
	})
	if err != nil {
		slog.ErrorContext(ctx, "webhook not stored", "service", request.Service, "delivery", delivery.ID, "err", err)
		return nil, problem.New(http.StatusServiceUnavailable, api.CodeWebhookUnavailable, "the event could not be stored")
	}
	slog.InfoContext(ctx, "webhook received", "service", request.Service, "delivery", delivery.ID, "type", delivery.Type, "duplicate", !created)
	return api.ReceiveWebhook200Response{}, nil
}
