package services

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/emailverifierpro/backend/internal/database"
	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/internal/verifier"
	"github.com/emailverifierpro/backend/pkg/changedetect"
	"github.com/emailverifierpro/backend/pkg/freshness"
	"github.com/emailverifierpro/backend/pkg/monitoring"
)

var (
	// ErrInsufficientCredits is returned when user credit balance is less than required
	ErrInsufficientCredits = errors.New("insufficient verification credits")
	// ErrVerificationFailed is returned on unrecoverable verification processing failure
	ErrVerificationFailed = errors.New("email verification failed")
	// ErrInvalidIdempotencyKey is returned when the idempotency key format is invalid
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
)

// VerificationService orchestrates email verification, atomic credit billing, and idempotency
type VerificationService interface {
	VerifyEmail(ctx context.Context, userID, email, idempotencyKey string) (*models.SingleVerificationResponse, bool, error)
	VerifyEmailWithOptions(ctx context.Context, userID, email, idempotencyKey string, forceReverify bool) (*models.SingleVerificationResponse, bool, error)
	Reverify(ctx context.Context, userID, resultID string) (*models.SingleVerificationResponse, error)
	GetCredits(ctx context.Context, userID string) (int64, error)
	SetCredits(userID string, balance int64)
	GetTransactions(ctx context.Context, userID string) []*models.CreditTransaction
	GetVerificationResult(ctx context.Context, resultID string) (*models.SingleVerificationResponse, error)
	ListVerifications(ctx context.Context, userID string, limit, offset int, status, search string) ([]*models.SingleVerificationResponse, int, error)
	GetVerificationChanges(ctx context.Context, userID, email string) []changedetect.ChangeRecord
	ReserveCredits(ctx context.Context, userID string, amount int64, refID, desc string) error
	RefundCredits(ctx context.Context, userID string, amount int64, refID, desc string) error
	ConsumeReservedCredits(ctx context.Context, userID string, amount int64, refID, desc string) error
}

// DefaultVerificationService implements VerificationService with thread-safe atomic guarantees
type DefaultVerificationService struct {
	db           database.Database
	pipeline     *verifier.Pipeline
	freshnessCfg freshness.Config

	// State protection mutex
	mu sync.RWMutex

	// In-memory credit store and ledger (synced with DB)
	credits      map[string]*models.UserCredits
	transactions map[string][]*models.CreditTransaction

	// Persistence for results and changes
	results             map[string]*models.SingleVerificationResponse
	userResults         map[string][]*models.SingleVerificationResponse
	emailIndex          map[string]*models.SingleVerificationResponse // "userID:normEmail" -> latest response
	verificationChanges map[string][]changedetect.ChangeRecord        // "userID:normEmail" -> historical changes

	// Idempotency cache: "userID:key" -> response
	idempotencyStore map[string]*models.SingleVerificationResponse

	// In-flight request locking to prevent duplicate concurrent deduction for same key
	inFlightMu sync.Mutex
	inFlight   map[string]*sync.WaitGroup
}

// VerificationServiceConfig allows injecting custom pipeline, database, and freshness rules
type VerificationServiceConfig struct {
	Database        database.Database
	Pipeline        *verifier.Pipeline
	FreshnessConfig *freshness.Config
}

// NewVerificationService creates a production-ready VerificationService
func NewVerificationService(cfg VerificationServiceConfig) *DefaultVerificationService {
	p := cfg.Pipeline
	if p == nil {
		p = verifier.NewPipeline(verifier.PipelineConfig{
			FromEmail:  "verify@emailverifierpro.com",
			HeloDomain: "verify.emailverifierpro.com",
			Timeout:    5 * time.Second,
		})
	}

	freshCfg := freshness.DefaultConfig()
	if cfg.FreshnessConfig != nil {
		freshCfg = *cfg.FreshnessConfig
	}

	return &DefaultVerificationService{
		db:               cfg.Database,
		pipeline:         p,
		freshnessCfg:     freshCfg,
		credits:          make(map[string]*models.UserCredits),
		transactions:     make(map[string][]*models.CreditTransaction),
		results:             make(map[string]*models.SingleVerificationResponse),
		userResults:         make(map[string][]*models.SingleVerificationResponse),
		emailIndex:          make(map[string]*models.SingleVerificationResponse),
		verificationChanges: make(map[string][]changedetect.ChangeRecord),
		idempotencyStore:    make(map[string]*models.SingleVerificationResponse),
		inFlight:            make(map[string]*sync.WaitGroup),
	}
}

// GenerateUUID generates an RFC 4122 Version 4 UUID without external dependencies
func GenerateUUID() string {
	var uuid [16]byte
	_, _ = rand.Read(uuid[:])
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // Version 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

// GetCredits retrieves the current available credit balance for a user
func (s *DefaultVerificationService) GetCredits(ctx context.Context, userID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	uc, exists := s.credits[userID]
	if !exists {
		// Initialize default 100 free credits for new user
		uc = &models.UserCredits{
			UserID:            userID,
			Balance:           100,
			Reserved:          0,
			LifetimePurchased: 100,
			LifetimeConsumed:  0,
			UpdatedAt:         time.Now().UTC(),
		}
		s.credits[userID] = uc
	}
	return uc.Balance, nil
}

// SetCredits directly adjusts user balance (useful for test seeding or admin grants)
func (s *DefaultVerificationService) SetCredits(userID string, balance int64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	uc, exists := s.credits[userID]
	if !exists {
		uc = &models.UserCredits{
			UserID:            userID,
			Balance:           balance,
			Reserved:          0,
			LifetimePurchased: balance,
			LifetimeConsumed:  0,
			UpdatedAt:         time.Now().UTC(),
		}
		s.credits[userID] = uc
	} else {
		uc.Balance = balance
		uc.UpdatedAt = time.Now().UTC()
	}
}

// GetTransactions returns all credit ledger records for an account
func (s *DefaultVerificationService) GetTransactions(ctx context.Context, userID string) []*models.CreditTransaction {
	s.mu.RLock()
	defer s.mu.RUnlock()

	txList := s.transactions[userID]
	out := make([]*models.CreditTransaction, len(txList))
	copy(out, txList)
	return out
}

// enrichFreshness computes and stamps live temporal freshness onto a verification record
func (s *DefaultVerificationService) enrichFreshness(resp *models.SingleVerificationResponse) {
	if resp == nil {
		return
	}
	res := freshness.Calculate(resp.VerifiedAt, time.Now().UTC(), s.freshnessCfg)
	resp.Freshness = string(res.State)
	resp.FreshnessAgeDays = res.AgeDays
	resp.FreshnessLabel = res.Label
	resp.StalenessWarning = res.StalenessWarning
	resp.AccuracyNotice = res.AccuracyNotice
	resp.NeedsReverification = res.NeedsReverification
}

// GetVerificationResult retrieves an existing verification record by ID enriched with live freshness
func (s *DefaultVerificationService) GetVerificationResult(ctx context.Context, resultID string) (*models.SingleVerificationResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	res, exists := s.results[resultID]
	if !exists {
		return nil, errors.New("verification result not found")
	}

	clone := *res
	s.enrichFreshness(&clone)
	return &clone, nil
}

// ListVerifications returns paginated, filtered verification results for a user with dynamic freshness
func (s *DefaultVerificationService) ListVerifications(ctx context.Context, userID string, limit, offset int, status, search string) ([]*models.SingleVerificationResponse, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	items := s.userResults[userID]
	searchLower := strings.ToLower(strings.TrimSpace(search))
	statusLower := strings.ToLower(strings.TrimSpace(status))

	var filtered []*models.SingleVerificationResponse
	for _, item := range items {
		if item == nil {
			continue
		}
		if statusLower != "" && statusLower != "all" && strings.ToLower(item.Status) != statusLower {
			continue
		}
		if searchLower != "" {
			if !strings.Contains(strings.ToLower(item.Email), searchLower) &&
				!strings.Contains(strings.ToLower(item.Domain), searchLower) &&
				!strings.Contains(strings.ToLower(item.Provider), searchLower) {
				continue
			}
		}
		filtered = append(filtered, item)
	}

	total := len(filtered)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []*models.SingleVerificationResponse{}, total, nil
	}

	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}

	result := make([]*models.SingleVerificationResponse, end-offset)
	for i, item := range filtered[offset:end] {
		clone := *item
		s.enrichFreshness(&clone)
		result[i] = &clone
	}
	return result, total, nil
}

// deductCreditInternal performs atomic, thread-safe credit deduction
// Precondition: caller MUST have confirmed verification will start successfully
func (s *DefaultVerificationService) deductCreditInternal(userID string, amount int64, refID, desc string) (*models.CreditTransaction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	uc, exists := s.credits[userID]
	if !exists {
		uc = &models.UserCredits{
			UserID:            userID,
			Balance:           100,
			Reserved:          0,
			LifetimePurchased: 100,
			LifetimeConsumed:  0,
			UpdatedAt:         time.Now().UTC(),
		}
		s.credits[userID] = uc
	}

	if uc.Balance < amount {
		return nil, ErrInsufficientCredits
	}

	uc.Balance -= amount
	uc.LifetimeConsumed += amount
	uc.UpdatedAt = time.Now().UTC()

	tx := &models.CreditTransaction{
		ID:           GenerateUUID(),
		UserID:       userID,
		Amount:       -amount,
		BalanceAfter: uc.Balance,
		Type:         "single_verification",
		ReferenceID:  refID,
		Description:  desc,
		CreatedAt:    time.Now().UTC(),
	}

	s.transactions[userID] = append(s.transactions[userID], tx)
	return tx, nil
}

// ReserveCredits atomically reserves credits for a bulk job
func (s *DefaultVerificationService) ReserveCredits(ctx context.Context, userID string, amount int64, refID, desc string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	uc, exists := s.credits[userID]
	if !exists {
		uc = &models.UserCredits{
			UserID:            userID,
			Balance:           100,
			Reserved:          0,
			LifetimePurchased: 100,
			LifetimeConsumed:  0,
			UpdatedAt:         time.Now().UTC(),
		}
		s.credits[userID] = uc
	}

	if uc.Balance < amount {
		return ErrInsufficientCredits
	}

	uc.Balance -= amount
	uc.Reserved += amount
	uc.UpdatedAt = time.Now().UTC()

	tx := &models.CreditTransaction{
		ID:           GenerateUUID(),
		UserID:       userID,
		Amount:       -amount,
		BalanceAfter: uc.Balance,
		Type:         "bulk_reserve",
		ReferenceID:  refID,
		Description:  desc,
		CreatedAt:    time.Now().UTC(),
	}

	s.transactions[userID] = append(s.transactions[userID], tx)
	return nil
}

// RefundCredits refunds reserved (or deducted) credits back to the user's available balance
func (s *DefaultVerificationService) RefundCredits(ctx context.Context, userID string, amount int64, refID, desc string) error {
	if amount <= 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	uc, exists := s.credits[userID]
	if !exists {
		uc = &models.UserCredits{
			UserID:            userID,
			Balance:           100,
			Reserved:          0,
			LifetimePurchased: 100,
			LifetimeConsumed:  0,
			UpdatedAt:         time.Now().UTC(),
		}
		s.credits[userID] = uc
	}

	if uc.Reserved >= amount {
		uc.Reserved -= amount
	} else {
		uc.Reserved = 0
	}

	uc.Balance += amount
	uc.UpdatedAt = time.Now().UTC()

	tx := &models.CreditTransaction{
		ID:           GenerateUUID(),
		UserID:       userID,
		Amount:       amount,
		BalanceAfter: uc.Balance,
		Type:         "bulk_refund",
		ReferenceID:  refID,
		Description:  desc,
		CreatedAt:    time.Now().UTC(),
	}

	s.transactions[userID] = append(s.transactions[userID], tx)
	return nil
}

// ConsumeReservedCredits transitions reserved credits into consumed credits as jobs finish
func (s *DefaultVerificationService) ConsumeReservedCredits(ctx context.Context, userID string, amount int64, refID, desc string) error {
	if amount <= 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	uc, exists := s.credits[userID]
	if !exists {
		return nil
	}

	if uc.Reserved >= amount {
		uc.Reserved -= amount
	} else {
		uc.Reserved = 0
	}
	uc.LifetimeConsumed += amount
	uc.UpdatedAt = time.Now().UTC()
	return nil
}

// VerifyEmail delegates to VerifyEmailWithOptions with forceReverify=false (allowing smart fresh caching)
func (s *DefaultVerificationService) VerifyEmail(
	ctx context.Context,
	userID, email, idempotencyKey string,
) (*models.SingleVerificationResponse, bool, error) {
	return s.VerifyEmailWithOptions(ctx, userID, email, idempotencyKey, false)
}

// Reverify forces a fresh re-run of a previously verified email record, deducting 1 credit
func (s *DefaultVerificationService) Reverify(ctx context.Context, userID, resultID string) (*models.SingleVerificationResponse, error) {
	s.mu.RLock()
	existing, exists := s.results[resultID]
	s.mu.RUnlock()

	if !exists || existing == nil {
		return nil, errors.New("verification result not found")
	}

	if existing.UserID != "" && existing.UserID != userID {
		return nil, errors.New("unauthorized access to verification record")
	}

	resp, _, err := s.VerifyEmailWithOptions(ctx, userID, existing.Email, "", true)
	return resp, err
}

// VerifyEmailWithOptions executes verification with freshness evaluation, smart credit avoidance, and idempotency
func (s *DefaultVerificationService) VerifyEmailWithOptions(
	ctx context.Context,
	userID, email, idempotencyKey string,
	forceReverify bool,
) (*models.SingleVerificationResponse, bool, error) {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	emailKey := userID + ":" + normEmail

	// Retrieve prior verification state for change detection and smart fresh cache lookup
	s.mu.RLock()
	previousResult := s.emailIndex[emailKey]
	s.mu.RUnlock()

	// 1. Smart Fresh Cache Lookup (Avoid Unnecessary Credit Deductions)
	// If the user does not explicitly force a reverification and did not supply a distinct transaction idempotency key,
	// and an existing verification is still FRESH (0-7 days), return the cached result without deducting credits!
	if !forceReverify && idempotencyKey == "" && previousResult != nil {
		freshCalc := freshness.Calculate(previousResult.VerifiedAt, time.Now().UTC(), s.freshnessCfg)
		if freshCalc.State == freshness.StateFresh {
			// Record is still fresh: return cached result without credit deduction
			clone := *previousResult
			s.enrichFreshness(&clone)
			clone.IsCached = true
			clone.CreditsDeducted = 0
			return &clone, true, nil
		}
	}

	// 2. Idempotency Check: if key provided, check if response was already generated
	if idempotencyKey != "" {
		cacheKey := userID + ":" + idempotencyKey

		s.mu.RLock()
		cached, exists := s.idempotencyStore[cacheKey]
		s.mu.RUnlock()

		if exists && cached != nil {
			clone := *cached
			s.enrichFreshness(&clone)
			clone.IsCached = true
			clone.CreditsDeducted = 0
			return &clone, true, nil
		}

		// Handle concurrent in-flight requests with identical idempotency key
		s.inFlightMu.Lock()
		wg, inProgress := s.inFlight[cacheKey]
		if inProgress {
			s.inFlightMu.Unlock()
			wg.Wait()

			s.mu.RLock()
			cached, exists = s.idempotencyStore[cacheKey]
			s.mu.RUnlock()
			if exists && cached != nil {
				clone := *cached
				s.enrichFreshness(&clone)
				clone.IsCached = true
				clone.CreditsDeducted = 0
				return &clone, true, nil
			}
		} else {
			wg = &sync.WaitGroup{}
			wg.Add(1)
			s.inFlight[cacheKey] = wg
			s.inFlightMu.Unlock()

			defer func() {
				s.inFlightMu.Lock()
				delete(s.inFlight, cacheKey)
				s.inFlightMu.Unlock()
				wg.Done()
			}()
		}
	}

	// 3. Pre-flight Credit Balance Check
	// Never deduct credits if verification cannot be started successfully
	currentBalance, err := s.GetCredits(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if currentBalance < 1 {
		return nil, false, ErrInsufficientCredits
	}

	// 4. Atomically Deduct 1 Credit
	resultID := GenerateUUID()
	desc := "Single email verification: " + normEmail
	if forceReverify {
		desc = "Single email reverification: " + normEmail
	}
	tx, err := s.deductCreditInternal(userID, 1, resultID, desc)
	if err != nil {
		return nil, false, err
	}

	// 5. Execute the 13-stage Verification Pipeline
	startTime := time.Now()
	pipelineResult := s.pipeline.Verify(ctx, normEmail)
	durationMs := float64(time.Since(startTime).Microseconds()) / 1000.0
	if durationMs <= 0 && pipelineResult.DurationMs > 0 {
		durationMs = pipelineResult.DurationMs
	}
	if durationMs <= 0 {
		durationMs = 1.0
	}
	durationSec := durationMs / 1000.0

	// Record telemetry metrics
	monitoring.Default().RecordVerification(durationMs, nil)
	for _, c := range pipelineResult.Checks {
		if !c.Passed {
			if c.Name == "smtp" || c.Name == "greylist" || c.Name == "catch_all" {
				reason := c.Details
				if reason == "" {
					reason = c.Name + "_failed"
				}
				monitoring.Default().RecordSMTPFailure(reason)
			} else if c.Name == "dns_records" || c.Name == "mx" {
				reason := c.Details
				if reason == "" {
					reason = c.Name + "_failed"
				}
				monitoring.Default().RecordDNSFailure(reason)
			}
		}
	}

	verifiedAt := time.Now().UTC()
	if !pipelineResult.VerifiedAt.IsZero() {
		verifiedAt = pipelineResult.VerifiedAt
	}

	// 6. Construct SingleVerificationResponse with Freshness and Cost Accounting
	response := &models.SingleVerificationResponse{
		ID:                   resultID,
		UserID:               userID,
		Email:                normEmail,
		Status:               pipelineResult.Status,
		Score:                pipelineResult.Score,
		RiskLevel:            pipelineResult.RiskLevel,
		RiskScore:            pipelineResult.RiskScore,
		Reason:               string(pipelineResult.Reason),
		ReasonCodes:          pipelineResult.ReasonCodes,
		Checks:               pipelineResult.Checks,
		Domain:               pipelineResult.Domain,
		Provider:             pipelineResult.Provider,
		IsDeliverable:        pipelineResult.IsDeliverable,
		IsRisky:              pipelineResult.IsRisky,
		IsDisposable:         pipelineResult.IsDisposable,
		IsRole:               pipelineResult.IsRole,
		IsCatchAll:           pipelineResult.IsCatchAll,
		VerifiedAt:           verifiedAt,
		VerificationDuration: durationSec,
		IsCached:             false,
		CreditsDeducted:      1,
	}

	// 7. Calculate and stamp freshness telemetry
	s.enrichFreshness(response)

	// 8. Verification and Domain Change Detection (Historical comparison)
	if previousResult != nil && previousResult.ID != resultID {
		var prevChecks []changedetect.CheckSnapshot
		for _, c := range previousResult.Checks {
			prevChecks = append(prevChecks, changedetect.CheckSnapshot{
				Name:        c.Name,
				Passed:      c.Passed,
				Status:      c.Status,
				Description: c.Details,
			})
		}
		var currChecks []changedetect.CheckSnapshot
		for _, c := range response.Checks {
			currChecks = append(currChecks, changedetect.CheckSnapshot{
				Name:        c.Name,
				Passed:      c.Passed,
				Status:      c.Status,
				Description: c.Details,
			})
		}

		prevSnap := changedetect.VerificationSnapshot{
			ID:         previousResult.ID,
			Email:      previousResult.Email,
			Domain:     previousResult.Domain,
			Status:     previousResult.Status,
			Score:      previousResult.Score,
			Provider:   previousResult.Provider,
			Reason:     previousResult.Reason,
			VerifiedAt: previousResult.VerifiedAt,
			Checks:     prevChecks,
		}

		currSnap := changedetect.VerificationSnapshot{
			ID:         response.ID,
			Email:      response.Email,
			Domain:     response.Domain,
			Status:     response.Status,
			Score:      response.Score,
			Provider:   response.Provider,
			Reason:     response.Reason,
			VerifiedAt: response.VerifiedAt,
			Checks:     currChecks,
		}

		changeReport := changedetect.DetectChanges(prevSnap, currSnap)
		if changeReport.HasChanged {
			response.ChangeDetection = changeReport
		}
	}

	// 9. Database Persistence & Indexes
	s.mu.Lock()
	s.results[resultID] = response
	s.userResults[userID] = append([]*models.SingleVerificationResponse{response}, s.userResults[userID]...)
	s.emailIndex[emailKey] = response
	if response.ChangeDetection != nil && len(response.ChangeDetection.Changes) > 0 {
		s.verificationChanges[emailKey] = append(response.ChangeDetection.Changes, s.verificationChanges[emailKey]...)
	}

	// 10. Store Idempotency Record if key was provided
	if idempotencyKey != "" {
		cacheKey := userID + ":" + idempotencyKey
		s.idempotencyStore[cacheKey] = response
	}
	s.mu.Unlock()

	_ = tx // Reference recorded in transaction ledger

	return response, false, nil
}

// GetVerificationChanges retrieves the chronological transition history for a given email
func (s *DefaultVerificationService) GetVerificationChanges(ctx context.Context, userID, email string) []changedetect.ChangeRecord {
	normEmail := strings.ToLower(strings.TrimSpace(email))
	emailKey := userID + ":" + normEmail

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.verificationChanges[emailKey]
}

// RecordPreviousVerification stores a verification record for historical baseline imports or testing
func (s *DefaultVerificationService) RecordPreviousVerification(res *models.SingleVerificationResponse) {
	if res == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	normEmail := strings.ToLower(strings.TrimSpace(res.Email))
	emailKey := res.UserID + ":" + normEmail

	s.results[res.ID] = res
	s.userResults[res.UserID] = append([]*models.SingleVerificationResponse{res}, s.userResults[res.UserID]...)
	s.emailIndex[emailKey] = res
}

