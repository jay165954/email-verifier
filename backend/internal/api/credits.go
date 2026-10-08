package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/pkg/credits"
)

// CreditsHandler manages credit balance queries and package catalog retrieval
func CreditsHandler(creditSvc credits.CreditService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		if r.Method != http.MethodGet {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		// GET /api/v1/credits/packages
		if strings.HasSuffix(r.URL.Path, "/packages") {
			packages := make([]credits.CreditPackage, 0, len(credits.AuthorizedPackages))
			order := []string{"starter_5k", "growth_25k", "scale_100k"}
			for _, id := range order {
				if pkg, exists := credits.AuthorizedPackages[id]; exists {
					packages = append(packages, pkg)
				}
			}
			middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
				"packages": packages,
			})
			return
		}

		// GET /api/v1/credits
		account, err := creditSvc.GetBalance(r.Context(), authUser.ID)
		if err != nil {
			middleware.RespondErrorCode(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to retrieve credit balance: "+err.Error())
			return
		}

		middleware.RespondJSON(w, r, http.StatusOK, DeveloperCreditsDTO{
			Balance:           account.Balance,
			Reserved:          account.Reserved,
			Available:         account.Available,
			LifetimePurchased: account.LifetimePurchased,
			LifetimeConsumed:  account.LifetimeConsumed,
			UpdatedAt:         account.UpdatedAt,
		})
	}
}

// CreditTransactionsHandler returns the paginated audit ledger for the authenticated user
func CreditTransactionsHandler(creditSvc credits.CreditService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authUser, ok := middleware.GetUserFromContext(r.Context())
		if !ok || authUser == nil {
			middleware.RespondError(w, r, http.StatusUnauthorized, "Authentication required")
			return
		}

		if r.Method != http.MethodGet {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		limit := 20
		offset := 0

		if lStr := r.URL.Query().Get("limit"); lStr != "" {
			if parsed, err := strconv.Atoi(lStr); err == nil && parsed > 0 {
				limit = parsed
				if limit > 100 {
					limit = 100
				}
			}
		}

		if oStr := r.URL.Query().Get("offset"); oStr != "" {
			if parsed, err := strconv.Atoi(oStr); err == nil && parsed >= 0 {
				offset = parsed
			}
		}

		txs, total, err := creditSvc.GetTransactionHistory(r.Context(), authUser.ID, limit, offset)
		if err != nil {
			middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to fetch credit ledger: "+err.Error())
			return
		}

		middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
			"transactions": txs,
			"total":        total,
			"limit":        limit,
			"offset":       offset,
		})
	}
}

// CreditEstimateHandler computes bulk verification costs strictly on the server
func CreditEstimateHandler(creditSvc credits.CreditService) http.HandlerFunc {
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

		var req credits.BulkEstimateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			middleware.RespondError(w, r, http.StatusBadRequest, "Invalid JSON payload")
			return
		}

		if req.EmailCount <= 0 {
			middleware.RespondError(w, r, http.StatusBadRequest, "email_count must be strictly positive")
			return
		}

		estimate, err := creditSvc.EstimateBulk(r.Context(), authUser.ID, req.EmailCount)
		if err != nil {
			middleware.RespondError(w, r, http.StatusBadRequest, err.Error())
			return
		}

		middleware.RespondJSON(w, r, http.StatusOK, estimate)
	}
}

// CreditPurchaseHandler executes package checkout with strict server-side package price enforcement
func CreditPurchaseHandler(creditSvc credits.CreditService) http.HandlerFunc {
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

		var req credits.PurchaseRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			middleware.RespondError(w, r, http.StatusBadRequest, "Invalid JSON payload")
			return
		}

		if strings.TrimSpace(req.PackageID) == "" {
			middleware.RespondError(w, r, http.StatusBadRequest, "package_id is required")
			return
		}

		res, err := creditSvc.PurchasePackage(r.Context(), authUser.ID, req.PackageID, req.PaymentReference)
		if err != nil {
			if err == credits.ErrInvalidPackage {
				middleware.RespondError(w, r, http.StatusBadRequest, "Invalid credit package ID")
				return
			}
			middleware.RespondError(w, r, http.StatusInternalServerError, "Failed to complete credit purchase: "+err.Error())
			return
		}

		middleware.RespondJSON(w, r, http.StatusOK, res)
	}
}
