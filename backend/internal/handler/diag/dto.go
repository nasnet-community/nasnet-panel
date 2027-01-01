package diag

// FixFindingRequest names the finding to fix by the code and link the check returned.
type FixFindingRequest struct {
	Code string `json:"code" example:"wan.noAddress"`
	Link string `json:"link" example:"foreign"`
}
