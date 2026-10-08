package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/services"
)

// DomainsHandler handles domain intelligence queries, listing, and live refreshing
func DomainsHandler(domainSvc services.DomainService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/domains")
		path = strings.Trim(path, "/")

		// Case 1: GET /api/v1/domains -> List domains
		if path == "" {
			if r.Method != http.MethodGet {
				middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Only GET method is supported for domain listing")
				return
			}

			limit := 20
			if lStr := r.URL.Query().Get("limit"); lStr != "" {
				if l, err := strconv.Atoi(lStr); err == nil && l > 0 && l <= 100 {
					limit = l
				}
			}

			offset := 0
			if oStr := r.URL.Query().Get("offset"); oStr != "" {
				if o, err := strconv.Atoi(oStr); err == nil && o >= 0 {
					offset = o
				}
			}

			search := r.URL.Query().Get("search")

			domains, total, err := domainSvc.ListDomains(ctx, limit, offset, search)
			if err != nil {
				middleware.RespondError(w, r, http.StatusInternalServerError, err.Error())
				return
			}

			middleware.RespondJSON(w, r, http.StatusOK, map[string]interface{}{
				"domains": domains,
				"total":   total,
				"limit":   limit,
				"offset":  offset,
			})
			return
		}

		// Parse sub-path: {domain} or {domain}/refresh
		parts := strings.Split(path, "/")
		domain := parts[0]

		if domain == "" {
			middleware.RespondError(w, r, http.StatusBadRequest, "Domain name must not be empty")
			return
		}

		// Case 2: POST /api/v1/domains/{domain}/refresh -> Force live probe
		if len(parts) >= 2 && parts[1] == "refresh" {
			if r.Method != http.MethodPost {
				middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Only POST method is supported for refreshing domain intelligence")
				return
			}

			report, err := domainSvc.RefreshDomain(ctx, domain)
			if err != nil {
				middleware.RespondError(w, r, http.StatusBadRequest, err.Error())
				return
			}

			middleware.RespondJSON(w, r, http.StatusOK, report)
			return
		}

		// Case 3: GET /api/v1/domains/{domain} -> Get domain report
		if r.Method != http.MethodGet {
			middleware.RespondError(w, r, http.StatusMethodNotAllowed, "Only GET method is supported for domain inspection")
			return
		}

		report, err := domainSvc.GetDomainReport(ctx, domain)
		if err != nil {
			middleware.RespondError(w, r, http.StatusBadRequest, err.Error())
			return
		}

		middleware.RespondJSON(w, r, http.StatusOK, report)
	}
}
