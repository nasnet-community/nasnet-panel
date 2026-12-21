package auth

import (
	"errors"
	"time"
)

// Token settings.
const (
	BearerScheme = "Bearer"
	BasicScheme  = "Basic"
	// RouterOSHostHeader is the HTTP header name for the RouterOS host.
	RouterOSHostHeader = "X-RouterOS-Host"
	SessionTTL         = 8 * time.Hour
	SigningKeyBytes    = 32
)

var (
	// ErrInvalidBearerFormat indicates invalid Authorization header format for a token.
	ErrInvalidBearerFormat = errors.New("invalid Authorization header format, expected 'Bearer <token>'")
	// ErrInvalidToken indicates a token that is malformed, expired or not signed by this server.
	ErrInvalidToken = errors.New("invalid or expired token")
	// ErrSessionNotFound indicates a valid token whose session was revoked or lost on restart.
	ErrSessionNotFound = errors.New("session not found, log in again")
	// ErrInvalidAuthFormat indicates invalid Authorization header format for Basic credentials.
	ErrInvalidAuthFormat = errors.New("invalid Authorization header format, expected 'Basic <base64>'")
	// ErrInvalidBase64 indicates invalid base64 encoding in Authorization header.
	ErrInvalidBase64 = errors.New("invalid base64 encoding in Authorization header")
	// ErrInvalidCredentialFormat indicates invalid credential format.
	ErrInvalidCredentialFormat = errors.New("invalid credential format, expected 'username:password'")
	// ErrMissingRouterOSHost indicates missing X-RouterOS-Host header.
	ErrMissingRouterOSHost = errors.New("missing X-RouterOS-Host header")
	// ErrMissingAuth indicates missing Authorization header.
	ErrMissingAuth = errors.New("missing Authorization header")
)
