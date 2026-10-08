package credits

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestInitialBalance(t *testing.T) {
	svc := NewCreditService(NewMemoryStore())
	ctx := context.Background()

	acc, err := svc.GetBalance(ctx, "user-new")
	if err != nil {
		t.Fatalf("unexpected error getting balance: %v", err)
	}

	if acc.Balance != 100 {
		t.Errorf("expected 100 default credits, got %d", acc.Balance)
	}
	if acc.Reserved != 0 {
		t.Errorf("expected 0 reserved credits, got %d", acc.Reserved)
	}

	// Verify signup bonus was recorded in transaction audit log
	txs, total, err := svc.GetTransactionHistory(ctx, "user-new", 10, 0)
	if err != nil {
		t.Fatalf("unexpected error getting history: %v", err)
	}
	if total != 1 || len(txs) != 1 {
		t.Fatalf("expected 1 signup grant transaction, got %d", total)
	}
	if txs[0].Type != TxTypeSignupGrant || txs[0].Amount != 100 {
		t.Errorf("unexpected tx: %+v", txs[0])
	}
}

func TestDeductSingleVerification(t *testing.T) {
	svc := NewCreditService(NewMemoryStore())
	ctx := context.Background()
	userID := "user-deduct"

	// Live verification: costs 1 credit
	tx, err := svc.DeductSingleVerification(ctx, userID, "alice@example.com", "tx-1", false)
	if err != nil {
		t.Fatalf("unexpected error deducting credit: %v", err)
	}
	if tx.Amount != -1 {
		t.Errorf("expected amount -1, got %d", tx.Amount)
	}
	if tx.BalanceAfter != 99 {
		t.Errorf("expected balance 99, got %d", tx.BalanceAfter)
	}

	// Cached replay: costs 0 credits, returns nil tx
	cachedTx, err := svc.DeductSingleVerification(ctx, userID, "alice@example.com", "tx-cached", true)
	if err != nil {
		t.Fatalf("unexpected error for cached deduction: %v", err)
	}
	if cachedTx != nil {
		t.Errorf("expected nil tx for free cached replay, got %+v", cachedTx)
	}

	// Check balance remains 99
	acc, _ := svc.GetBalance(ctx, userID)
	if acc.Balance != 99 {
		t.Errorf("expected balance 99, got %d", acc.Balance)
	}
}

func TestPreventNegativeBalance(t *testing.T) {
	store := NewMemoryStore()
	svc := NewCreditService(store)
	ctx := context.Background()
	userID := "user-poor"

	// Create account with only 2 credits
	_, err := store.CreateAccountIfMissing(ctx, userID, 2)
	if err != nil {
		t.Fatalf("setup failed: %v", err)
	}

	// Deduct 2 credits (ok)
	_, err = svc.DeductSingleVerification(ctx, userID, "a@b.com", "tx-a", false)
	if err != nil {
		t.Fatalf("expected deduction 1 to succeed: %v", err)
	}
	_, err = svc.DeductSingleVerification(ctx, userID, "b@b.com", "tx-b", false)
	if err != nil {
		t.Fatalf("expected deduction 2 to succeed: %v", err)
	}

	// 3rd deduction MUST fail
	_, err = svc.DeductSingleVerification(ctx, userID, "c@b.com", "tx-c", false)
	if err != ErrInsufficientCredits {
		t.Fatalf("expected ErrInsufficientCredits, got: %v", err)
	}

	// Balance MUST be exactly 0, NEVER negative
	acc, _ := svc.GetBalance(ctx, userID)
	if acc.Balance < 0 {
		t.Fatalf("CRITICAL: Balance went negative! %d", acc.Balance)
	}
	if acc.Balance != 0 {
		t.Errorf("expected balance 0, got %d", acc.Balance)
	}
}

func TestPreventDoubleCharging(t *testing.T) {
	svc := NewCreditService(NewMemoryStore())
	ctx := context.Background()
	userID := "user-idempotent"

	// First charge with idempotency key "tx-idemp-1"
	tx1, err := svc.DeductSingleVerification(ctx, userID, "test@test.com", "tx-idemp-1", false)
	if err != nil {
		t.Fatalf("first charge failed: %v", err)
	}
	if tx1.BalanceAfter != 99 {
		t.Errorf("expected balance 99, got %d", tx1.BalanceAfter)
	}

	// Replay same request with same idempotency key
	_, err = svc.DeductSingleVerification(ctx, userID, "test@test.com", "tx-idemp-1", false)
	if err != ErrDuplicateTransaction {
		t.Fatalf("expected ErrDuplicateTransaction on double charge attempt, got: %v", err)
	}

	// Balance MUST still be 99 (not deducted twice!)
	acc, _ := svc.GetBalance(ctx, userID)
	if acc.Balance != 99 {
		t.Errorf("expected balance to remain 99, but was double charged to %d", acc.Balance)
	}
}

func TestBulkReserveAndRefund(t *testing.T) {
	svc := NewCreditService(NewMemoryStore())
	ctx := context.Background()
	userID := "user-bulk"

	// 1. Initial 100 credits
	// Reserve 40 credits for job-1
	tx, err := svc.ReserveBulkJob(ctx, userID, "job-1", "my_leads.csv", 40)
	if err != nil {
		t.Fatalf("bulk reserve failed: %v", err)
	}
	if tx.BalanceAfter != 60 {
		t.Errorf("expected balance after reserve 60, got %d", tx.BalanceAfter)
	}

	acc, _ := svc.GetBalance(ctx, userID)
	if acc.Balance != 60 || acc.Reserved != 40 {
		t.Errorf("expected balance 60, reserved 40, got balance %d, reserved %d", acc.Balance, acc.Reserved)
	}

	// 2. Consume 15 credits
	err = svc.ConsumeBulkVerification(ctx, userID, "job-1", 15)
	if err != nil {
		t.Fatalf("consume failed: %v", err)
	}

	acc, _ = svc.GetBalance(ctx, userID)
	if acc.Reserved != 25 {
		t.Errorf("expected remaining reserved 25, got %d", acc.Reserved)
	}

	// 3. Refund the remaining 25 unused credits upon cancellation
	refundTx, err := svc.RefundBulkJob(ctx, userID, "job-1", 25, "Job cancelled by user")
	if err != nil {
		t.Fatalf("refund failed: %v", err)
	}
	if refundTx.BalanceAfter != 85 {
		t.Errorf("expected balance after refund 85, got %d", refundTx.BalanceAfter)
	}

	acc, _ = svc.GetBalance(ctx, userID)
	if acc.Balance != 85 || acc.Reserved != 0 {
		t.Errorf("expected final balance 85, reserved 0; got bal %d, res %d", acc.Balance, acc.Reserved)
	}
}

func TestPurchasePackage_ServerSideValidation(t *testing.T) {
	svc := NewCreditService(NewMemoryStore())
	ctx := context.Background()
	userID := "user-buyer"

	// 1. Valid package purchase
	resp, err := svc.PurchasePackage(ctx, userID, "growth_25k", "stripe_pi_123")
	if err != nil {
		t.Fatalf("purchase failed: %v", err)
	}
	if !resp.Success {
		t.Errorf("expected success")
	}
	if resp.CreditsAdded != 25000 {
		t.Errorf("expected 25000 credits added, got %d", resp.CreditsAdded)
	}
	if resp.NewBalance != 25100 { // 100 signup + 25000
		t.Errorf("expected 25100 new balance, got %d", resp.NewBalance)
	}

	// 2. Invalid package ID must be rejected (cannot inject arbitrary credits)
	_, err = svc.PurchasePackage(ctx, userID, "hacker_pack_999999", "fake_pay")
	if err != ErrInvalidPackage {
		t.Fatalf("expected ErrInvalidPackage for untrusted package, got: %v", err)
	}
}

func TestConcurrency_RaceConditionSafety(t *testing.T) {
	store := NewMemoryStore()
	svc := NewCreditService(store)
	ctx := context.Background()
	userID := "user-concurrent"

	// Set initial balance to exactly 30 credits
	_, err := store.CreateAccountIfMissing(ctx, userID, 30)
	if err != nil {
		t.Fatalf("setup failed: %v", err)
	}

	// Launch 50 concurrent goroutines, each trying to deduct 1 credit
	var wg sync.WaitGroup
	var successes int64
	var failures int64

	numGoroutines := 50
	wg.Add(numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			ref := fmt.Sprintf("tx-conc-%d", idx)
			_, err := svc.DeductSingleVerification(ctx, userID, "test@example.com", ref, false)
			if err == nil {
				atomic.AddInt64(&successes, 1)
			} else if err == ErrInsufficientCredits {
				atomic.AddInt64(&failures, 1)
			}
		}(i)
	}

	wg.Wait()

	if successes != 30 {
		t.Errorf("CRITICAL RACE CONDITION: Expected exactly 30 successes, got %d", successes)
	}
	if failures != 20 {
		t.Errorf("CRITICAL RACE CONDITION: Expected exactly 20 failures, got %d", failures)
	}

	acc, _ := svc.GetBalance(ctx, userID)
	if acc.Balance != 0 {
		t.Errorf("expected final balance 0, got %d", acc.Balance)
	}
	if acc.Balance < 0 {
		t.Fatalf("CRITICAL: Final balance became negative (%d) under concurrent race conditions!", acc.Balance)
	}
}
