package credits

import (
	"errors"
	"time"
)

// Standard credit errors
var (
	ErrInsufficientCredits = errors.New("insufficient verification credits")
	ErrNegativeBalance     = errors.New("operation would result in a negative credit balance")
	ErrInvalidAmount       = errors.New("credit amount must be strictly positive")
	ErrDuplicateTransaction = errors.New("transaction already recorded with this reference ID (idempotent duplicate)")
	ErrAccountNotFound     = errors.New("credit account not found")
	ErrInvalidPackage      = errors.New("invalid or unrecognized credit package ID")
)

// TransactionType identifies the immutable ledger entry category
type TransactionType string

const (
	TxTypeSignupGrant           TransactionType = "signup_grant"
	TxTypePurchase              TransactionType = "purchase"
	TxTypeSingleVerification    TransactionType = "single_verification"
	TxTypeBulkReserve           TransactionType = "bulk_verification_reserve"
	TxTypeBulkCharge            TransactionType = "bulk_verification_charge"
	TxTypeBulkRefund            TransactionType = "bulk_verification_refund"
	TxTypeAdminAdjustment       TransactionType = "admin_adjustment"
)

// CreditAccount represents the live balance and lifetime metrics for a user
type CreditAccount struct {
	UserID            string    `json:"user_id"`
	Balance           int64     `json:"balance"`
	Reserved          int64     `json:"reserved"`
	Available         int64     `json:"available"` // Balance (available to spend)
	LifetimePurchased int64     `json:"lifetime_purchased"`
	LifetimeConsumed  int64     `json:"lifetime_consumed"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// CreditTransaction represents an immutable audit log record in the credit ledger
type CreditTransaction struct {
	ID           string                 `json:"id"`
	UserID       string                 `json:"user_id"`
	Amount       int64                  `json:"amount"` // Positive for additions, negative for deductions
	BalanceAfter int64                  `json:"balance_after"`
	Type         TransactionType        `json:"type"`
	ReferenceID  string                 `json:"reference_id,omitempty"`
	Description  string                 `json:"description"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
	CreatedAt    time.Time              `json:"created_at"`
}

// CreditPackage defines an authorized server-side pricing tier
type CreditPackage struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Credits     int64    `json:"credits"`
	PriceUSD    float64  `json:"price_usd"`
	PriceFormatted string `json:"price_formatted"`
	Popular     bool     `json:"popular"`
	Features    []string `json:"features"`
}

// AuthorizedPackages returns the immutable, backend-enforced credit packages catalog.
// Clients NEVER specify arbitrary credit quantities during purchase; they must reference an ID.
var AuthorizedPackages = map[string]CreditPackage{
	"starter_5k": {
		ID:             "starter_5k",
		Name:           "Starter Pack",
		Credits:        5000,
		PriceUSD:       29.00,
		PriceFormatted: "$29",
		Popular:        false,
		Features: []string{
			"5,000 Email Verifications",
			"Single & Bulk CSV upload",
			"Full Port 25 SMTP handshake",
			"Never expires",
		},
	},
	"growth_25k": {
		ID:             "growth_25k",
		Name:           "Growth Pack",
		Credits:        25000,
		PriceUSD:       99.00,
		PriceFormatted: "$99",
		Popular:        true,
		Features: []string{
			"25,000 Email Verifications",
			"Higher concurrency (16 workers)",
			"Domain intelligence API",
			"Dedicated webhook endpoints",
			"Priority queue processing",
		},
	},
	"scale_100k": {
		ID:             "scale_100k",
		Name:           "Scale Pack",
		Credits:        100000,
		PriceUSD:       299.00,
		PriceFormatted: "$299",
		Popular:        false,
		Features: []string{
			"100,000 Email Verifications",
			"Custom SMTP rate limits",
			"Dedicated account engineer",
			"Custom retention policy",
			"99.9% uptime SLA",
		},
	},
}

// BulkEstimateRequest contains input for calculating required credits
type BulkEstimateRequest struct {
	EmailCount int `json:"email_count"`
}

// BulkEstimateResponse contains server-calculated credit requirements
type BulkEstimateResponse struct {
	EmailCount            int   `json:"email_count"`
	RequiredCredits       int64 `json:"required_credits"`
	CostPerEmail          int64 `json:"cost_per_email"`
	CurrentBalance        int64 `json:"current_balance"`
	ReservedBalance       int64 `json:"reserved_balance"`
	HasSufficientCredits  bool  `json:"has_sufficient_credits"`
	Shortfall             int64 `json:"shortfall"`
}

// PurchaseRequest encapsulates package checkout requests
type PurchaseRequest struct {
	PackageID        string `json:"package_id"`
	PaymentReference string `json:"payment_reference,omitempty"`
}

// PurchaseResponse returned after successful transaction
type PurchaseResponse struct {
	Success      bool               `json:"success"`
	Transaction  *CreditTransaction `json:"transaction"`
	NewBalance   int64              `json:"new_balance"`
	PackageName  string             `json:"package_name"`
	CreditsAdded int64              `json:"credits_added"`
}
