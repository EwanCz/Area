package discord

import (
	"encoding/json"
	"errors"
	"net/url"
)

// defaultAPI is the address of Discord's HTTP API.
const defaultAPI = "https://discord.com/api"

// webhook is what the product keeps of the webhook Discord creates with the
// consent: the two values that name it and authorize a call to it, and the
// server and the channel it posts in.
type webhook struct {
	ID        string `json:"id"`
	Token     string `json:"token"`
	GuildID   string `json:"guild_id"`
	ChannelID string `json:"channel_id"`
}

// readWebhook reads the webhook stored with a connection, as the JSON of the
// token response. The error never holds what was read, which is a credential.
func readWebhook(stored string) (webhook, error) {
	var w webhook
	if err := json.Unmarshal([]byte(stored), &w); err != nil || w.ID == "" || w.Token == "" {
		return webhook{}, errors.New("the stored webhook cannot be read")
	}
	return w, nil
}

// address is the address of the webhook in the API at base. It holds the token
// of the webhook: it is never put in an error, a log or a run record.
func (w webhook) address(base string) string {
	return base + "/webhooks/" + url.PathEscape(w.ID) + "/" + url.PathEscape(w.Token)
}
