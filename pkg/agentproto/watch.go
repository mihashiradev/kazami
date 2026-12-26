package agentproto

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
)

// WatchChannel is a channel of the hub that was given to an agent: it writes there if the hub itself is
// down. The fields mean the same as in the settings of a channel.
type WatchChannel struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Secret   string `json:"secret,omitempty"`
	Lang     string `json:"lang,omitempty"`
	Resolved bool   `json:"resolved,omitempty"` // tell also that the hub is back

	Chat   string `json:"chat,omitempty"`
	URL    string `json:"url,omitempty"`
	Source string `json:"source,omitempty"`
	Topic  string `json:"topic,omitempty"`
	User   string `json:"user,omitempty"`
	Room   string `json:"room,omitempty"`
}

// WatchTypes are the types of channels that agents can write to. For letters they would need a mail server.
var WatchTypes = []string{"telegram", "slack", "discord", "teams", "mattermost", "matrix", "ntfy", "gotify", "pushover", "webhook", "pagerduty", "incidentio"}

// ErrWatchChannels means that the text was not made by a hub, or was cut.
var ErrWatchChannels = errors.New("not a list of channels")

// EncodeWatch writes channels as one word that needs no quotes in a command or a file.
func EncodeWatch(list []WatchChannel) string {
	raw, _ := json.Marshal(list) //nolint:gosec // texts always encode; the agent needs the secrets, this is what the list is for
	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeWatch reads what EncodeWatch has written.
func DecodeWatch(text string) ([]WatchChannel, error) {
	raw, err := base64.RawURLEncoding.DecodeString(text)
	var out []WatchChannel
	if err != nil || json.Unmarshal(raw, &out) != nil || len(out) == 0 {
		return nil, ErrWatchChannels
	}
	for _, c := range out {
		if c.ID == "" || !slices.Contains(WatchTypes, c.Type) {
			return nil, ErrWatchChannels
		}
	}
	return out, nil
}
