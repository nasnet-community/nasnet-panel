package notification

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"
	"nasnet-panel/internal/pluginapi"
	"nasnet-panel/internal/portscan"

	"github.com/labstack/echo/v4"
)

var errNoCaller = errors.New("no plugin in the request context")

// HandleListNotifications godoc
// @Summary List notifications
// @Description Returns the router's notifications from the panel and its plugins, newest first.
// @Description The newest 200 are kept. With port scan detection on, the port scans the router is
// @Description blocking at the time of the call are added first. A block that ended before it is not reported.
// @Tags Notifications
// @Security BearerAuth
// @Produce json
// @Success 200 {object} common.Response{data=[]Notification}
// @Failure 401 {object} common.Response
// @Failure 500 {object} common.Response
// @Failure 502 {object} common.Response
// @Router /api/notifications [get].
func HandleListNotifications(c echo.Context) error {
	conn, ok, err := common.RouterSettingsDB(c)
	if !ok {
		return err
	}

	client, err := common.GetRouterOSClient(c)
	if err != nil {
		return err
	}
	if err := portscan.SyncNotifications(c.Request().Context(), client, conn); err != nil {
		c.Logger().Errorf("Failed to update the port scan notifications: %v", err)
	}

	notifications, err := db.ListNotifications(c.Request().Context(), conn)
	if err != nil {
		return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to list notifications", err)
	}

	return common.SuccessResponse(c, http.StatusOK, "Notifications retrieved", toResponses(notifications))
}

// HandleMarkNotificationRead godoc
// @Summary Mark a notification as read
// @Tags Notifications
// @Security BearerAuth
// @Param id path string true "Notification id"
// @Produce json
// @Success 200 {object} common.Response
// @Failure 400 {object} common.Response
// @Failure 401 {object} common.Response
// @Failure 404 {object} common.Response
// @Failure 500 {object} common.Response
// @Router /api/notifications/{id}/read [post].
func HandleMarkNotificationRead(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return common.ErrorResponse(c, http.StatusBadRequest, "Invalid notification id", err)
	}

	conn, ok, err := common.RouterSettingsDB(c)
	if !ok {
		return err
	}

	err = db.MarkNotificationRead(c.Request().Context(), conn, id)
	if errors.Is(err, db.ErrNotificationNotFound) {
		return common.ErrorResponse(c, http.StatusNotFound, "Notification not found", err)
	}
	if err != nil {
		return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to mark the notification as read", err)
	}

	return common.SimpleSuccessResponse(c, http.StatusOK, "Notification marked as read")
}

// HandleMarkAllNotificationsRead godoc
// @Summary Mark every notification as read
// @Tags Notifications
// @Security BearerAuth
// @Produce json
// @Success 200 {object} common.Response
// @Failure 401 {object} common.Response
// @Failure 500 {object} common.Response
// @Router /api/notifications/read-all [post].
func HandleMarkAllNotificationsRead(c echo.Context) error {
	conn, ok, err := common.RouterSettingsDB(c)
	if !ok {
		return err
	}

	if err := db.MarkAllNotificationsRead(c.Request().Context(), conn); err != nil {
		return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to mark the notifications as read", err)
	}

	return common.SimpleSuccessResponse(c, http.StatusOK, "Notifications marked as read")
}

// HandlePluginListNotifications godoc
// @Summary Read notifications as a plugin
// @Description Returns the router's notifications with an id above after, oldest first, whoever
// @Description they are from. Pass the last id seen to get only new ones. Needs the plugin's own
// @Description token and the permission notifications:read, and leaves the read state alone.
// @Tags Plugin API
// @Security BearerAuth
// @Param after query int false "Last id seen (default 0)"
// @Param limit query int false "Most to return, 1 to 200 (default 50)"
// @Produce json
// @Success 200 {object} common.Response{data=[]Notification}
// @Failure 400 {object} common.Response
// @Failure 401 {object} common.Response
// @Failure 403 {object} common.Response
// @Failure 429 {object} common.Response
// @Failure 500 {object} common.Response
// @Router /api/plugin-api/notifications [get].
func HandlePluginListNotifications(c echo.Context) error {
	caller, ok := pluginapi.GetCaller(c)
	if !ok {
		return common.ErrorResponse(c, http.StatusUnauthorized, "Authentication failed", errNoCaller)
	}

	after, limit := int64(0), defaultPageSize
	if value := c.QueryParam("after"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil || parsed < 0 {
			return common.ErrorResponse(c, http.StatusBadRequest, "after must be a notification id", err)
		}
		after = parsed
	}
	if value := c.QueryParam("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > db.MaxNotifications {
			return common.ErrorResponse(c, http.StatusBadRequest, "limit must be from 1 to 200", err)
		}
		limit = parsed
	}

	notifications, err := db.ListNotificationsAfter(c.Request().Context(), caller.DB, after, limit)
	if err != nil {
		return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to list notifications", err)
	}

	return common.SuccessResponse(c, http.StatusOK, "Notifications retrieved", toResponses(notifications))
}

// HandlePluginCreateNotification godoc
// @Summary Add a notification as a plugin
// @Description Adds a notification from the calling plugin. The code names a text the panel has for
// @Description that plugin and translates, and the params are the values in it. With a key, a repeat updates the
// @Description plugin's unresolved notification of that key instead of adding another; it becomes
// @Description unread again only if the severity went up. Needs the plugin's own token and the
// @Description permission notifications:write.
// @Tags Plugin API
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param request body CreateRequest true "Notification"
// @Success 200 {object} common.Response{data=Notification}
// @Failure 400 {object} common.Response
// @Failure 401 {object} common.Response
// @Failure 403 {object} common.Response
// @Failure 413 {object} common.Response
// @Failure 429 {object} common.Response
// @Failure 500 {object} common.Response
// @Router /api/plugin-api/notifications [post].
func HandlePluginCreateNotification(c echo.Context) error {
	caller, ok := pluginapi.GetCaller(c)
	if !ok {
		return common.ErrorResponse(c, http.StatusUnauthorized, "Authentication failed", errNoCaller)
	}

	var req CreateRequest
	if err := c.Bind(&req); err != nil {
		if errors.Is(err, echo.ErrStatusRequestEntityTooLarge) {
			return common.ErrorResponse(c, http.StatusRequestEntityTooLarge, "The request is too large", err)
		}
		return common.ErrorResponse(c, http.StatusBadRequest, "Invalid request body", err)
	}
	if err := req.normalize(); err != nil {
		return common.ErrorResponse(c, http.StatusBadRequest, "Invalid notification", err)
	}

	params, err := json.Marshal(req.Params)
	if err != nil || req.Params == nil {
		params = []byte("{}")
	}

	stored, err := db.AddNotification(c.Request().Context(), caller.DB, &db.Notification{
		Source:     caller.PluginID,
		SourceName: caller.PluginName,
		Key:        req.Key,
		Severity:   req.Severity,
		Code:       req.Code,
		Params:     string(params),
	})
	if err != nil {
		return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to add the notification", err)
	}

	return common.SuccessResponse(c, http.StatusOK, "Notification added", toResponse(stored))
}

// HandlePluginResolveNotification godoc
// @Summary Resolve a notification as a plugin
// @Description Marks the calling plugin's unresolved notification with the key as resolved. It
// @Description stays in the list. Succeeds when there is none, so a plugin can call it whenever
// @Description it finds things in order. Needs the plugin's own token and the permission
// @Description notifications:write.
// @Tags Plugin API
// @Security BearerAuth
// @Param key path string true "Notification key"
// @Produce json
// @Success 200 {object} common.Response
// @Failure 400 {object} common.Response
// @Failure 401 {object} common.Response
// @Failure 403 {object} common.Response
// @Failure 429 {object} common.Response
// @Failure 500 {object} common.Response
// @Router /api/plugin-api/notifications/{key} [delete].
func HandlePluginResolveNotification(c echo.Context) error {
	caller, ok := pluginapi.GetCaller(c)
	if !ok {
		return common.ErrorResponse(c, http.StatusUnauthorized, "Authentication failed", errNoCaller)
	}

	key := c.Param("key")
	if !keyPattern.MatchString(key) {
		return common.ErrorResponse(c, http.StatusBadRequest, "Invalid notification key", errInvalidKey)
	}

	resolved, err := db.ResolveNotification(c.Request().Context(), caller.DB, caller.PluginID, key)
	if err != nil {
		return common.ErrorResponse(c, http.StatusInternalServerError, "Failed to resolve the notification", err)
	}
	if !resolved {
		return common.SimpleSuccessResponse(c, http.StatusOK, "Nothing to resolve")
	}

	return common.SimpleSuccessResponse(c, http.StatusOK, "Notification resolved")
}
