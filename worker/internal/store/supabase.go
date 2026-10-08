package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
)

var (
	ErrEmptySupabaseURL = errors.New("supabase URL cannot be empty")
)

// SupabaseConfig holds connection parameters for the Supabase REST API
type SupabaseConfig struct {
	URL            string
	ServiceRoleKey string
	Timeout        time.Duration
	HTTPClient     *http.Client
}

// SupabaseStore implements ResultStore with automatic offline buffering
type SupabaseStore struct {
	cfg        SupabaseConfig
	httpClient *http.Client
	mu         sync.RWMutex
	buffer     []*bufferedRecord
}

type bufferedRecord struct {
	Job       *models.VerificationJob
	Result    *models.SingleVerificationResponse
	CreatedAt time.Time
}

// SupabaseResultPayload matches the verification_results schema in Supabase
type SupabaseResultPayload struct {
	ID                   string    `json:"id,omitempty"`
	UserID               string    `json:"user_id"`
	JobID                string    `json:"job_id,omitempty"`
	Email                string    `json:"email"`
	Status               string    `json:"status"`
	Score                int       `json:"score"`
	RiskLevel            string    `json:"risk_level"`
	RiskScore            int       `json:"risk_score,omitempty"`
	Reason               string    `json:"reason"`
	Domain               string    `json:"domain"`
	Provider             string    `json:"provider"`
	IsDeliverable        bool      `json:"is_deliverable"`
	IsRisky              bool      `json:"is_risky"`
	IsDisposable         bool      `json:"is_disposable"`
	IsRole               bool      `json:"is_role"`
	IsCatchAll           bool      `json:"is_catch_all"`
	VerifiedAt           time.Time `json:"verified_at"`
	VerificationDuration float64   `json:"verification_duration"`
}

// SupabaseJobStatusPayload matches the verification_jobs status update schema
type SupabaseJobStatusPayload struct {
	Status      string     `json:"status"`
	LastError   string     `json:"last_error,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// NewSupabaseStore creates an initialized Supabase result store with fallback buffering
func NewSupabaseStore(cfg SupabaseConfig) *SupabaseStore {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Second
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: cfg.Timeout,
		}
	}

	return &SupabaseStore{
		cfg:        cfg,
		httpClient: client,
		buffer:     make([]*bufferedRecord, 0),
	}
}

// SaveVerificationResult persists result to Supabase, buffering if unavailable
func (s *SupabaseStore) SaveVerificationResult(
	ctx context.Context,
	job *models.VerificationJob,
	result *models.SingleVerificationResponse,
) error {
	if job == nil || result == nil {
		return errors.New("cannot save nil job or result")
	}

	// If no Supabase URL configured (e.g. offline testing), buffer gracefully
	if s.cfg.URL == "" {
		s.bufferRecord(job, result)
		return nil
	}

	payload := SupabaseResultPayload{
		ID:                   result.ID,
		UserID:               job.UserID,
		JobID:                job.JobID,
		Email:                result.Email,
		Status:               result.Status,
		Score:                result.Score,
		RiskLevel:            result.RiskLevel,
		RiskScore:            result.RiskScore,
		Reason:               result.Reason,
		Domain:               result.Domain,
		Provider:             result.Provider,
		IsDeliverable:        result.IsDeliverable,
		IsRisky:              result.IsRisky,
		IsDisposable:         result.IsDisposable,
		IsRole:               result.IsRole,
		IsCatchAll:           result.IsCatchAll,
		VerifiedAt:           result.VerifiedAt,
		VerificationDuration: result.VerificationDuration,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		s.bufferRecord(job, result)
		return fmt.Errorf("failed to serialize verification result: %w", err)
	}

	endpoint := strings.TrimRight(s.cfg.URL, "/") + "/rest/v1/verification_results"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		s.bufferRecord(job, result)
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", s.cfg.ServiceRoleKey)
	req.Header.Set("Authorization", "Bearer "+s.cfg.ServiceRoleKey)
	req.Header.Set("Prefer", "return=minimal")

	resp, err := s.httpClient.Do(req)
	if err != nil || (resp != nil && resp.StatusCode >= 400) {
		// DO NOT LOSE RESULTS: buffer for background retry
		s.bufferRecord(job, result)
		if resp != nil {
			_ = resp.Body.Close()
			return fmt.Errorf("supabase returned HTTP %d, buffered locally", resp.StatusCode)
		}
		return fmt.Errorf("supabase network error: %w, buffered locally", err)
	}

	if resp != nil {
		_ = resp.Body.Close()
	}

	return nil
}

// UpdateJobStatus updates job status record in Supabase
func (s *SupabaseStore) UpdateJobStatus(ctx context.Context, jobID string, status string, errMsg string) error {
	if s.cfg.URL == "" {
		return nil
	}

	now := time.Now().UTC()
	payload := SupabaseJobStatusPayload{
		Status:    status,
		LastError: errMsg,
		UpdatedAt: now,
	}
	if status == models.JobStatusCompleted {
		payload.CompletedAt = &now
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/rest/v1/verification_jobs?id=eq.%s", strings.TrimRight(s.cfg.URL, "/"), jobID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", s.cfg.ServiceRoleKey)
	req.Header.Set("Authorization", "Bearer "+s.cfg.ServiceRoleKey)
	req.Header.Set("Prefer", "return=minimal")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("supabase patch job returned HTTP %d", resp.StatusCode)
	}

	return nil
}

func (s *SupabaseStore) bufferRecord(job *models.VerificationJob, result *models.SingleVerificationResponse) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buffer = append(s.buffer, &bufferedRecord{
		Job:       job,
		Result:    result,
		CreatedAt: time.Now().UTC(),
	})
}

// GetBufferedCount returns number of results safely held in memory awaiting flush
func (s *SupabaseStore) GetBufferedCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.buffer)
}

// FlushBuffered attempts to send all locally buffered records to Supabase
func (s *SupabaseStore) FlushBuffered(ctx context.Context) error {
	s.mu.Lock()
	records := make([]*bufferedRecord, len(s.buffer))
	copy(records, s.buffer)
	s.buffer = make([]*bufferedRecord, 0)
	s.mu.Unlock()

	var unflushable []*bufferedRecord
	for _, rec := range records {
		if err := s.SaveVerificationResult(ctx, rec.Job, rec.Result); err != nil {
			unflushable = append(unflushable, rec)
		}
	}

	if len(unflushable) > 0 {
		s.mu.Lock()
		s.buffer = append(s.buffer, unflushable...)
		s.mu.Unlock()
		return fmt.Errorf("failed to flush %d records, re-buffered", len(unflushable))
	}

	return nil
}

func (s *SupabaseStore) Close() error {
	return nil
}

// MockResultStore provides a lightweight in-memory store for unit tests
type MockResultStore struct {
	mu           sync.RWMutex
	Results      map[string]*models.SingleVerificationResponse
	JobStatuses  map[string]string
	ShouldFail   bool
	saveAttempts int
}

func NewMockResultStore() *MockResultStore {
	return &MockResultStore{
		Results:     make(map[string]*models.SingleVerificationResponse),
		JobStatuses: make(map[string]string),
	}
}

func (m *MockResultStore) SaveVerificationResult(
	ctx context.Context,
	job *models.VerificationJob,
	result *models.SingleVerificationResponse,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saveAttempts++
	if m.ShouldFail {
		return errors.New("mock store failure")
	}
	m.Results[job.JobID] = result
	return nil
}

func (m *MockResultStore) UpdateJobStatus(ctx context.Context, jobID string, status string, errMsg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ShouldFail {
		return errors.New("mock store failure")
	}
	m.JobStatuses[jobID] = status
	return nil
}

func (m *MockResultStore) GetBufferedCount() int {
	return 0
}

func (m *MockResultStore) FlushBuffered(ctx context.Context) error {
	return nil
}

func (m *MockResultStore) Close() error {
	return nil
}
