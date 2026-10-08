package credits

import (
	"context"
	"fmt"
)

// CreditService defines the core business logic for user credit accounting,
// strict server-side cost calculation, safe concurrency control, and audit tracking.
type CreditService interface {
	GetBalance(ctx context.Context, userID string) (*CreditAccount, error)
	GetTransactionHistory(ctx context.Context, userID string, limit, offset int) ([]*CreditTransaction, int, error)

	// Strict server-side cost calculation (Never trust frontend)
	CalculateSingleCost(isCached bool) int64
	CalculateBulkCost(emailCount int) (int64, error)
	EstimateBulk(ctx context.Context, userID string, emailCount int) (*BulkEstimateResponse, error)

	// Deductions & Reservations
	DeductSingleVerification(ctx context.Context, userID, email, idempotencyKey string, isCached bool) (*CreditTransaction, error)
	ReserveBulkJob(ctx context.Context, userID, jobID, fileName string, emailCount int) (*CreditTransaction, error)
	ConsumeBulkVerification(ctx context.Context, userID, jobID string, amount int64) error
	RefundBulkJob(ctx context.Context, userID, jobID string, unusedCount int64, reason string) (*CreditTransaction, error)

	// Authorized package checkout
	PurchasePackage(ctx context.Context, userID, packageID, paymentRef string) (*PurchaseResponse, error)

	// Direct adjustments
	AddCredits(ctx context.Context, userID string, amount int64, txType TransactionType, refID, desc string, metadata map[string]interface{}) (*CreditTransaction, error)
}

// DefaultCreditService implements CreditService using a persistent or in-memory Store
type DefaultCreditService struct {
	store Store
}

// NewCreditService initializes a new CreditService
func NewCreditService(store Store) *DefaultCreditService {
	if store == nil {
		store = NewMemoryStore()
	}
	return &DefaultCreditService{
		store: store,
	}
}

// GetBalance returns the user's current live balance and counters
func (s *DefaultCreditService) GetBalance(ctx context.Context, userID string) (*CreditAccount, error) {
	if userID == "" {
		return nil, ErrAccountNotFound
	}
	return s.store.GetAccount(ctx, userID)
}

// GetTransactionHistory returns the paginated audit ledger for a user
func (s *DefaultCreditService) GetTransactionHistory(ctx context.Context, userID string, limit, offset int) ([]*CreditTransaction, int, error) {
	if userID == "" {
		return []*CreditTransaction{}, 0, ErrAccountNotFound
	}
	return s.store.GetTransactions(ctx, userID, limit, offset)
}

// CalculateSingleCost enforces the server-side cost rule:
// Cached fresh verification (0-7 days) = 0 credits (free replay).
// Live verification = 1 credit.
func (s *DefaultCreditService) CalculateSingleCost(isCached bool) int64 {
	if isCached {
		return 0
	}
	return 1
}

// CalculateBulkCost strictly calculates bulk verification cost on backend:
// Exactly 1 credit per email record. Zero emails is invalid.
func (s *DefaultCreditService) CalculateBulkCost(emailCount int) (int64, error) {
	if emailCount <= 0 {
		return 0, fmt.Errorf("email count must be greater than zero, received: %d", emailCount)
	}
	return int64(emailCount), nil
}

// EstimateBulk provides upfront cost calculation and balance sufficiency evaluation
func (s *DefaultCreditService) EstimateBulk(ctx context.Context, userID string, emailCount int) (*BulkEstimateResponse, error) {
	if emailCount <= 0 {
		return nil, fmt.Errorf("email count must be greater than zero, received: %d", emailCount)
	}

	requiredCredits, err := s.CalculateBulkCost(emailCount)
	if err != nil {
		return nil, err
	}

	account, err := s.GetBalance(ctx, userID)
	if err != nil {
		return nil, err
	}

	hasSufficient := account.Balance >= requiredCredits
	var shortfall int64
	if !hasSufficient {
		shortfall = requiredCredits - account.Balance
	}

	return &BulkEstimateResponse{
		EmailCount:           emailCount,
		RequiredCredits:      requiredCredits,
		CostPerEmail:         1,
		CurrentBalance:       account.Balance,
		ReservedBalance:      account.Reserved,
		HasSufficientCredits: hasSufficient,
		Shortfall:            shortfall,
	}, nil
}

// DeductSingleVerification deducts 1 credit for a live email verification with full idempotency
func (s *DefaultCreditService) DeductSingleVerification(
	ctx context.Context,
	userID, email, idempotencyKey string,
	isCached bool,
) (*CreditTransaction, error) {
	cost := s.CalculateSingleCost(isCached)
	if cost == 0 {
		// No deduction needed for cached replay
		return nil, nil
	}

	refID := idempotencyKey
	if refID == "" {
		refID = fmt.Sprintf("verify:%s:%s", userID, email)
	}

	desc := fmt.Sprintf("Single verification: %s", email)
	metadata := map[string]interface{}{
		"email":     email,
		"is_cached": false,
		"cost":      cost,
	}

	return s.store.Deduct(ctx, userID, cost, TxTypeSingleVerification, refID, desc, metadata)
}

// ReserveBulkJob atomically reserves credits when a bulk job is submitted
func (s *DefaultCreditService) ReserveBulkJob(
	ctx context.Context,
	userID, jobID, fileName string,
	emailCount int,
) (*CreditTransaction, error) {
	requiredCredits, err := s.CalculateBulkCost(emailCount)
	if err != nil {
		return nil, err
	}

	desc := fmt.Sprintf("Bulk CSV verification reservation: %s (%d emails)", fileName, emailCount)
	metadata := map[string]interface{}{
		"job_id":      jobID,
		"file_name":   fileName,
		"email_count": emailCount,
	}

	return s.store.Reserve(ctx, userID, requiredCredits, jobID, desc, metadata)
}

// ConsumeBulkVerification marks 1 reserved credit as consumed as a bulk row is processed
func (s *DefaultCreditService) ConsumeBulkVerification(ctx context.Context, userID, jobID string, amount int64) error {
	desc := fmt.Sprintf("Processed bulk job verification row: %s", jobID)
	return s.store.ConsumeReserved(ctx, userID, amount, jobID, desc)
}

// RefundBulkJob returns unused reserved credits back to the user's available balance
func (s *DefaultCreditService) RefundBulkJob(
	ctx context.Context,
	userID, jobID string,
	unusedCount int64,
	reason string,
) (*CreditTransaction, error) {
	if unusedCount <= 0 {
		return nil, nil
	}

	desc := fmt.Sprintf("Bulk verification refund (%s): %d unused credits", reason, unusedCount)
	metadata := map[string]interface{}{
		"job_id":       jobID,
		"unused_count": unusedCount,
		"reason":       reason,
	}

	return s.store.RefundReserved(ctx, userID, unusedCount, jobID, desc, metadata)
}

// PurchasePackage validates the requested package against the server-side catalog,
// computes exact credits to grant, and updates the account atomically.
// Frontend NEVER passes the credit amount directly.
func (s *DefaultCreditService) PurchasePackage(
	ctx context.Context,
	userID, packageID, paymentRef string,
) (*PurchaseResponse, error) {
	pkg, exists := AuthorizedPackages[packageID]
	if !exists {
		return nil, ErrInvalidPackage
	}

	if paymentRef == "" {
		paymentRef = fmt.Sprintf("pay_%s_%s", packageID, userID)
	}

	desc := fmt.Sprintf("Package purchase: %s (%s credits)", pkg.Name, fmt.Sprintf("%d", pkg.Credits))
	metadata := map[string]interface{}{
		"package_id":  packageID,
		"package_name": pkg.Name,
		"price_usd":   pkg.PriceUSD,
		"credits":     pkg.Credits,
	}

	tx, err := s.store.AddCredits(ctx, userID, pkg.Credits, TxTypePurchase, paymentRef, desc, metadata)
	if err != nil {
		return nil, err
	}

	return &PurchaseResponse{
		Success:      true,
		Transaction:  tx,
		NewBalance:   tx.BalanceAfter,
		PackageName:  pkg.Name,
		CreditsAdded: pkg.Credits,
	}, nil
}

// AddCredits executes administrative or system credit adjustments
func (s *DefaultCreditService) AddCredits(
	ctx context.Context,
	userID string,
	amount int64,
	txType TransactionType,
	refID, desc string,
	metadata map[string]interface{},
) (*CreditTransaction, error) {
	return s.store.AddCredits(ctx, userID, amount, txType, refID, desc, metadata)
}
