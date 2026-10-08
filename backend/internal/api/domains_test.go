package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emailverifierpro/backend/internal/middleware"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/services"
	"github.com/emailverifierpro/backend/pkg/domainintel"
)

// MockDomainDNSResolver for API tests
type mockDomainDNSResolver struct {
	mx  map[string][]*net.MX
	ip  map[string][]net.IP
	txt map[string][]string
}

func (m *mockDomainDNSResolver) LookupMX(ctx context.Context, domain string) ([]*net.MX, error) {
	if recs, ok := m.mx[domain]; ok {
		return recs, nil
	}
	return nil, nil
}

func (m *mockDomainDNSResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	if ips, ok := m.ip[host]; ok {
		return ips, nil
	}
	return []net.IP{net.ParseIP("192.0.2.1")}, nil
}

func (m *mockDomainDNSResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	if txts, ok := m.txt[name]; ok {
		return txts, nil
	}
	return nil, nil
}

func setupDomainTestRouter() (http.Handler, services.DomainService, string) {
	mockResolver := &mockDomainDNSResolver{
		mx: map[string][]*net.MX{
			"example.org": {
				{Host: "mail.example.org.", Pref: 10},
			},
		},
		ip: map[string][]net.IP{
			"example.org":      {net.ParseIP("192.0.2.1")},
			"mail.example.org": {net.ParseIP("192.0.2.25")},
		},
		txt: map[string][]string{
			"example.org":        {"v=spf1 include:_spf.example.org -all"},
			"_dmarc.example.org": {"v=DMARC1; p=reject; pct=100"},
		},
	}

	domainSvc := services.NewDomainService(services.DomainServiceConfig{
		Resolver: mockResolver,
	})

	jwtSecret := "test-jwt-secret-at-least-32-chars-long"
	authMw := middleware.NewAuthMiddleware(middleware.AuthMiddlewareConfig{
		JWTSecret: jwtSecret,
	})

	mux := http.NewServeMux()
	domainsH := authMw.Handler(DomainsHandler(domainSvc))
	mux.HandleFunc("/api/v1/domains", domainsH.ServeHTTP)
	mux.HandleFunc("/api/v1/domains/", domainsH.ServeHTTP)

	token := generateTestToken(jwtSecret, "user-domain-tester", "tester@example.com", "authenticated")

	return mux, domainSvc, token
}

func TestDomainsAPI_ListDomains(t *testing.T) {
	router, _, token := setupDomainTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/domains?limit=5", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
	}

	var apiResp models.APIResponse
	if err := json.NewDecoder(w.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode api response: %v", err)
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var resp struct {
		Domains []*domainintel.DomainSummary `json:"domains"`
		Total   int                          `json:"total"`
	}
	if err := json.Unmarshal(dataBytes, &resp); err != nil {
		t.Fatalf("failed to decode list data: %v", err)
	}

	if resp.Total == 0 || len(resp.Domains) == 0 {
		t.Fatalf("expected seeded domains to be returned, got 0")
	}

	foundStripe := false
	for _, d := range resp.Domains {
		if d.Domain == "stripe.com" {
			foundStripe = true
			if d.HealthScore < 80 {
				t.Errorf("expected healthy score for stripe.com, got %d", d.HealthScore)
			}
			if d.MailProvider != "Google Workspace" {
				t.Errorf("expected Google Workspace provider, got %s", d.MailProvider)
			}
		}
	}
	if !foundStripe {
		t.Errorf("expected stripe.com in listed domains")
	}
}

func TestDomainsAPI_GetDomainReport(t *testing.T) {
	router, _, token := setupDomainTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/domains/stripe.com", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
	}

	var apiResp models.APIResponse
	if err := json.NewDecoder(w.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode api response: %v", err)
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var report domainintel.DomainIntelligenceReport
	if err := json.Unmarshal(dataBytes, &report); err != nil {
		t.Fatalf("failed to decode report: %v", err)
	}

	if report.Domain != "stripe.com" {
		t.Errorf("expected domain 'stripe.com', got '%s'", report.Domain)
	}
	if !report.SPF.Present || !report.DMARC.Present {
		t.Errorf("expected SPF and DMARC to be present for stripe.com")
	}
	if len(report.RecentChanges) == 0 {
		t.Errorf("expected recent changes for stripe.com, got 0")
	}
}

func TestDomainsAPI_RefreshDomain(t *testing.T) {
	router, _, token := setupDomainTestRouter()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/domains/example.org/refresh", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
	}

	var apiResp models.APIResponse
	if err := json.NewDecoder(w.Body).Decode(&apiResp); err != nil {
		t.Fatalf("failed to decode api response: %v", err)
	}

	dataBytes, _ := json.Marshal(apiResp.Data)
	var report domainintel.DomainIntelligenceReport
	if err := json.Unmarshal(dataBytes, &report); err != nil {
		t.Fatalf("failed to decode report: %v", err)
	}

	if report.Domain != "example.org" {
		t.Errorf("expected domain 'example.org', got '%s'", report.Domain)
	}
	if report.Health.Score < 80 {
		t.Errorf("expected healthy score for valid example.org, got %d", report.Health.Score)
	}
}

func TestDomainsAPI_MethodNotAllowed(t *testing.T) {
	router, _, token := setupDomainTestRouter()

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/domains/stripe.com", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405 Method Not Allowed, got %d", w.Code)
	}
}
