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
	Title      string          `json:"title"`
	Message    string          `json:"message"`
	Code       string          `json:"code,omitempty"` // set on the panel's own, for translating them
	Params     json.RawMessage `json:"params,omitempty" swaggertype:"object,string"`
	CreatedAt  string          `json:"createdAt"`
	Read       bool            `json:"read"`
	ResolvedAt string          `json:"resolvedAt,omitempty"`
}

// CreateRequest is the request body for POST /api/plugin-api/notifications.
type CreateRequest struct {
	Title    string `json:"title"`
	Message  string `json:"message,omitempty"`
	Severity string `json:"severity,omitempty"` // info (the default), warning or critical
	Key      string `json:"key,omitempty"`      // names the problem, so repeats update one notification
}
