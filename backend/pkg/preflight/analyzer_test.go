package preflight_test

import (
	"testing"
	"time"

	"github.com/emailverifierpro/backend/pkg/preflight"
)

func makeRows(deliverable, undeliverable, risky, unknown, disposable, role, catchAll, stale int) []preflight.EmailRow {
	var rows []preflight.EmailRow
	add := func(n int, r preflight.EmailRow) {
		for i := 0; i < n; i++ {
			rows = append(rows, r)
		}
	}
	add(deliverable, preflight.EmailRow{Status: "deliverable", Freshness: "fresh"})
	add(undeliverable, preflight.EmailRow{Status: "undeliverable", Freshness: "fresh"})
	add(risky, preflight.EmailRow{Status: "risky", Freshness: "fresh"})
	add(unknown, preflight.EmailRow{Status: "unknown", Freshness: "fresh"})
	add(disposable, preflight.EmailRow{Status: "deliverable", IsDisposable: true, Freshness: "fresh"})
	add(role, preflight.EmailRow{Status: "deliverable", IsRole: true, Freshness: "fresh"})
	add(catchAll, preflight.EmailRow{Status: "deliverable", IsCatchAll: true, Freshness: "fresh"})
	add(stale, preflight.EmailRow{Status: "deliverable", Freshness: "stale"})
	return rows
}

func TestAnalyzeEmptyRows(t *testing.T) {
	a := preflight.NewAnalyzer()
	report := a.Analyze("job1", "test.csv", time.Now(), nil)
	if report.Grade != preflight.QualityGradeCritical {
		t.Errorf("expected critical grade for empty rows, got %s", report.Grade)
	}
	if report.ReadinessScore != 0 {
		t.Errorf("expected score 0 for empty rows, got %d", report.ReadinessScore)
	}
}

func TestAnalyzeExcellentList(t *testing.T) {
	rows := makeRows(98, 0, 1, 1, 0, 0, 0, 0)
	a := preflight.NewAnalyzer()
	report := a.Analyze("job2", "excellent.csv", time.Now(), rows)

	if report.Grade != preflight.QualityGradeExcellent && report.Grade != preflight.QualityGradeGood {
		t.Errorf("expected excellent/good grade, got %s", report.Grade)
	}
	if report.ReadinessScore < 70 {
		t.Errorf("expected score >= 70 for high-quality list, got %d", report.ReadinessScore)
	}
}

func TestAnalyzeCriticalList(t *testing.T) {
	rows := makeRows(10, 80, 5, 5, 0, 0, 0, 0)
	a := preflight.NewAnalyzer()
	report := a.Analyze("job3", "critical.csv", time.Now(), rows)

	if report.Grade != preflight.QualityGradeCritical && report.Grade != preflight.QualityGradePoor {
		t.Errorf("expected critical/poor grade, got %s", report.Grade)
	}
	if report.ReadinessScore >= 50 {
		t.Errorf("expected score < 50 for critical list, got %d", report.ReadinessScore)
	}
}

func TestAnalyzeDisposablePenalty(t *testing.T) {
	// 70 deliverable + 30 disposable (total 100, 70% clean)
	rows := makeRows(70, 0, 0, 0, 30, 0, 0, 0)
	a := preflight.NewAnalyzer()
	report := a.Analyze("job4", "disposable.csv", time.Now(), rows)
	// 30% disposable should trigger HIGH_DISPOSABLE warning
	found := false
	for _, w := range report.Warnings {
		if w.Code == "HIGH_DISPOSABLE" {
			found = true
		}
	}
	if !found {
		t.Error("expected HIGH_DISPOSABLE warning for 30% disposable rate")
	}
}

func TestAnalyzeSignalCounts(t *testing.T) {
	rows := makeRows(50, 20, 10, 10, 5, 3, 2, 0)
	a := preflight.NewAnalyzer()
	report := a.Analyze("job5", "mixed.csv", time.Now(), rows)

	if report.Signals.Total != 100 {
		t.Errorf("expected 100 total, got %d", report.Signals.Total)
	}
	// deliverable count = 50 (pure) + 5 (disposable) + 3 (role) + 2 (catchAll) = 60
	if report.Signals.Deliverable.Count != 60 {
		t.Errorf("expected deliverable count 60, got %d", report.Signals.Deliverable.Count)
	}
	if report.Signals.Undeliverable.Count != 20 {
		t.Errorf("expected undeliverable count 20, got %d", report.Signals.Undeliverable.Count)
	}
	if report.Signals.Disposable.Count != 5 {
		t.Errorf("expected disposable count 5, got %d", report.Signals.Disposable.Count)
	}
}

func TestDisclaimersAlwaysPresent(t *testing.T) {
	a := preflight.NewAnalyzer()
	report := a.Analyze("job6", "any.csv", time.Now(), makeRows(50, 50, 0, 0, 0, 0, 0, 0))
	if len(report.Disclaimers) == 0 {
		t.Error("expected at least one disclaimer in every report")
	}
}

func TestAnalyzeStalePenalty(t *testing.T) {
	// 40 deliverable + 60 stale-deliverable
	rows := makeRows(40, 0, 0, 0, 0, 0, 0, 60)
	a := preflight.NewAnalyzer()
	report := a.Analyze("job7", "stale.csv", time.Now(), rows)

	found := false
	for _, w := range report.Warnings {
		if w.Code == "HIGH_STALE" {
			found = true
		}
	}
	if !found {
		t.Error("expected HIGH_STALE warning for 60% stale rate")
	}
}

func TestWarningsSortedBySeverity(t *testing.T) {
	// Mix of severities
	rows := makeRows(5, 80, 5, 5, 10, 0, 0, 60)
	a := preflight.NewAnalyzer()
	report := a.Analyze("job8", "severe.csv", time.Now(), rows)

	levelOrder := map[preflight.WarningLevel]int{
		preflight.WarningLevelCritical: 0,
		preflight.WarningLevelWarning:  1,
		preflight.WarningLevelCaution:  2,
		preflight.WarningLevelInfo:     3,
	}
	for i := 1; i < len(report.Warnings); i++ {
		if levelOrder[report.Warnings[i-1].Level] > levelOrder[report.Warnings[i].Level] {
			t.Errorf("warnings not sorted by severity at index %d", i)
		}
	}
}
