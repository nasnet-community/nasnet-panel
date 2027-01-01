package diag

import (
	"time"

	"nasnet-panel/internal/troubleshoot"
)

// FixFindingRequest names the finding to fix by the code and link the check returned.
type FixFindingRequest struct {
	Code string `json:"code" example:"wan.noAddress"`
	Link string `json:"link" example:"foreign"`
}

// LastChecks is the latest check of a router.
type LastChecks struct {
	CheckedAt time.Time            `json:"checkedAt"`
	Report    *troubleshoot.Report `json:"report"`
}
