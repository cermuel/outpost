package controllers

import (
	"errors"
	"log"
	"net/http"

	"github.com/cermuel/outpost/codes"
	"github.com/cermuel/outpost/dto"
	"github.com/cermuel/outpost/helpers"
	"github.com/cermuel/outpost/middleware"
	"github.com/cermuel/outpost/repositories"
	"github.com/gin-gonic/gin"
)

type NotificationController struct {
	notificationRepo *repositories.NotificationRepository
}

func NewNotificationController(notificationRepo *repositories.NotificationRepository) *NotificationController {
	return &NotificationController{notificationRepo: notificationRepo}
}

func (nc *NotificationController) GetNotifications(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	var payload dto.NotificationListPayload
	if err := c.ShouldBindQuery(&payload); err != nil {
		respondValidationError(c, err)
		return
	}

	notifications, err := nc.notificationRepo.List(c.Request.Context(), middleware.GetUser(c).UserID, workspaceId, payload)
	if err != nil {
		log.Printf("Error getting notifications: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondList(c, http.StatusOK, "Notifications fetched successfully", notifications.Data,
		helpers.PageMeta(notifications.Page, notifications.Limit, notifications.Total))
}

func (nc *NotificationController) GetUnreadCount(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	count, err := nc.notificationRepo.CountUnread(c.Request.Context(), middleware.GetUser(c).UserID, workspaceId)
	if err != nil {
		log.Printf("Error counting unread notifications: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Unread count fetched successfully", gin.H{"unread": count})
}

func (nc *NotificationController) ReadNotification(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}
	id, ok := helpers.UUIDParam(c, "id", "Notification not found")
	if !ok {
		return
	}

	notification, err := nc.notificationRepo.MarkRead(c.Request.Context(), id, middleware.GetUser(c).UserID, workspaceId)
	if errors.Is(err, codes.ErrNotificationNotFound) {
		respondError(c, http.StatusNotFound, "Notification not found")
		return
	}
	if err != nil {
		log.Printf("Error reading notification: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "Notification marked as read", notification)
}

func (nc *NotificationController) ReadAllNotifications(c *gin.Context) {
	workspaceId, ok := inWorkspace(c)
	if !ok {
		return
	}

	read, err := nc.notificationRepo.MarkAllRead(c.Request.Context(), middleware.GetUser(c).UserID, workspaceId)
	if err != nil {
		log.Printf("Error reading all notifications: %s", err)
		respondError(c, http.StatusInternalServerError, "Something went wrong, Please try again")
		return
	}

	respondSuccess(c, http.StatusOK, "All notifications marked as read", gin.H{"read": read})
}
