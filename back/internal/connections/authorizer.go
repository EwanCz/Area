package connections

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"gorm.io/gorm/clause"

	"github.com/EwanCz/Area/back/internal/httpclient"
)

const (
	// authorizationLifetime is how long a user has to consent at the provider.
	authorizationLifetime = 10 * time.Minute
	// finishBudget bounds the exchange of a code and saving its result; it is
	// shorter than the 10 s requests in flight get when the API stops.
	finishBudget = 8 * time.Second
)

var (
	// ErrNotConnectable is returned for a service that does not exist or whose
	// OAuth2 client is not configured.
	ErrNotConnectable = errors.New("service not connectable")
	// ErrStateInvalid is returned for a state that names no connection its
	// user is making: unknown, already used, expired, or another user's.
	ErrStateInvalid = errors.New("no such authorization")
	// ErrConsentRefused is returned when the user refused at the provider.
	ErrConsentRefused = errors.New("consent refused")
	// ErrScopesMissing is returned when the user allowed only a part of what
	// the service asks for.
	ErrScopesMissing = errors.New("scopes missing")
	// ErrWebhookMissing is returned when the provider created no usable
	// webhook although the scope asked for one.
	ErrWebhookMissing = errors.New("webhook missing")
)

// scopeWebhook is the scope that makes the provider create a webhook with the
// consent and send it in the token response (Discord's webhook.incoming).
const scopeWebhook = "webhook.incoming"

// authorization is a connection a user started, as stored in the table
// authorizations.
type authorization struct {
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey"`
	Service   string    `gorm:"primaryKey"`
	StateHash []byte    // SHA-256 of the state; the state itself is never stored
	Verifier  string
	ExpiresAt time.Time
}

// Callback is what a provider sends a user back with.
type Callback struct {
	State, Code string
	Error       string // a code of RFC 6749, 4.1.2.1; empty when the user consented
}

// Authorizer connects users to services, with the OAuth2 authorization code
// flow and PKCE.
type Authorizer struct {
	store   *Store
	configs map[string]*oauth2.Config // by service id
	// provider calls the token endpoint of a provider, as Tokens does.
	provider *http.Client
}

// NewAuthorizer returns an Authorizer that saves the connections in store. It
// connects the services of configs that have a redirect URL, and exchanges
// their codes by calling the provider with client, the shared client of the
// process (httpclient.New).
func NewAuthorizer(store *Store, configs map[string]*oauth2.Config, client *http.Client) *Authorizer {
	a := &Authorizer{store: store, configs: map[string]*oauth2.Config{}, provider: httpclient.NoRedirect(client)}
	for service, config := range configs {
		if config.RedirectURL != "" {
			a.configs[service] = config
		}
	}
	return a
}

// CheckAddresses returns an error unless the redirect URL of every service of
// configs that has one, and returnURL as soon as one has, is an address a
// browser can be sent to. Users are never sent to any other.
func CheckAddresses(configs map[string]*oauth2.Config, returnURL string) error {
	var errs []error
	connectable := false
	for service, config := range configs {
		if config.RedirectURL != "" {
			connectable = true
			errs = append(errs, checkAddress("the redirect URL of "+service, config.RedirectURL))
		}
	}
	if connectable {
		errs = append(errs, checkAddress("CONNECTIONS_RETURN_URL", returnURL))
	}
	return errors.Join(errs...)
}

func checkAddress(name, address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(address, "?#") {
		return fmt.Errorf("%s is %q: want an http or https address without a query", name, address)
	}
	return nil
}

// Connectable reports whether users can connect service.
func (a *Authorizer) Connectable(service string) bool { return a.configs[service] != nil }

// Start returns the address of the provider where the user userID allows the
// product to use service. Only the last one given to a user for a service
// works, once, for authorizationLifetime.
func (a *Authorizer) Start(ctx context.Context, userID uuid.UUID, service string) (string, error) {
	config, ok := a.configs[service]
	if !ok {
		return "", ErrNotConnectable
	}
	state, verifier := rand.Text(), oauth2.GenerateVerifier()
	err := a.store.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "service"}},
		UpdateAll: true,
	}).Create(&authorization{
		UserID: userID, Service: service, StateHash: hashState(state),
		Verifier: verifier, ExpiresAt: time.Now().Add(authorizationLifetime),
	}).Error
	if err != nil {
		return "", fmt.Errorf("starting an authorization: %w", err)
	}
	return config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)), nil
}

// Finish saves the connection of the user userID to service that its provider
// sent back as got, in place of the one they had, which it returns (see
// Store.Save). userID must come from the session of the request: a user who
// followed the address another one got from Start must not give that other
// one their account.
func (a *Authorizer) Finish(ctx context.Context, userID uuid.UUID, service string, got Callback) (replaced *Connection, err error) {
	config, ok := a.configs[service]
	if !ok {
		return nil, ErrNotConnectable
	}
	// A code works once: a browser that leaves must not lose its tokens.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishBudget)
	defer cancel()

	verifier, err := a.take(ctx, userID, service, got.State)
	switch {
	case err != nil:
		return nil, err
	case got.Error == "access_denied":
		return nil, ErrConsentRefused
	case got.Error != "" || got.Code == "":
		return nil, fmt.Errorf("connecting %s: the provider sent no code and the error %.64q", service, got.Error)
	}

	callCtx := context.WithValue(ctx, oauth2.HTTPClient, a.provider)
	token, err := config.Exchange(callCtx, got.Code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, providerError("connecting "+service, httpclient.Explain(ctx, a.provider, err))
	}
	c := Connection{UserID: userID, Service: service, AccessToken: token.AccessToken}
	if token.RefreshToken != "" {
		c.RefreshToken = &token.RefreshToken
	}
	if !token.Expiry.IsZero() {
		c.ExpiresAt = &token.Expiry
	}
	asked := strings.Join(config.Scopes, " ")
	c.Scopes = grantedScopes(token, asked)
	if !includesScopes(c.Scopes, asked) {
		return nil, ErrScopesMissing
	}
	if slices.Contains(config.Scopes, scopeWebhook) {
		webhook, ok := webhookOf(token)
		if !ok {
			return nil, ErrWebhookMissing
		}
		c.Webhook = &webhook
	}
	return a.store.Save(ctx, c)
}

// webhookOf returns the webhook object of the token response as JSON, when it
// holds the id and the token of a webhook.
func webhookOf(token *oauth2.Token) (string, bool) {
	object, _ := token.Extra("webhook").(map[string]any)
	if id, _ := object["id"].(string); id == "" {
		return "", false
	}
	if secret, _ := object["token"].(string); secret == "" {
		return "", false
	}
	encoded, err := json.Marshal(object)
	return string(encoded), err == nil
}

// take deletes the authorization of state, which must be live and started by
// the user userID for service, and returns its verifier. It is one statement,
// so a state works once.
func (a *Authorizer) take(ctx context.Context, userID uuid.UUID, service, state string) (verifier string, err error) {
	var taken []authorization
	err = a.store.db.WithContext(ctx).Clauses(clause.Returning{}).
		Where("user_id = ? AND service = ? AND state_hash = ? AND expires_at > ?", userID, service, hashState(state), time.Now()).
		Delete(&taken).Error
	if err != nil {
		return "", fmt.Errorf("finishing an authorization: %w", err)
	}
	if len(taken) == 0 {
		return "", ErrStateInvalid
	}
	return taken[0].Verifier, nil
}

func hashState(state string) []byte {
	sum := sha256.Sum256([]byte(state))
	return sum[:]
}
