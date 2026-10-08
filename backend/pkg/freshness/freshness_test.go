package freshness

import (
	"testing"
	"time"
)

func TestCalculateFreshness(t *testing.T) {
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	cfg := Config{
		FreshDays: 7,
		AgingDays: 30,
	}

	tests := []struct {
		name                string
		verifiedAt          time.Time
		cfg                 Config
		expectedState       FreshnessState
		expectedDays        int
		expectWarning       bool
		needsReverification bool
	}{
		{
			name:                "Just verified (0 hours)",
			verifiedAt:          now,
			cfg:                 cfg,
			expectedState:       StateFresh,
			expectedDays:        0,
			expectWarning:       false,
			needsReverification: false,
		},
		{
			name:                "Verified 3 days ago (Fresh)",
			verifiedAt:          now.Add(-3 * 24 * time.Hour),
			cfg:                 cfg,
			expectedState:       StateFresh,
			expectedDays:        3,
			expectWarning:       false,
			needsReverification: false,
		},
		{
			name:                "Verified 7 days ago boundary (Fresh)",
			verifiedAt:          now.Add(-7 * 24 * time.Hour),
			cfg:                 cfg,
			expectedState:       StateFresh,
			expectedDays:        7,
			expectWarning:       false,
			needsReverification: false,
		},
		{
			name:                "Verified 8 days ago boundary (Aging)",
			verifiedAt:          now.Add(-8 * 24 * time.Hour),
			cfg:                 cfg,
			expectedState:       StateAging,
			expectedDays:        8,
			expectWarning:       true,
			needsReverification: false,
		},
		{
			name:                "Verified 20 days ago (Aging)",
			verifiedAt:          now.Add(-20 * 24 * time.Hour),
			cfg:                 cfg,
			expectedState:       StateAging,
			expectedDays:        20,
			expectWarning:       true,
			needsReverification: false,
		},
		{
			name:                "Verified 30 days ago boundary (Aging)",
			verifiedAt:          now.Add(-30 * 24 * time.Hour),
			cfg:                 cfg,
			expectedState:       StateAging,
			expectedDays:        30,
			expectWarning:       true,
			needsReverification: false,
		},
		{
			name:                "Verified 31 days ago boundary (Stale)",
			verifiedAt:          now.Add(-31 * 24 * time.Hour),
			cfg:                 cfg,
			expectedState:       StateStale,
			expectedDays:        31,
			expectWarning:       true,
			needsReverification: true,
		},
		{
			name:                "Verified 90 days ago (Stale)",
			verifiedAt:          now.Add(-90 * 24 * time.Hour),
			cfg:                 cfg,
			expectedState:       StateStale,
			expectedDays:        90,
			expectWarning:       true,
			needsReverification: true,
		},
		{
			name:                "Zero timestamp (Stale)",
			verifiedAt:          time.Time{},
			cfg:                 cfg,
			expectedState:       StateStale,
			expectedDays:        999,
			expectWarning:       true,
			needsReverification: true,
		},
		{
			name:       "Custom configurable window (14 days fresh, 60 days aging)",
			verifiedAt: now.Add(-10 * 24 * time.Hour),
			cfg: Config{
				FreshDays: 14,
				AgingDays: 60,
			},
			expectedState:       StateFresh,
			expectedDays:        10,
			expectWarning:       false,
			needsReverification: false,
		},
		{
			name:       "Custom configurable window (14 days fresh, 60 days aging - at 45 days aging)",
			verifiedAt: now.Add(-45 * 24 * time.Hour),
			cfg: Config{
				FreshDays: 14,
				AgingDays: 60,
			},
			expectedState:       StateAging,
			expectedDays:        45,
			expectWarning:       true,
			needsReverification: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := Calculate(tc.verifiedAt, now, tc.cfg)

			if res.State != tc.expectedState {
				t.Errorf("expected state %v, got %v", tc.expectedState, res.State)
			}
			if res.AgeDays != tc.expectedDays {
				t.Errorf("expected age days %d, got %d", tc.expectedDays, res.AgeDays)
			}
			if tc.expectWarning && res.StalenessWarning == "" {
				t.Errorf("expected staleness warning, got empty string")
			}
			if !tc.expectWarning && res.StalenessWarning != "" {
				t.Errorf("expected no staleness warning, got: %s", res.StalenessWarning)
			}
			if res.NeedsReverification != tc.needsReverification {
				t.Errorf("expected needsReverification %v, got %v", tc.needsReverification, res.NeedsReverification)
			}
			if res.AccuracyNotice == "" {
				t.Errorf("expected non-empty AccuracyNotice")
			}
		})
	}
}
