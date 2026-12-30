package notification

import (
	"errors"
	"net/http"
	"strconv"

	"nasnet-panel/internal/db"
	"nasnet-panel/internal/handler/common"

	"github.com/labstack/echo/v4"
)

// HandleListNotifications godoc
// @Summary List notifications
// @Description Returns the router's notifications from the panel and its plugins, newest first.
// @Description The newest 200 are kept.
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
