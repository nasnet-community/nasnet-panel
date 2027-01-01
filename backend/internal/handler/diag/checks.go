package diag

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/troubleshoot"
	"nasnet-panel/pkg/routeros"

	"github.com/labstack/echo/v4"
)

const (
	checksTimeout = 90 * time.Second
	fixTimeout    = 4 * time.Minute
)

// checkedRouters holds the routers a check or fix is running on, so two of them can't get in each other's way.
var checkedRouters sync.Map

// HandleRunChecks checks the router for connection problems.
// @Summary Check the router for connection problems
// @Description Checks the cable, address and internet of each WAN link, the VPN clients, DNS, the clock, the domestic
// @Description address list and the leak guards. It only reads from the router and sends test pings, and takes up to a
// @Description minute. "findings" starts with the root cause and leaves out the problems another finding explains.
// @Description "checks" gives the result of every part: ok, problem, skipped or unknown.
// @Tags Diagnostics
// @Security BearerAuth
// @Produce json
// @Success 200 {object} common.Response{data=troubleshoot.Report}
// @Failure 401 {object} common.Response
// @Failure 409 {object} common.Response "A check or fix is already running"
// @Failure 500 {object} common.Response
// @Router /api/diag/checks [post].
func HandleRunChecks(c echo.Context) error {
	return withCheckedRouter(c, checksTimeout, func(ctx context.Context, client *routeros.Client) error {
		report, err := troubleshoot.Run(ctx, client)
		if err != nil {
			return checkError(c, "Failed to check the router", err)
		}
		return common.SuccessResponse(c, http.StatusOK, "Router checked", report)
	})
}

// HandleFixFinding fixes one finding of the check.
// @Summary Fix a problem the check found
// @Description Fixes the finding with the code and link, when it still exists and has a fix, and checks the router again.
// @Description "fixed" tells whether the problem is gone and "report" is the new check. "started" is true for a fix that
// @Description keeps running on the router, such as loading the domestic address list.
// @Tags Diagnostics
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body FixFindingRequest true "Finding to fix"
// @Success 200 {object} common.Response{data=troubleshoot.Outcome}
// @Failure 400 {object} common.Response "Unknown request or no fix for the finding"
// @Failure 401 {object} common.Response
// @Failure 409 {object} common.Response "A check or fix is already running"
// @Failure 500 {object} common.Response
// @Router /api/diag/checks/fix [post].
func HandleFixFinding(c echo.Context) error {
	var request FixFindingRequest
	if err := c.Bind(&request); err != nil || !troubleshoot.Known(request.Code, request.Link) {
		return common.ErrorResponse(c, http.StatusBadRequest, "Invalid request", err)
	}
	return withCheckedRouter(c, fixTimeout, func(ctx context.Context, client *routeros.Client) error {
		outcome, err := troubleshoot.Repair(ctx, client, request.Code, request.Link)
		if errors.Is(err, troubleshoot.ErrNoFix) {
			return common.ErrorResponse(c, http.StatusBadRequest, "This problem has no automatic fix", err)
		}
		if err != nil {
			return checkError(c, "Failed to fix the problem", err)
		}
		return common.SuccessResponse(c, http.StatusOK, "Fix finished", outcome)
	})
}

// withCheckedRouter runs fn on a connection of its own, so the test pings don't hold up the other requests.
func withCheckedRouter(c echo.Context, timeout time.Duration, fn func(context.Context, *routeros.Client) error) error {
	shared, err := common.GetRouterOSClient(c)
	if err != nil {
		return err
	}
	endpoint := shared.Endpoint()
	if _, busy := checkedRouters.LoadOrStore(endpoint, true); busy {
		return common.ErrorResponse(c, http.StatusConflict, "A check is already running on this router", nil)
	}
	defer checkedRouters.Delete(endpoint)

	ctx, cancel := context.WithTimeout(c.Request().Context(), timeout)
	defer cancel()
	client, release, err := shared.Bound(ctx)
	if err != nil {
		return checkError(c, "Failed to connect to the router", err)
	}
	defer release()
	return fn(ctx, client)
}

func checkError(c echo.Context, message string, err error) error {
	if common.IsCredentialError(err) {
		return common.ErrorResponse(c, http.StatusUnauthorized, "Invalid RouterOS credentials", err)
	}
	return common.ErrorResponse(c, http.StatusInternalServerError, message, err)
}
