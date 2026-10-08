package credits

import (
	"context"
	"crypto/rand"
	"fmt"
	"sync"
	"time"
)

// Store defines persistent or memory-backed storage for credit balances and transaction audit logs
type Store interface {
	GetAccount(ctx context.Context, userID string) (*CreditAccount, error)
	CreateAccountIfMissing(ctx context.Context, userID string, initialBalance int64) (*CreditAccount, error)
	Deduct(ctx context.Context, userID string, amount int64, txType TransactionType, refID, desc string, metadata map[string]interface{}) (*CreditTransaction, error)
	Reserve(ctx context.Context, userID string, amount int64, refID, desc string, metadata map[string]interface{}) (*CreditTransaction, error)
	ConsumeReserved(ctx context.Context, userID string, amount int64, refID, desc string) error
	Refund(ctx context.Context, userID string, amount int64, txType TransactionType, refID, desc string, metadata map[string]interface{}) (*CreditTransaction, error)
	RefundReserved(ctx context.Context, userID string, amount int64, refID, desc string, metadata map[string]interface{}) (*CreditTransaction, error)
	AddCredits(ctx context.Context, userID string, amount int64, txType TransactionType, refID, desc string, metadata map[string]interface{}) (*CreditTransaction, error)
	GetTransactions(ctx context.Context, userID string, limit, offset int) ([]*CreditTransaction, int, error)
}

// MemoryStore provides a high-performance, race-condition-safe in-memory implementation
// with striped per-user mutexes and idempotent transaction deduping.
type MemoryStore struct {
	mu           sync.RWMutex
	accounts     map[string]*CreditAccount
	transactions map[string][]*CreditTransaction // userID -> transactions (newest first)
	seenRefs     map[string]*CreditTransaction   // composite key "userID:refID:txType" -> tx
	userLocks    map[string]*sync.Mutex          // per-user mutex for zero-lock contention across accounts
	locksMu      sync.Mutex
}

// NewMemoryStore initializes a new thread-safe memory store
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		accounts:     make(map[string]*CreditAccount),
		transactions: make(map[string][]*CreditTransaction),
		seenRefs:     make(map[string]*CreditTransaction),
		userLocks:    make(map[string]*sync.Mutex),
	}
}

func (s *MemoryStore) getUserLock(userID string) *sync.Mutex {
	s.locksMu.Lock()
	defer s.locksMu.Unlock()
	l, ok := s.userLocks[userID]
	if !ok {
		l = &sync.Mutex{}
		s.userLocks[userID] = l
	}
	return l
}

func generateUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// GetAccount returns a copy of the user's credit balance
func (s *MemoryStore) GetAccount(ctx context.Context, userID string) (*CreditAccount, error) {
	s.mu.RLock()
	acc, exists := s.accounts[userID]
	s.mu.RUnlock()

	if !exists {
		// Auto-initialize new user account with default 100 credits
		return s.CreateAccountIfMissing(ctx, userID, 100)
	}

	clone := *acc
	clone.Available = clone.Balance
	return &clone, nil
}

func (s *MemoryStore) initAccountLocked(userID string, initialBalance int64) *CreditAccount {
	if acc, exists := s.accounts[userID]; exists {
		return acc
	}
	now := time.Now().UTC()
	acc := &CreditAccount{
		UserID:            userID,
		Balance:           initialBalance,
		Reserved:          0,
		Available:         initialBalance,
		LifetimePurchased: initialBalance,
		LifetimeConsumed:  0,
		UpdatedAt:         now,
	}
	s.accounts[userID] = acc

	if initialBalance > 0 {
		tx := &CreditTransaction{
			ID:           generateUUID(),
			UserID:       userID,
			Amount:       initialBalance,
			BalanceAfter: initialBalance,
			Type:         TxTypeSignupGrant,
			ReferenceID:  "signup_" + userID,
			Description:  "Welcome bonus: 100 free verification credits",
			CreatedAt:    now,
		}
		s.transactions[userID] = append([]*CreditTransaction{tx}, s.transactions[userID]...)
		s.seenRefs[fmt.Sprintf("%s:%s:%s", userID, tx.ReferenceID, tx.Type)] = tx
	}

	return acc
}

// CreateAccountIfMissing initializes account if it does not already exist
func (s *MemoryStore) CreateAccountIfMissing(ctx context.Context, userID string, initialBalance int64) (*CreditAccount, error) {
	uLock := s.getUserLock(userID)
	uLock.Lock()
	defer uLock.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	acc := s.initAccountLocked(userID, initialBalance)
	clone := *acc
	clone.Available = clone.Balance
	return &clone, nil
}

// Deduct atomically deducts credits preventing negative balances and double charging
func (s *MemoryStore) Deduct(
	ctx context.Context,
	userID string,
	amount int64,
	txType TransactionType,
	refID, desc string,
	metadata map[string]interface{},
) (*CreditTransaction, error) {
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	uLock := s.getUserLock(userID)
	uLock.Lock()
	defer uLock.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. Check idempotency if refID provided
	if refID != "" {
		dedupKey := fmt.Sprintf("%s:%s:%s", userID, refID, txType)
		if existing, found := s.seenRefs[dedupKey]; found {
			return existing, ErrDuplicateTransaction
		}
	}

	// 2. Fetch or initialize account
	acc, exists := s.accounts[userID]
	if !exists {
		acc = s.initAccountLocked(userID, 100)
	}

	// 3. Strict negative balance prevention
	if acc.Balance < amount {
		return nil, ErrInsufficientCredits
	}

	// 4. Update balances
	acc.Balance -= amount
	acc.LifetimeConsumed += amount
	acc.UpdatedAt = time.Now().UTC()

	// 5. Append immutable audit transaction
	tx := &CreditTransaction{
		ID:           generateUUID(),
		UserID:       userID,
		Amount:       -amount,
		BalanceAfter: acc.Balance,
		Type:         txType,
		ReferenceID:  refID,
		Description:  desc,
		Metadata:     metadata,
		CreatedAt:    time.Now().UTC(),
	}

	s.transactions[userID] = append([]*CreditTransaction{tx}, s.transactions[userID]...)
	if refID != "" {
		s.seenRefs[fmt.Sprintf("%s:%s:%s", userID, refID, txType)] = tx
	}

	return tx, nil
}

// Reserve atomically holds credits for an asynchronous bulk verification job
func (s *MemoryStore) Reserve(
	ctx context.Context,
	userID string,
	amount int64,
	refID, desc string,
	metadata map[string]interface{},
) (*CreditTransaction, error) {
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	uLock := s.getUserLock(userID)
	uLock.Lock()
	defer uLock.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if refID != "" {
		dedupKey := fmt.Sprintf("%s:%s:%s", userID, refID, TxTypeBulkReserve)
		if existing, found := s.seenRefs[dedupKey]; found {
			return existing, ErrDuplicateTransaction
		}
	}

	acc, exists := s.accounts[userID]
	if !exists {
		acc = s.initAccountLocked(userID, 100)
	}

	if acc.Balance < amount {
		return nil, ErrInsufficientCredits
	}

	acc.Balance -= amount
	acc.Reserved += amount
	acc.UpdatedAt = time.Now().UTC()

	tx := &CreditTransaction{
		ID:           generateUUID(),
		UserID:       userID,
		Amount:       -amount,
		BalanceAfter: acc.Balance,
		Type:         TxTypeBulkReserve,
		ReferenceID:  refID,
		Description:  desc,
		Metadata:     metadata,
		CreatedAt:    time.Now().UTC(),
	}

	s.transactions[userID] = append([]*CreditTransaction{tx}, s.transactions[userID]...)
	if refID != "" {
		s.seenRefs[fmt.Sprintf("%s:%s:%s", userID, refID, TxTypeBulkReserve)] = tx
	}

	return tx, nil
}

// ConsumeReserved transitions reserved credits to consumed as bulk job items complete
func (s *MemoryStore) ConsumeReserved(ctx context.Context, userID string, amount int64, refID, desc string) error {
	if amount <= 0 {
		return nil
	}

	uLock := s.getUserLock(userID)
	uLock.Lock()
	defer uLock.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	acc, exists := s.accounts[userID]
	if !exists {
		return ErrAccountNotFound
	}

	if acc.Reserved >= amount {
		acc.Reserved -= amount
	} else {
		acc.Reserved = 0
	}
	acc.LifetimeConsumed += amount
	acc.UpdatedAt = time.Now().UTC()

	return nil
}

// Refund adds credits back to balance (e.g. administrative adjustment or verification error)
func (s *MemoryStore) Refund(
	ctx context.Context,
	userID string,
	amount int64,
	txType TransactionType,
	refID, desc string,
	metadata map[string]interface{},
) (*CreditTransaction, error) {
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	uLock := s.getUserLock(userID)
	uLock.Lock()
	defer uLock.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if refID != "" {
		dedupKey := fmt.Sprintf("%s:%s:%s", userID, refID, txType)
		if existing, found := s.seenRefs[dedupKey]; found {
			return existing, ErrDuplicateTransaction
		}
	}

	acc, exists := s.accounts[userID]
	if !exists {
		acc = s.initAccountLocked(userID, 100)
	}

	acc.Balance += amount
	acc.UpdatedAt = time.Now().UTC()

	tx := &CreditTransaction{
		ID:           generateUUID(),
		UserID:       userID,
		Amount:       amount,
		BalanceAfter: acc.Balance,
		Type:         txType,
		ReferenceID:  refID,
		Description:  desc,
		Metadata:     metadata,
		CreatedAt:    time.Now().UTC(),
	}

	s.transactions[userID] = append([]*CreditTransaction{tx}, s.transactions[userID]...)
	if refID != "" {
		s.seenRefs[fmt.Sprintf("%s:%s:%s", userID, refID, txType)] = tx
	}

	return tx, nil
}

// RefundReserved returns unused reserved credits back to the available balance upon job cancellation or partial failure
func (s *MemoryStore) RefundReserved(
	ctx context.Context,
	userID string,
	amount int64,
	refID, desc string,
	metadata map[string]interface{},
) (*CreditTransaction, error) {
	if amount <= 0 {
		return nil, nil
	}

	uLock := s.getUserLock(userID)
	uLock.Lock()
	defer uLock.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if refID != "" {
		dedupKey := fmt.Sprintf("%s:%s:%s", userID, refID, TxTypeBulkRefund)
		if existing, found := s.seenRefs[dedupKey]; found {
			return existing, ErrDuplicateTransaction
		}
	}

	acc, exists := s.accounts[userID]
	if !exists {
		return nil, ErrAccountNotFound
	}

	if acc.Reserved >= amount {
		acc.Reserved -= amount
	} else {
		acc.Reserved = 0
	}

	acc.Balance += amount
	acc.UpdatedAt = time.Now().UTC()

	tx := &CreditTransaction{
		ID:           generateUUID(),
		UserID:       userID,
		Amount:       amount,
		BalanceAfter: acc.Balance,
		Type:         TxTypeBulkRefund,
		ReferenceID:  refID,
		Description:  desc,
		Metadata:     metadata,
		CreatedAt:    time.Now().UTC(),
	}

	s.transactions[userID] = append([]*CreditTransaction{tx}, s.transactions[userID]...)
	if refID != "" {
		s.seenRefs[fmt.Sprintf("%s:%s:%s", userID, refID, TxTypeBulkRefund)] = tx
	}

	return tx, nil
}

// AddCredits increases the balance and lifetime purchased counters (e.g. pack purchase)
func (s *MemoryStore) AddCredits(
	ctx context.Context,
	userID string,
	amount int64,
	txType TransactionType,
	refID, desc string,
	metadata map[string]interface{},
) (*CreditTransaction, error) {
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	uLock := s.getUserLock(userID)
	uLock.Lock()
	defer uLock.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if refID != "" {
		dedupKey := fmt.Sprintf("%s:%s:%s", userID, refID, txType)
		if existing, found := s.seenRefs[dedupKey]; found {
			return existing, ErrDuplicateTransaction
		}
	}

	acc, exists := s.accounts[userID]
	if !exists {
		acc = s.initAccountLocked(userID, 100)
	}

	acc.Balance += amount
	acc.LifetimePurchased += amount
	acc.UpdatedAt = time.Now().UTC()

	tx := &CreditTransaction{
		ID:           generateUUID(),
		UserID:       userID,
		Amount:       amount,
		BalanceAfter: acc.Balance,
		Type:         txType,
		ReferenceID:  refID,
		Description:  desc,
		Metadata:     metadata,
		CreatedAt:    time.Now().UTC(),
	}

	s.transactions[userID] = append([]*CreditTransaction{tx}, s.transactions[userID]...)
	if refID != "" {
		s.seenRefs[fmt.Sprintf("%s:%s:%s", userID, refID, txType)] = tx
	}

	return tx, nil
}

// GetTransactions retrieves the immutable audit log list with pagination
func (s *MemoryStore) GetTransactions(ctx context.Context, userID string, limit, offset int) ([]*CreditTransaction, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := s.transactions[userID]
	total := len(list)

	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []*CreditTransaction{}, total, nil
	}

	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}

	res := make([]*CreditTransaction, end-offset)
	for i := offset; i < end; i++ {
		clone := *list[i]
		res[i-offset] = &clone
	}

	return res, total, nil
}
