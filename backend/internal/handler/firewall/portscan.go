package firewall

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/portscan"
	"nasnet-panel/pkg/routeros"

	"github.com/labstack/echo/v4"
)

// PortScanResponse is the state of port scan detection. Partial is true when only some of its
// firewall rules are on the router, for example after someone changed them there.
type PortScanResponse struct {
	Enabled bool                      `json:"enabled"`
	Partial bool                      `json:"partial"`
	Blocked []PortScanBlockedResponse `json:"blocked"`
}

// PortScanBlockedResponse is an address blocked for a port scan. Name is that of a home device, if it has one.
type PortScanBlockedResponse struct {
	ID        string `json:"id"                example:"*1A"`
	Address   string `json:"address"           example:"203.0.113.7"`
	Source    string `json:"source"            example:"internet" enums:"internet,home"`
	Name      string `json:"name,omitempty"    example:"living-room-tv"`
	Timeout   string `json:"timeout,omitempty" example:"23h59m10s"`
	BlockedAt string `json:"blockedAt"         example:"2026-12-31 12:00:00"`
}

// SetPortScanRequest is the request body for PUT /api/firewall/port-scan.
type SetPortScanRequest struct {
	Enabled *bool `json:"enabled"`
}

// HandleGetPortScan godoc
// @Summary Get the port scan detection status
// @Description Reports whether the router detects port scans of it, and the addresses it is blocking for one.
// @Tags Firewall
// @Produce json
// @Security BearerAuth
// @Success 200 {object} common.Response{data=PortScanResponse} "Port scan detection status"
// @Failure 401 {object} common.Response "Unauthorized"
// @Failure 500 {object} common.Response "Internal server error"
// @Router /api/firewall/port-scan [get].
func HandleGetPortScan(c echo.Context) error {
	client, err := common.GetRouterOSClient(c)
	if err != nil {
		return err
	}
	return respondPortScan(c, client, "Port scan detection status retrieved")
}

// HandleSetPortScan godoc
// @Summary Turn port scan detection on or off
// @Description Turning it on adds firewall rules that block an address from opening new connections after it
// @Description scanned the router's ports: for 1 day when it is on the internet, for 1 hour when it is in the
// @Description home network. Rules that are already there are replaced. Turning it off removes the rules and
// @Description unblocks every address. Returns 409 when the router has no WAN and LAN interface lists.
// @Tags Firewall
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body SetPortScanRequest true "Detection setting"
// @Success 200 {object} common.Response{data=PortScanResponse} "Detection setting applied"
// @Failure 400 {object} common.Response "Bad request"
// @Failure 401 {object} common.Response "Unauthorized"
// @Failure 409 {object} common.Response "The router is not set up yet"
// @Failure 500 {object} common.Response "Internal server error"
// @Router /api/firewall/port-scan [put].
func HandleSetPortScan(c echo.Context) error {
	var req SetPortScanRequest
	if err := c.Bind(&req); err != nil {
		return common.ErrorResponse(c, http.StatusBadRequest, "Invalid request", err)
	}
	if req.Enabled == nil {
		return common.ErrorResponse(c, http.StatusBadRequest, "enabled is required", nil)
	}

	client, err := common.GetRouterOSClient(c)
	if err != nil {
		return err
	}

	// opened first, so that the router is not changed when the setting can't be stored
	conn, err := common.DatabaseForClient(c.Request().Context(), client)
	if err != nil {
		return portScanError(c, "Failed to open the router database", err)
	}
	if err := portscan.Set(c.Request().Context(), client, conn, *req.Enabled); err != nil {
		switch {
		case errors.Is(err, portscan.ErrNoInterfaceLists):
			return common.ErrorResponse(c, http.StatusConflict, "Set up the router before turning on port scan detection", err)
		case errors.Is(err, portscan.ErrNotSaved):
			return portScanError(c, "The router was changed, but the setting was not saved. Try again", err)
		default:
			return portScanError(c, "Failed to change port scan detection", err)
		}
	}

	return respondPortScan(c, client, "Port scan detection setting applied")
}

// HandleUnblockPortScanAddress godoc
// @Summary Unblock an address that was blocked for a port scan
// @Description The address is blocked again if it scans the router again.
// @Tags Firewall
// @Produce json
// @Security BearerAuth
// @Param id path string true "RouterOS entry id" example(*1A)
// @Success 200 {object} common.Response "Address unblocked"
// @Failure 400 {object} common.Response "Invalid id"
// @Failure 401 {object} common.Response "Unauthorized"
// @Failure 404 {object} common.Response "Blocked address not found"
// @Failure 500 {object} common.Response "Internal server error"
// @Router /api/firewall/port-scan/blocked/{id} [delete].
func HandleUnblockPortScanAddress(c echo.Context) error {
	id := c.Param("id")
	if !routerOSIDPattern.MatchString(id) {
		return common.ErrorResponse(c, http.StatusBadRequest, "Invalid entry id", fmt.Errorf("%q is not a RouterOS id", id))
	}

	client, err := common.GetRouterOSClient(c)
	if err != nil {
		return err
	}

	blocked, err := portscan.ListBlocked(client)
	if err != nil {
		return portScanError(c, "Failed to read the blocked addresses", err)
	}
	if !slices.ContainsFunc(blocked, func(b portscan.Blocked) bool { return b.ID == id }) {
		return common.ErrorResponse(c, http.StatusNotFound, "Blocked address not found",
			fmt.Errorf("no address %s is blocked for a port scan", id))
	}
	if err := client.RemoveFirewallAddressListItem(id); err != nil {
		return portScanError(c, "Failed to unblock the address", err)
	}

	return common.SimpleSuccessResponse(c, http.StatusOK, "Address unblocked")
}

func respondPortScan(c echo.Context, client *routeros.Client, message string) error {
	enabled, partial, err := portscan.Status(client)
	if err != nil {
		return portScanError(c, "Failed to read the port scan detection rules", err)
	}
	blocked, err := portscan.ListBlocked(client)
	if err != nil {
		return portScanError(c, "Failed to read the blocked addresses", err)
	}
	names, err := portscan.DeviceNames(client, blocked)
	if err != nil {
		c.Logger().Errorf("Failed to read the names of the blocked devices: %v", err)
	}

	response := PortScanResponse{Enabled: enabled, Partial: partial, Blocked: make([]PortScanBlockedResponse, 0, len(blocked))}
	for i := range blocked {
		entry := PortScanBlockedResponse{
			ID: blocked[i].ID, Address: blocked[i].Address, Source: string(blocked[i].Source),
			Timeout: blocked[i].Timeout, BlockedAt: blocked[i].CreationTime,
		}
		if blocked[i].Source == portscan.SourceHome {
			entry.Name = names[blocked[i].Address]
		}
		response.Blocked = append(response.Blocked, entry)
	}
	return common.SuccessResponse(c, http.StatusOK, message, response)
}

func portScanError(c echo.Context, message string, err error) error {
	if common.IsCredentialError(err) {
		return common.ErrorResponse(c, http.StatusUnauthorized, "Invalid RouterOS credentials", err)
	}
	return common.ErrorResponse(c, http.StatusInternalServerError, message, err)
}
