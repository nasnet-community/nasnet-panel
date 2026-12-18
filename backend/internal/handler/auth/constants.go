// Package auth holds the auth API group handlers: login and logout.
package auth

import "time"

const (
	tokenType             = "Bearer"
	resumeReconfigTimeout = time.Minute
)
