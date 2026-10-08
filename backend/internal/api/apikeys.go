package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/pkg/apikeys"
)

// ApiKeysHandler handles API key creation and listing
func ApiKeysHandler(apiKeySvc apikeys.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		switch r.Method {
		case http.MethodGet:
			// GET /api/v1/keys
			keys, err := apiKeySvc.ListKeys(r.Context(), authUser.ID)
			if err != nil {
				middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to list API keys: "+err.Error())
				return
			}
			middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
				"keys":  keys,
				"total": len(keys),
			})

		case http.MethodPost:
			// POST /api/v1/keys
			var req apikeys.CreateKeyRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				middleware.RespondError(w, r, http.StatusBadRequest, "Invalid JSON payload")
				return
			}

			if strings.TrimSpace(req.Name) == "" {
				middleware.RespondError(w, r, http.StatusBadRequest, "Key name is required")
				return
			}

			res, err := apiKeySvc.CreateKey(r.Context(), authUser.ID, req)
			if err != nil {
				middleware.RespondError(w, r, http.StatusBadRequest, err.Error())
				return
			}

			middleware.RespondJSON(w, r, http.StatusCreated, res)

		default:
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed")
		}
	}
}

// ApiKeyActionHandler handles revocation and rotation of a specific API key
// e.g. POST /api/v1/keys/{id}/revoke or POST /api/v1/keys/{id}/rotate
func ApiKeyActionHandler(apiKeySvc apikeys.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		if r.Method != http.MethodPost {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		// URL path: /api/v1/keys/{id}/revoke or /api/v1/keys/{id}/rotate
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/keys/")
		parts := strings.Split(path, "/")
		if len(parts) < 2 {
			middleware.RespondError(w, r, http.StatusBadRequest, "Invalid key action path format")
			return
		}

		keyID := parts[0]
		action := parts[1]

		switch action {
		case "revoke":
			if err := apiKeySvc.RevokeKey(r.Context(), authUser.ID, keyID); err != nil {
				if err == apikeys.ErrKeyNotFound {
					middleware.RespondError(w, r, http.StatusNotFound, "API key not found")
					return
				}
				if err == apikeys.ErrUnauthorizedKey {
					middleware.RespondError(w, r, http.StatusForbidden, "Unauthorized access to API key")
					return
				}
				middleware.RespondError(w, r, http.StatusInternalServerError, err.Error())
				return
			}
			middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
				"success": true,
				"message": "API key successfully revoked",
				"key_id":  keyID,
			})

		case "rotate":
			rotateResp, err := apiKeySvc.RotateKey(r.Context(), authUser.ID, keyID)
			if err != nil {
				if err == apikeys.ErrKeyNotFound {
					middleware.RespondError(w, r, http.StatusNotFound, "API key not found")
					return
				}
				if err == apikeys.ErrUnauthorizedKey {
					middleware.RespondError(w, r, http.StatusForbidden, "Unauthorized access to API key")
					return
				}
				middleware.RespondError(w, r, http.StatusInternalServerError, err.Error())
				return
			}
			middleware.RespondJSON(w, r, http.StatusOK, rotateResp)

		default:
			middleware.RespondError(w, r, http.StatusNotFound, "Unknown key action: "+action)
		}
	}
}
