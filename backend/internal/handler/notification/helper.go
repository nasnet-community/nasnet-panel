package notification

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"nasnet-panel/internal/db"
)

const (
	maxTitleLength   = 120
	maxMessageLength = 1000

	defaultPageSize = 50
)

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)

var errInvalidKey = errors.New("key must be up to 64 letters, digits, dots, colons, dashes or underscores, starting with a letter or digit")

// normalize trims the request, fills in the default severity and checks it.
func (r *CreateRequest) normalize() error {
	r.Title = strings.TrimSpace(r.Title)
	r.Message = strings.TrimSpace(r.Message)
	if r.Severity == "" {
		r.Severity = db.SeverityInfo
	}

	switch r.Severity {
	case db.SeverityInfo, db.SeverityWarning, db.SeverityCritical:
	default:
		return errors.New("severity must be info, warning or critical")
	}
	if r.Title == "" {
		return errors.New("title is required")
	}
	if utf8.RuneCountInString(r.Title) > maxTitleLength {
		return fmt.Errorf("title is longer than %d characters", maxTitleLength)
	}
	if utf8.RuneCountInString(r.Message) > maxMessageLength {
		return fmt.Errorf("message is longer than %d characters", maxMessageLength)
	}
	if r.Key != "" && !keyPattern.MatchString(r.Key) {
		return errInvalidKey
	}
	return nil
}

func toResponse(n *db.Notification) Notification {
	response := Notification{
		ID:         fmt.Sprint(n.ID),
		Source:     n.Source,
		SourceName: n.SourceName,
		Severity:   n.Severity,
		Title:      n.Title,
		Message:    n.Message,
		Code:       n.Code,
		CreatedAt:  n.CreatedAt,
		Read:       n.ReadAt != nil,
	}
	if n.Code != "" && json.Valid([]byte(n.Params)) {
		response.Params = json.RawMessage(n.Params)
	}
	if n.ResolvedAt != nil {
		response.ResolvedAt = *n.ResolvedAt
	}
	return response
}

func toResponses(notifications []db.Notification) []Notification {
	responses := make([]Notification, 0, len(notifications))
	for i := range notifications {
		responses = append(responses, toResponse(&notifications[i]))
	}
	return responses
}
