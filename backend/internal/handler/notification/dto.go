// Package notification holds the notification handlers: the list the panel shows, and the
// endpoints plugins add to and read it with.
package notification

import "encoding/json"

// Notification is one entry of the notification list. Read is about people: a plugin fetching the
// list leaves it alone. ResolvedAt is set once the problem behind it is gone.
type Notification struct {
	ID         string          `json:"id"`
	Source     string          `json:"source"`               // "panel" or the id of the plugin
	SourceName string          `json:"sourceName,omitempty"` // the plugin's display name
	Severity   string          `json:"severity"`             // info, warning or critical
	Title      string          `json:"title"`                // English, and empty on a plugin's
	Message    string          `json:"message"`
	Code       string          `json:"code,omitempty"` // names the text, which the frontend translates
	Params     json.RawMessage `json:"params,omitempty" swaggertype:"object,string"`
	CreatedAt  string          `json:"createdAt"`
	Read       bool            `json:"read"`
	ResolvedAt string          `json:"resolvedAt,omitempty"`
}

// CreateRequest is the request body for POST /api/plugin-api/notifications. The panel has the text
// of each of the plugin's codes, in every language.
type CreateRequest struct {
	Code     string            `json:"code"`
	Params   map[string]string `json:"params,omitempty"`   // values the text needs, like a name
	Severity string            `json:"severity,omitempty"` // info (the default), warning or critical
	Key      string            `json:"key,omitempty"`      // names the problem, so repeats update one notification
}
