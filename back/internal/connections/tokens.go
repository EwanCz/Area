package connections

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/EwanCz/Area/back/internal/httpclient"
)

// Why a connection broke: the codes of Connection.BrokenReason.
const (
	// BrokenRefreshRefused: the provider refused the refresh token, which the
	// user revoked or which expired.
	BrokenRefreshRefused = "connection.refresh_refused"
	// BrokenExpired: the access token expired and the provider issued no
	// refresh token.
	BrokenExpired = "connection.expired"
	// BrokenScopesReduced: the provider now grants less than the user first
	// allowed.
	BrokenScopesReduced = "connection.scopes_reduced"
	// BrokenTokenRefused: the provider refused an access token that had not
	// expired, which the user revoked at the provider.
	BrokenTokenRefused = "connection.token_refused"
	// BrokenWebhookDeleted: the provider no longer knows the webhook it
	// created for the connection, which was deleted in the channel.
	BrokenWebhookDeleted = "connection.webhook_deleted"
	// BrokenWebhookRefused: the provider refused the token of that webhook.
	BrokenWebhookRefused = "connection.webhook_refused"
)

const (
	// expiryMargin is how long before it expires a token is refreshed, so
	// that it does not expire between Token and the call that uses it.
	expiryMargin = time.Minute
	// lockWait is how long a refresh waits for another refresh of the same
	// connection, which holds its row.
	lockWait = 10 * time.Second
	// saveWait is what a refresh has left, once the provider answered, to
	// save its result.
	saveWait = 5 * time.Second
)

// Tokens gives the connectors valid access tokens.
type Tokens struct {
	store   *Store
	configs map[string]*oauth2.Config // by service id
	// provider calls the token endpoint of a provider: the shared client,
	// without redirect, which would hand a token to another address.
	provider *http.Client
}

// budget bounds a whole refresh: the wait for the lock, the call to the
// provider at its request limit, then saving the result.
func (t *Tokens) budget() time.Duration { return lockWait + t.provider.Timeout + saveWait }

// NewTokens returns a Tokens that refreshes the tokens of store, those of a
// service with its entry of configs, by calling the provider with client, the
// shared client of the process (httpclient.New).
func NewTokens(store *Store, configs map[string]*oauth2.Config, client *http.Client) *Tokens {
	return &Tokens{store: store, configs: configs, provider: httpclient.NoRedirect(client)}
}

// Token returns a valid access token of the user userID for service. It
// refreshes the stored one first when it expires within expiryMargin. It
// returns an error wrapping ErrBlocked when the user must connect the service
// (again); any other error is temporary or a fault of the configuration. No
// error holds a token.
func (t *Tokens) Token(ctx context.Context, userID uuid.UUID, service string) (string, error) {
	// Most calls end here, without a lock.
	c, err := t.store.find(t.store.db.WithContext(ctx), userID, service)
	if err != nil {
		return "", err
	}
	if fresh(c) {
		return c.AccessToken, nil
	}

	var token string
	var refused error // returned once the transaction that records it is committed
	err = t.store.locked(ctx, t.budget(), userID, service, func(ctx, txCtx context.Context, tx *gorm.DB, c *Connection) error {
		if fresh(c) {
			token = c.AccessToken
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err // the caller gave up while waiting for the lock
		}
		var err error
		token, refused, err = t.refresh(txCtx, tx, c)
		return err
	})
	if err != nil {
		return "", err
	}
	if refused != nil {
		return "", refused
	}
	return token, nil
}

// Refused records that the provider refused token, the access token Token gave
// for the user userID and service: the connection is marked broken, because of
// BrokenTokenRefused, so that its user sees it and connects the service again.
// It marks nothing when the connection no longer holds token (the user
// connected again, or a refresh replaced it meanwhile, and the new token was
// not refused), and when it is already broken or missing.
func (t *Tokens) Refused(ctx context.Context, userID uuid.UUID, service, token string) error {
	err := t.store.locked(ctx, t.budget(), userID, service, func(_, txCtx context.Context, tx *gorm.DB, c *Connection) error {
		if c.AccessToken != token {
			return nil
		}
		_, _, err := breakConnection(tx, c, map[string]any{}, BrokenTokenRefused)
		return err
	})
	if errors.Is(err, ErrBlocked) {
		return nil // already broken, or gone: nothing left to mark
	}
	return err
}

// locked reads the connection of the user userID to service with its row
// locked, and calls use with it inside the transaction that holds the lock:
// simultaneous callers wait for the first one, then read what it saved, and a
// deletion waits too. The transaction lasts budget at most. use gets the
// context of the caller, and txCtx, which outlives it: once the provider
// answered, its new refresh token may be the only valid one, so the caller
// giving up must not prevent saving it. It returns an error wrapping
// ErrBlocked when that connection is missing or broken.
func (s *Store) locked(ctx context.Context, budget time.Duration, userID uuid.UUID, service string, use func(ctx, txCtx context.Context, tx *gorm.DB, c *Connection) error) error {
	txCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
	defer cancel()
	return s.db.WithContext(txCtx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", lockWait.Milliseconds())).Error; err != nil {
			return fmt.Errorf("bounding the wait for a connection: %w", err)
		}
		c, err := s.find(tx.Clauses(clause.Locking{Strength: "UPDATE"}), userID, service)
		if err != nil {
			return err
		}
		return use(ctx, txCtx, tx, c)
	})
}

// BreakWebhook marks the connection of the user userID to service as broken
// because of reason, one of BrokenWebhookDeleted and BrokenWebhookRefused:
// the provider says the webhook it created is gone or refused. webhook is the
// one the failing call used, as Webhook gave it: a connection that no longer
// holds it (the user connected again, which replaced the webhook) is not
// marked. It marks nothing, and is no error, for a connection that is
// missing, already broken or without that webhook. No error holds the webhook.
func (s *Store) BreakWebhook(ctx context.Context, userID uuid.UUID, service, reason, webhook string) error {
	if reason != BrokenWebhookDeleted && reason != BrokenWebhookRefused {
		return fmt.Errorf("%q is not a reason a webhook breaks a connection", reason)
	}
	err := s.locked(ctx, lockWait+saveWait, userID, service, func(_, _ context.Context, tx *gorm.DB, c *Connection) error {
		if c.Webhook == nil || *c.Webhook != webhook {
			return nil
		}
		_, _, err := breakConnection(tx, c, map[string]any{}, reason)
		return err
	})
	if errors.Is(err, ErrBlocked) {
		return nil // already broken, or gone: nothing left to mark
	}
	return err
}

// Webhook returns the webhook that the provider created for the connection of
// the user userID to service, as the JSON it was saved as. It never contacts
// the provider and never marks a connection broken: the webhook does not
// depend on the access token, which may have expired. It returns an error
// wrapping ErrBlocked when that connection is missing or broken, and an error
// when it holds no webhook. No error holds the webhook.
func (s *Store) Webhook(ctx context.Context, userID uuid.UUID, service string) (string, error) {
	c, err := s.find(s.db.WithContext(ctx), userID, service)
	if err != nil {
		return "", err
	}
	if c.Webhook == nil {
		return "", fmt.Errorf("the connection to %s holds no webhook", service)
	}
	return *c.Webhook, nil
}

// refresh asks the provider of c for a new access token and saves it through
// tx, which holds the lock on c. When c cannot be refreshed any more, it marks
// c as broken and returns the reason as refused; err is for what must not be
// recorded.
func (t *Tokens) refresh(ctx context.Context, tx *gorm.DB, c *Connection) (token string, refused, err error) {
	if c.RefreshToken == nil {
		if c.ExpiresAt.After(time.Now()) {
			return c.AccessToken, nil, nil // in its last minute, but valid
		}
		return breakConnection(tx, c, map[string]any{}, BrokenExpired)
	}
	config, ok := t.configs[c.Service]
	if !ok {
		return "", nil, fmt.Errorf("refreshing the token of %s: its OAuth2 client is not configured", c.Service)
	}

	callCtx := context.WithValue(ctx, oauth2.HTTPClient, t.provider)
	// Without an access token, the source always asks the provider.
	got, err := config.TokenSource(callCtx, &oauth2.Token{RefreshToken: *c.RefreshToken}).Token()
	if err != nil {
		err = httpclient.Explain(ctx, t.provider, err)
		var answer *oauth2.RetrieveError
		if errors.As(err, &answer) {
			switch answer.ErrorCode {
			case "invalid_grant", "bad_refresh_token": // RFC 6749, and GitHub's own code
				return breakConnection(tx, c, map[string]any{}, BrokenRefreshRefused)
			}
		}
		return "", nil, providerError("refreshing the token of "+c.Service, err)
	}

	changes := map[string]any{
		columnAccess:  t.store.cipher.seal(c, columnAccess, got.AccessToken),
		columnRefresh: t.store.cipher.seal(c, columnRefresh, got.RefreshToken),
		"expires_at":  nil,
	}
	if !got.Expiry.IsZero() {
		changes["expires_at"] = got.Expiry
	}
	if granted := grantedScopes(got, c.Scopes); !includesScopes(granted, c.Scopes) {
		changes["scopes"] = granted
		return breakConnection(tx, c, changes, BrokenScopesReduced)
	}
	if err := update(tx, c, changes); err != nil {
		return "", nil, err
	}
	return got.AccessToken, nil, nil
}

// breakConnection saves changes and marks c as broken because of reason.
func breakConnection(tx *gorm.DB, c *Connection, changes map[string]any, reason string) (token string, refused, err error) {
	changes["broken_reason"] = reason
	if err := update(tx, c, changes); err != nil {
		return "", nil, err
	}
	return "", brokenError(c.Service, reason), nil
}

// update writes changes to the row of c. It never inserts, so it cannot bring
// a deleted connection back.
func update(tx *gorm.DB, c *Connection, changes map[string]any) error {
	if err := tx.Model(c).Updates(changes).Error; err != nil {
		return fmt.Errorf("saving a refreshed connection: %w", err)
	}
	return nil
}

// find reads the connection of the user userID to service through db, the
// database of s or a transaction of it, and decrypts its tokens. It returns an error
// wrapping ErrBlocked when that connection is missing or broken.
func (s *Store) find(db *gorm.DB, userID uuid.UUID, service string) (*Connection, error) {
	var found []Connection
	if err := db.Where("user_id = ? AND service = ?", userID, service).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("reading a connection: %w", err)
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("%w: %s: %s", ErrBlocked, service, ReasonMissing)
	}
	if reason := found[0].BrokenReason; reason != nil {
		return nil, brokenError(service, *reason)
	}
	if err := s.cipher.openTokens(&found[0]); err != nil {
		return nil, err
	}
	return &found[0], nil
}

func brokenError(service, reason string) error {
	return fmt.Errorf("%w: %s: %s (%s)", ErrBlocked, service, ReasonBroken, reason)
}

// fresh reports whether the access token of c may be used as it is.
func fresh(c *Connection) bool {
	return c.ExpiresAt == nil || time.Until(*c.ExpiresAt) > expiryMargin
}

// providerError says why a call to a token endpoint, made while doing,
// failed. It never repeats what the provider sent, which may hold a token.
func providerError(doing string, err error) error {
	var answer *oauth2.RetrieveError
	if errors.As(err, &answer) {
		return fmt.Errorf("%s: the provider answered %d with the error %q", doing, answer.Response.StatusCode, answer.ErrorCode)
	}
	return fmt.Errorf("%s: %w", doing, err)
}

// grantedScopes returns the scopes of token. A provider that leaves them out
// granted those asked for (RFC 6749, 5.1).
func grantedScopes(token *oauth2.Token, asked string) string {
	if scopes, _ := token.Extra("scope").(string); scopes != "" {
		return scopes
	}
	return asked
}

// includesScopes reports whether granted holds every scope of asked.
func includesScopes(granted, asked string) bool {
	list := splitScopes(granted)
	return !slices.ContainsFunc(splitScopes(asked), func(scope string) bool { return !slices.Contains(list, scope) })
}

// splitScopes reads a list of scopes: RFC 6749 separates them with spaces,
// GitHub with commas.
func splitScopes(scopes string) []string {
	return strings.FieldsFunc(scopes, func(r rune) bool { return r == ' ' || r == ',' })
}
