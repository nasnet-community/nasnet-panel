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

// lastChecks holds the *LastChecks of each router.
var lastChecks sync.Map

var errBusy = errors.New("a check is already running on this router")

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
	client, err := common.GetRouterOSClient(c)
	if err != nil {
		return err
	}
	report, err := runChecks(c.Request().Context(), client)
	if err != nil {
		return checkError(c, "Failed to check the router", err)
	}
	notifyProblems(c.Request().Context(), client, report, nil)
	return common.SuccessResponse(c, http.StatusOK, "Router checked", report)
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
	client, err := common.GetRouterOSClient(c)
	if err != nil {
		return err
	}
	var outcome *troubleshoot.Outcome
	err = withCheckedRouter(c.Request().Context(), client, fixTimeout,
		func(ctx context.Context, bound *routeros.Client) error {
			var err error
			outcome, err = troubleshoot.Repair(ctx, bound, request.Code, request.Link)
			return err
		})
	if errors.Is(err, troubleshoot.ErrNoFix) {
		return common.ErrorResponse(c, http.StatusBadRequest, "This problem has no automatic fix", err)
	}
	if err != nil || outcome == nil {
		return checkError(c, "Failed to fix the problem", err)
	}
	keepReport(client, outcome.Report)
	notifyProblems(c.Request().Context(), client, outcome.Report, nil)
	return common.SuccessResponse(c, http.StatusOK, "Fix finished", outcome)
}

// HandleGetLastChecks returns the latest check of the router.
// @Summary Get the latest check of the router
// @Description Returns the result of the latest check, which the user or the hourly schedule ran, and when it ended.
// @Description "data" is missing when the router was not checked since the panel started.
// @Tags Diagnostics
// @Security BearerAuth
// @Produce json
// @Success 200 {object} common.Response{data=LastChecks}
// @Failure 401 {object} common.Response
// @Router /api/diag/checks [get].
func HandleGetLastChecks(c echo.Context) error {
	client, err := common.GetRouterOSClient(c)
	if err != nil {
		return err
	}
	last, _ := lastChecks.Load(client.Endpoint())
	return common.SuccessResponse(c, http.StatusOK, "Latest check", last)
}

// runChecks checks the router and keeps the result as its latest one.
func runChecks(ctx context.Context, shared *routeros.Client) (*troubleshoot.Report, error) {
	var report *troubleshoot.Report
	err := withCheckedRouter(ctx, shared, checksTimeout, func(ctx context.Context, client *routeros.Client) error {
		var err error
		report, err = troubleshoot.Run(ctx, client)
		return err
	})
	if err != nil {
		return nil, err
	}
	if report == nil {
		return nil, errors.New("the check gave no result")
	}
	keepReport(shared, report)
	return report, nil
}

func keepReport(client *routeros.Client, report *troubleshoot.Report) {
	lastChecks.Store(client.Endpoint(), &LastChecks{CheckedAt: time.Now().UTC(), Report: report})
}

// withCheckedRouter runs fn on a connection of its own, so the test pings don't hold up the other requests. It
// fails with errBusy when a check or fix is already running on the router.
func withCheckedRouter(
	ctx context.Context, shared *routeros.Client, timeout time.Duration, fn func(context.Context, *routeros.Client) error,
) error {
	endpoint := shared.Endpoint()
	if _, busy := checkedRouters.LoadOrStore(endpoint, true); busy {
		return errBusy
	}
	defer checkedRouters.Delete(endpoint)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, release, err := shared.Bound(ctx)
	if err != nil {
		return err
	}
	defer release()
	return fn(ctx, client)
}

func checkError(c echo.Context, message string, err error) error {
	switch {
	case errors.Is(err, errBusy):
		return common.ErrorResponse(c, http.StatusConflict, "A check is already running on this router", nil)
	case common.IsCredentialError(err):
		return common.ErrorResponse(c, http.StatusUnauthorized, "Invalid RouterOS credentials", err)
	}
	return common.ErrorResponse(c, http.StatusInternalServerError, message, err)
}
