package notification

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"unicode/utf8"

	"nasnet-panel/internal/db"
)

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)

// A code and a param name are used in translation keys, so neither may have a dot or a colon.
var (
	codePattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	paramNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,31}$`)
)

var errInvalidKey = errors.New("key must be up to 64 letters, digits, dots, colons, dashes or underscores, starting with a letter or digit")

// normalize fills in the default severity and checks the request.
func (r *CreateRequest) normalize() error {
	if r.Severity == "" {
		r.Severity = db.SeverityInfo
	}

	switch r.Severity {
	case db.SeverityInfo, db.SeverityWarning, db.SeverityCritical:
	default:
		return errors.New("severity must be info, warning or critical")
	}
	if !codePattern.MatchString(r.Code) {
		return errors.New("code is required, as up to 64 lowercase letters, digits or dashes, starting with a letter or digit")
	}
	if len(r.Params) > maxParams {
		return fmt.Errorf("there are more than %d params", maxParams)
	}
	for name, value := range r.Params {
		if !paramNamePattern.MatchString(name) {
			return errors.New("a param name must be up to 32 letters or digits, starting with a letter")
		}
		if utf8.RuneCountInString(value) > maxParamLength {
			return fmt.Errorf("param %s is longer than %d characters", name, maxParamLength)
		}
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
