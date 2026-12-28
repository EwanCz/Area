package connections_test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"gorm.io/gorm"

	"github.com/EwanCz/Area/back/internal/connections"
	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/httpclient"
)

const (
	webhookJSON    = `{"id":"123","token":"webhook-secret","channel_id":"456","guild_id":"789"}`
	callbackURL    = "http://localhost:8080/api/connections/discord/callback"
	discordGranted = `{"access_token":"access-new","refresh_token":"refresh-new","token_type":"Bearer","expires_in":604800,"scope":"webhook.incoming","webhook":` + webhookJSON + `}`
)

// discordOf saves a connection of user to discord whose access token expired
// left ago, and returns it as it stands in the table.
func discordOf(t *testing.T, store *connections.Store, user uuid.UUID, expired time.Duration) {
	t.Helper()
	at, refresh, webhook := time.Now().Add(-expired), "refresh-old", webhookJSON
	c := connections.Connection{UserID: user, Service: "discord", AccessToken: "access-old", RefreshToken: &refresh, ExpiresAt: &at, Scopes: "webhook.incoming", Webhook: &webhook}
	if _, err := store.Save(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

// rawWebhook reads the column webhook as the table holds it.
func rawWebhook(t *testing.T, db *gorm.DB, user uuid.UUID) string {
	t.Helper()
	var raw *string
	if err := db.Raw("SELECT webhook FROM connections WHERE user_id = ? AND service = 'discord'", user).Scan(&raw).Error; err != nil {
		t.Fatal(err)
	}
	return text(raw)
}

func TestAWebhookIsStoredEncryptedAndNeverListed(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	discordOf(t, store, bob, time.Hour)
	if raw := rawWebhook(t, db, bob); raw == "<nil>" || strings.Contains(raw, "webhook-secret") || strings.Contains(raw, "456") {
		t.Errorf("the column holds %q, want the encrypted webhook", raw)
	}
	list, err := store.List(t.Context(), bob)
	if err != nil || len(list) != 1 || list[0].Webhook != nil {
		t.Errorf("List() = %+v, %v; want one connection without its webhook", list, err)
	}
	gone, err := store.Delete(t.Context(), bob, "discord")
	if err != nil || gone == nil || text(gone.Webhook) != webhookJSON {
		t.Errorf("Delete() = %+v, %v; want the webhook %s", gone, err, webhookJSON)
	}
}

func TestAWebhookCopiedToAnotherUserDoesNotOpen(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	discordOf(t, store, bob, time.Hour)
	discordOf(t, store, eve, time.Hour)
	err := db.Exec("UPDATE connections SET webhook = (SELECT webhook FROM connections WHERE user_id = ? AND service = 'discord') WHERE user_id = ?", bob, eve).Error
	if err != nil {
		t.Fatal(err)
	}
	if gone, err := store.Delete(t.Context(), eve, "discord"); gone != nil || err != nil {
		t.Errorf("Delete() = %+v, %v; want nothing: the webhook of bob must not open for eve", gone, err)
	}
}

func TestSaveReturnsTheConnectionItReplaced(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	other := "{}"
	first, err := store.Save(t.Context(), connections.Connection{UserID: bob, Service: "discord", AccessToken: "access-1", Webhook: &other})
	if first != nil || err != nil {
		t.Fatalf("the first Save() = %+v, %v; want nothing replaced", first, err)
	}
	discordOf(t, store, bob, time.Hour)
	replaced, err := store.Save(t.Context(), connections.Connection{UserID: bob, Service: "discord", AccessToken: "access-3"})
	if err != nil || replaced == nil || replaced.AccessToken != "access-old" || text(replaced.Webhook) != webhookJSON {
		t.Fatalf("Save() = %+v, %v; want the connection with the webhook %s", replaced, err, webhookJSON)
	}
	if raw := rawWebhook(t, db, bob); raw != "<nil>" {
		t.Errorf("a connection saved without a webhook keeps %q, want none", raw)
	}
}

// discordAuthorizer connects users to discord, which asks for webhook.incoming.
func (p *provider) discordAuthorizer(t *testing.T, db *gorm.DB) *connections.Authorizer {
	t.Helper()
	discord := &oauth2.Config{
		ClientID: "id", ClientSecret: "client-secret", RedirectURL: callbackURL, Scopes: []string{"webhook.incoming"},
		Endpoint: oauth2.Endpoint{AuthURL: "https://provider.example/authorize", TokenURL: p.url, AuthStyle: oauth2.AuthStyleInParams},
	}
	return connections.NewAuthorizer(dbtest.Connections(t, db), map[string]*oauth2.Config{"discord": discord}, httpclient.New(httpclient.Defaults))
}

// startDiscord starts a connection of user and returns the state the provider
// will send back.
func startDiscord(t *testing.T, a *connections.Authorizer, user uuid.UUID) string {
	t.Helper()
	address, err := a.Start(t.Context(), user, "discord")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state")
}

// connectDiscord starts and finishes a connection of user, whose provider
// answered as p does; got has the state of the connection unless it has one.
func connectDiscord(t *testing.T, a *connections.Authorizer, user uuid.UUID, got connections.Callback) (*connections.Connection, error) {
	t.Helper()
	state := startDiscord(t, a, user)
	if got.State == "" {
		got.State = state
	}
	return a.Finish(t.Context(), user, "discord", got)
}

func TestAUserConnectsDiscordAndItsWebhookIsStored(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	p := newProvider(t, answers(http.StatusOK, discordGranted))
	a := p.discordAuthorizer(t, db)
	if replaced, err := connectDiscord(t, a, bob, connections.Callback{Code: "the-code"}); err != nil || replaced != nil {
		t.Fatalf("Finish() = %+v, %v; want a first connection", replaced, err)
	}
	gone, err := dbtest.Connections(t, db).Delete(t.Context(), bob, "discord")
	if err != nil || gone == nil || gone.AccessToken != "access-new" {
		t.Fatalf("the connection is %+v, %v", gone, err)
	}
	for _, want := range []string{`"id":"123"`, `"token":"webhook-secret"`, `"channel_id":"456"`} {
		if !strings.Contains(text(gone.Webhook), want) {
			t.Errorf("the stored webhook is %s, want %s in it", text(gone.Webhook), want)
		}
	}
}

func TestADiscordCallbackWithoutAUsableWebhookConnectsNothing(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]string{
		"no webhook object":               `{"access_token":"a","token_type":"Bearer","scope":"webhook.incoming"}`,
		"a webhook that is not an object": `{"access_token":"a","token_type":"Bearer","scope":"webhook.incoming","webhook":"x"}`,
		"an empty object":                 `{"access_token":"a","token_type":"Bearer","scope":"webhook.incoming","webhook":{}}`,
		"no token":                        `{"access_token":"a","token_type":"Bearer","scope":"webhook.incoming","webhook":{"id":"123"}}`,
		"no id":                           `{"access_token":"a","token_type":"Bearer","scope":"webhook.incoming","webhook":{"token":"t"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store, db, bob, _ := newStore(t)
			p := newProvider(t, answers(http.StatusOK, answer))
			replaced, err := connectDiscord(t, p.discordAuthorizer(t, db), bob, connections.Callback{Code: "the-code"})
			if !errors.Is(err, connections.ErrWebhookMissing) || replaced != nil {
				t.Errorf("Finish() = %+v, %v; want %v", replaced, err, connections.ErrWebhookMissing)
			}
			if got := services(t, store, bob); len(got) != 0 {
				t.Errorf("bob is connected to %v, want nothing", got)
			}
			if err != nil && strings.Contains(err.Error(), "t\"") {
				t.Errorf("the error %q holds a webhook", err)
			}
		})
	}
}

func TestDiscordKeepsTheGenericRefusals(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	p := newProvider(t, answers(http.StatusOK, discordGranted))
	a := p.discordAuthorizer(t, db)
	if _, err := connectDiscord(t, a, bob, connections.Callback{Error: "access_denied"}); !errors.Is(err, connections.ErrConsentRefused) {
		t.Errorf("a refused consent: Finish() = %v, want %v", err, connections.ErrConsentRefused)
	}
	if _, err := connectDiscord(t, a, bob, connections.Callback{State: "forged", Code: "the-code"}); !errors.Is(err, connections.ErrStateInvalid) {
		t.Errorf("a forged state: Finish() = %v, want %v", err, connections.ErrStateInvalid)
	}
	state := startDiscord(t, a, bob)
	if _, err := a.Finish(t.Context(), bob, "discord", connections.Callback{State: state, Code: "the-code"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Finish(t.Context(), bob, "discord", connections.Callback{State: state, Code: "the-code"}); !errors.Is(err, connections.ErrStateInvalid) {
		t.Errorf("a replayed state: Finish() = %v, want %v", err, connections.ErrStateInvalid)
	}
}

func TestConnectingDiscordAgainReturnsTheWebhookItReplaced(t *testing.T) {
	t.Parallel()
	_, db, bob, _ := newStore(t)
	p := newProvider(t, answers(http.StatusOK, strings.Replace(discordGranted, `"id":"123"`, `"id":"999"`, 1)))
	a := p.discordAuthorizer(t, db)
	discordOf(t, dbtest.Connections(t, db), bob, time.Hour)
	replaced, err := connectDiscord(t, a, bob, connections.Callback{Code: "the-code"})
	if err != nil || replaced == nil || !strings.Contains(text(replaced.Webhook), `"id":"123"`) {
		t.Fatalf("Finish() = %+v, %v; want the connection with the first webhook", replaced, err)
	}
	now, err := dbtest.Connections(t, db).Delete(t.Context(), bob, "discord")
	if err != nil || now == nil || !strings.Contains(text(now.Webhook), `"id":"999"`) {
		t.Errorf("the stored connection is %+v, %v; want the second webhook", now, err)
	}
}

// The access token of webhook.incoming lives 7 days and the webhook does not
// depend on it: the connection works whatever the token.
func TestAnExpiredDiscordAccessTokenDoesNotBreakTheConnection(t *testing.T) {
	t.Parallel()
	store, _, bob, _ := newStore(t)
	discordOf(t, store, bob, 8*24*time.Hour)
	if err := store.Ready(t.Context(), bob, []string{"discord"}); err != nil {
		t.Errorf("Ready() = %v, want a working connection", err)
	}
	list, err := store.List(t.Context(), bob)
	if err != nil || len(list) != 1 || list[0].BrokenReason != nil {
		t.Errorf("List() = %+v, %v; want a connection that works", list, err)
	}

	// Even a node that asks for the token refreshes it, and keeps the webhook.
	p := newProvider(t, answers(http.StatusOK, `{"access_token":"access-refreshed","refresh_token":"refresh-new","token_type":"Bearer","expires_in":604800,"scope":"webhook.incoming"}`))
	tokens := connections.NewTokens(store, map[string]*oauth2.Config{"discord": {
		ClientID: "id", ClientSecret: "client-secret", Scopes: []string{"webhook.incoming"},
		Endpoint: oauth2.Endpoint{TokenURL: p.url, AuthStyle: oauth2.AuthStyleInParams},
	}}, httpclient.New(httpclient.Defaults))
	if token, err := tokens.Token(t.Context(), bob, "discord"); err != nil || token != "access-refreshed" {
		t.Fatalf("Token() = %q, %v; want the refreshed token", token, err)
	}
	gone, err := store.Delete(t.Context(), bob, "discord")
	if err != nil || gone == nil || text(gone.Webhook) != webhookJSON {
		t.Errorf("after the refresh the connection is %+v, %v; want the webhook %s kept", gone, err, webhookJSON)
	}
}

func TestWebhookReturnsTheWebhookOfAnExpiredConnectionAndBreaksNothing(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	discordOf(t, store, bob, 8*24*time.Hour) // the access token lives 7 days: one more passed
	row := func() (columns struct {
		AccessToken  string
		BrokenReason *string
	}) {
		if err := db.Raw("SELECT access_token, broken_reason FROM connections WHERE user_id = ?", bob).Scan(&columns).Error; err != nil {
			t.Fatal(err)
		}
		return columns
	}
	before := row()
	got, err := store.Webhook(t.Context(), bob, "discord")
	if err != nil || got != webhookJSON {
		t.Fatalf("Webhook() = %q, %v; want %s", got, err, webhookJSON)
	}
	// A refresh seals the new token with a new random nonce: the same bytes
	// mean that nothing was written.
	if after := row(); after.AccessToken != before.AccessToken || after.BrokenReason != nil {
		t.Errorf("the row changed: broken_reason = %v, access_token rewritten = %v", text(after.BrokenReason), after.AccessToken != before.AccessToken)
	}
}

func TestWebhookRefusesWhatIsNotAWorkingConnectionWithAWebhook(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	discordOf(t, store, bob, time.Hour)
	connect(t, db, bob, "github") // a connection with no webhook
	cases := map[string]struct {
		user    uuid.UUID
		service string
		blocked bool
	}{
		"nobody connected":         {eve, "discord", true},
		"another service":          {bob, "gmail", true},
		"a connection without one": {bob, "github", false},
	}
	for name, c := range cases {
		got, err := store.Webhook(t.Context(), c.user, c.service)
		if err == nil || got != "" || errors.Is(err, connections.ErrBlocked) != c.blocked {
			t.Errorf("%s: Webhook() = %q, %v; want an error, blocked = %v", name, got, err, c.blocked)
		}
	}
	if err := db.Exec("UPDATE connections SET broken_reason = 'connection.refresh_refused' WHERE service = 'discord'").Error; err != nil {
		t.Fatal(err)
	}
	if got, err := store.Webhook(t.Context(), bob, "discord"); !errors.Is(err, connections.ErrBlocked) || got != "" {
		t.Errorf("a broken connection: Webhook() = %q, %v; want ErrBlocked and no webhook", got, err)
	}
}

// discordReason reads why the connection of user to discord is broken.
func discordReason(t *testing.T, db *gorm.DB, user uuid.UUID) string {
	t.Helper()
	var reason *string
	if err := db.Raw("SELECT broken_reason FROM connections WHERE user_id = ? AND service = 'discord'", user).Scan(&reason).Error; err != nil {
		t.Fatal(err)
	}
	return text(reason)
}

func TestAWebhookDiscordRefusesMarksItsConnectionBroken(t *testing.T) {
	t.Parallel()
	for _, reason := range []string{connections.BrokenWebhookDeleted, connections.BrokenWebhookRefused} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()
			store, db, bob, eve := newStore(t)
			discordOf(t, store, bob, time.Hour)
			discordOf(t, store, eve, time.Hour)
			connect(t, db, bob, "github")

			if err := store.BreakWebhook(t.Context(), bob, "discord", reason, webhookJSON); err != nil {
				t.Fatal(err)
			}
			if got := discordReason(t, db, bob); got != reason {
				t.Errorf("broken reason = %s, want %s", got, reason)
			}
			if err := store.Ready(t.Context(), bob, []string{"discord"}); !errors.Is(err, connections.ErrBlocked) {
				t.Errorf("Ready(discord) = %v, want blocked", err)
			}
			// Neither another service of bob nor the same service of another user.
			if err := store.Ready(t.Context(), bob, []string{"github"}); err != nil {
				t.Errorf("Ready(github) = %v, want nil", err)
			}
			if got := discordReason(t, db, eve); got != "<nil>" {
				t.Errorf("another user's connection is broken: %s", got)
			}
		})
	}
}

// A webhook read before the user connected again must not break the new connection.
func TestAWebhookThatNoLongerIsTheStoredOneBreaksNothing(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	discordOf(t, store, bob, time.Hour)

	old := `{"id":"1","token":"replaced-webhook-secret","channel_id":"456","guild_id":"789"}`
	if err := store.BreakWebhook(t.Context(), bob, "discord", connections.BrokenWebhookDeleted, old); err != nil {
		t.Fatal(err)
	}
	if got := discordReason(t, db, bob); got != "<nil>" {
		t.Errorf("the connection was broken for %s, though it holds another webhook", got)
	}
}

func TestBreakingAMissingOrBrokenConnectionIsNotAnErrorAndKeepsTheFirstReason(t *testing.T) {
	t.Parallel()
	store, db, bob, eve := newStore(t)
	discordOf(t, store, eve, time.Hour)
	if err := store.BreakWebhook(t.Context(), eve, "discord", connections.BrokenWebhookRefused, webhookJSON); err != nil {
		t.Fatal(err)
	}

	if err := store.BreakWebhook(t.Context(), bob, "discord", connections.BrokenWebhookDeleted, webhookJSON); err != nil {
		t.Errorf("a missing connection: BreakWebhook() = %v, want nil", err)
	}
	// Twice, as two workflows posting at once both learn it.
	if err := store.BreakWebhook(t.Context(), eve, "discord", connections.BrokenWebhookDeleted, webhookJSON); err != nil {
		t.Errorf("a broken connection: BreakWebhook() = %v, want nil", err)
	}
	if got := discordReason(t, db, eve); got != connections.BrokenWebhookRefused {
		t.Errorf("broken reason = %s, want %s kept: the first reason is the one the user is shown", got, connections.BrokenWebhookRefused)
	}
}

func TestBreakWebhookKnowsTwoReasonsOnly(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	discordOf(t, store, bob, time.Hour)
	for _, reason := range []string{"", "connection.expired", "connection.anything", "<script>"} {
		if err := store.BreakWebhook(t.Context(), bob, "discord", reason, webhookJSON); err == nil {
			t.Errorf("BreakWebhook(%q) = nil, want an error", reason)
		}
	}
	if got := discordReason(t, db, bob); got != "<nil>" {
		t.Errorf("broken reason = %s, want the connection untouched", got)
	}
}

// Two workflows posting in the same channel both learn that the webhook is gone.
func TestTwoBreaksAtOnceMarkTheConnectionOnce(t *testing.T) {
	t.Parallel()
	store, db, bob, _ := newStore(t)
	discordOf(t, store, bob, time.Hour)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			errs <- store.BreakWebhook(t.Context(), bob, "discord", connections.BrokenWebhookDeleted, webhookJSON)
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Errorf("BreakWebhook() = %v, want nil", err)
		}
	}
	if got := discordReason(t, db, bob); got != connections.BrokenWebhookDeleted {
		t.Errorf("broken reason = %s, want %s", got, connections.BrokenWebhookDeleted)
	}
}
