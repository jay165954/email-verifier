package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/pkg/webhooks"
)

// WebhooksHandler routes collection operations: GET /api/v1/webhooks and POST /api/v1/webhooks
func WebhooksHandler(whkSvc webhooks.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}

		switch r.Method {
		case http.MethodGet:
			// GET /api/v1/webhooks - List endpoints (secrets strictly hidden)
			list, err := whkSvc.ListWebhooks(r.Context(), authUser.ID)
			if err != nil {
				middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list webhooks: "+err.Error())
				return
			}
			middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
				"webhooks": list,
				"total":    len(list),
			})

		case http.MethodPost:
			// POST /api/v1/webhooks - Register new endpoint
			var req webhooks.CreateWebhookRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				middleware.RespondErrorCode(w, r, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload")
				return
			}

			if strings.TrimSpace(req.URL) == "" {
				middleware.RespondValidationError(w, r, "Validation failed", []models.ValidationErrorItem{
					{Field: "url", Message: "Webhook URL is required", Code: "REQUIRED_FIELD"},
				})
				return
			}

			res, err := whkSvc.CreateWebhook(r.Context(), authUser.ID, req)
			if err != nil {
				if errors.Is(err, webhooks.ErrInvalidURL) {
					middleware.RespondValidationError(w, r, "Invalid webhook URL", []models.ValidationErrorItem{
						{Field: "url", Message: "Must be a valid HTTP or HTTPS destination URL", Code: "INVALID_URL"},
					})
					return
				}
				if errors.Is(err, webhooks.ErrInvalidEvent) {
					middleware.RespondValidationError(w, r, "Invalid event subscription", []models.ValidationErrorItem{
						{Field: "events", Message: err.Error(), Code: "INVALID_EVENT"},
					})
					return
				}
				middleware.RespondErrorCode(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
				return
			}

			middleware.RespondJSON(w, r, http.StatusCreated, res)

		default:
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
		}
	}
}

// WebhookItemHandler handles actions on specific webhook IDs:
// GET /api/v1/webhooks/{id}
// PUT /api/v1/webhooks/{id}
// DELETE /api/v1/webhooks/{id}
// POST /api/v1/webhooks/{id}/rotate
// POST /api/v1/webhooks/{id}/ping
// GET /api/v1/webhooks/{id}/deliveries
func WebhookItemHandler(whkSvc webhooks.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondErrorCode(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			return
		}

		cleanPath := strings.TrimPrefix(r.URL.Path, "/api/v1/webhooks")
		cleanPath = strings.TrimPrefix(cleanPath, "/")

		parts := strings.Split(cleanPath, "/")
		if len(parts) == 0 || parts[0] == "" {
			middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Endpoint not found")
			return
		}

		// Handle deliveries collection under /api/v1/webhooks/deliveries...
		if parts[0] == "deliveries" {
			handleDeliveriesSubresource(w, r, authUser.ID, parts[1:], whkSvc)
			return
		}

		webhookID := parts[0]

		if len(parts) == 1 {
			// Subresource root: /api/v1/webhooks/{id}
			switch r.Method {
			case http.MethodGet:
				wh, err := whkSvc.GetWebhook(r.Context(), authUser.ID, webhookID)
				if err != nil {
					if errors.Is(err, webhooks.ErrWebhookNotFound) {
						middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Webhook not found")
						return
					}
					if errors.Is(err, webhooks.ErrUnauthorizedAccess) {
						middleware.RespondErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", "Unauthorized access to webhook")
						return
					}
					middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
					return
				}
				middleware.RespondJSON(w, r, http.StatusOK, wh)

			case http.MethodPut, http.MethodPatch:
				var req webhooks.UpdateWebhookRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					middleware.RespondErrorCode(w, r, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON payload")
					return
				}

				updated, err := whkSvc.UpdateWebhook(r.Context(), authUser.ID, webhookID, req)
				if err != nil {
					if errors.Is(err, webhooks.ErrWebhookNotFound) {
						middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Webhook not found")
						return
					}
					middleware.RespondErrorCode(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
					return
				}
				middleware.RespondJSON(w, r, http.StatusOK, updated)

			case http.MethodDelete:
				if err := whkSvc.DeleteWebhook(r.Context(), authUser.ID, webhookID); err != nil {
					if errors.Is(err, webhooks.ErrWebhookNotFound) {
						middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Webhook not found")
						return
					}
					middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
					return
				}
				middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
					"success": true,
					"message": "Webhook deleted successfully",
				})

			default:
				middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
			}
			return
		}

		// Actions: /api/v1/webhooks/{id}/rotate, ping, deliveries
		action := parts[1]
		switch action {
		case "rotate":
			if r.Method != http.MethodPost {
				middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be POST")
				return
			}
			rotated, err := whkSvc.RotateSecret(r.Context(), authUser.ID, webhookID)
			if err != nil {
				if errors.Is(err, webhooks.ErrWebhookNotFound) {
					middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Webhook not found")
					return
				}
				middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
				return
			}
			middleware.RespondJSON(w, r, http.StatusOK, rotated)

		case "ping", "test":
			if r.Method != http.MethodPost {
				middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be POST")
				return
			}
			deliv, err := whkSvc.SendTestPing(r.Context(), authUser.ID, webhookID)
			if err != nil && deliv == nil {
				middleware.RespondErrorCode(w, r, http.StatusBadRequest, "PING_FAILED", "Failed to dispatch ping: "+err.Error())
				return
			}
			middleware.RespondJSON(w, r, http.StatusOK, deliv)

		case "deliveries":
			if r.Method != http.MethodGet {
				middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be GET")
				return
			}
			limit, offset := parseLimitOffset(r)
			deliveries, total, err := whkSvc.ListDeliveries(r.Context(), authUser.ID, webhookID, limit, offset)
			if err != nil {
				middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
				return
			}
			middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
				"deliveries": deliveries,
				"total":      total,
				"limit":      limit,
				"offset":     offset,
			})

		default:
			middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Unknown webhook sub-action: "+action)
		}
	}
}

func handleDeliveriesSubresource(w http.ResponseWriter, r *http.Request, userID string, parts []string, whkSvc webhooks.Service) {
	if len(parts) == 0 || parts[0] == "" {
		// GET /api/v1/webhooks/deliveries - List user's deliveries across all webhooks
		if r.Method != http.MethodGet {
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be GET")
			return
		}
		limit, offset := parseLimitOffset(r)
		deliveries, total, err := whkSvc.ListDeliveries(r.Context(), userID, "", limit, offset)
		if err != nil {
			middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
			return
		}
		middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
			"deliveries": deliveries,
			"total":      total,
			"limit":      limit,
			"offset":     offset,
		})
		return
	}

	deliveryID := parts[0]
	if len(parts) == 1 {
		// GET /api/v1/webhooks/deliveries/{id}
		if r.Method != http.MethodGet {
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be GET")
			return
		}
		d, err := whkSvc.GetDelivery(r.Context(), userID, deliveryID)
		if err != nil {
			if errors.Is(err, webhooks.ErrDeliveryNotFound) {
				middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Webhook delivery not found")
				return
			}
			middleware.RespondErrorCode(w, r, http.StatusForbidden, "FORBIDDEN", err.Error())
			return
		}
		middleware.RespondJSON(w, r, http.StatusOK, d)
		return
	}

	if len(parts) >= 2 && parts[1] == "retry" {
		// POST /api/v1/webhooks/deliveries/{id}/retry - Manual immediate redelivery
		if r.Method != http.MethodPost {
			middleware.RespondErrorCode(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed: must be POST")
			return
		}
		retryDeliv, err := whkSvc.ManualRetry(r.Context(), userID, deliveryID)
		if err != nil && retryDeliv == nil {
			middleware.RespondErrorCode(w, r, http.StatusBadRequest, "RETRY_FAILED", err.Error())
			return
		}
		middleware.RespondJSON(w, r, http.StatusOK, retryDeliv)
		return
	}

	middleware.RespondErrorCode(w, r, http.StatusNotFound, "NOT_FOUND", "Unknown delivery path")
}

func parseLimitOffset(r *http.Request) (int, int) {
	limit := 20
	offset := 0
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if oStr := r.URL.Query().Get("offset"); oStr != "" {
		if parsed, err := strconv.Atoi(oStr); err == nil && parsed >= 0 {
			offset = parsed
		}
	}
	return limit, offset
}
