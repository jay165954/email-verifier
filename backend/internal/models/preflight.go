package models

import (
	"time"

	"github.com/emailverifierpro/backend/pkg/preflight"
)

// PreFlightWarning is the HTTP-serialisable form of a preflight.Warning.
type PreFlightWarning struct {
	Code        string `json:"code"`
	Level       string `json:"level"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Suggestion  string `json:"suggestion,omitempty"`
}

// PreFlightCategory holds count + percentage for one quality signal.
type PreFlightCategory struct {
	Count      int     `json:"count"`
	Percentage float64 `json:"percentage"`
}

// PreFlightSignals is the HTTP-serialisable form of preflight.QualitySignals.
type PreFlightSignals struct {
	Total          int               `json:"total"`
	Deliverable    PreFlightCategory `json:"deliverable"`
	Undeliverable  PreFlightCategory `json:"undeliverable"`
	Risky          PreFlightCategory `json:"risky"`
	Unknown        PreFlightCategory `json:"unknown"`
	Disposable     PreFlightCategory `json:"disposable"`
	Role           PreFlightCategory `json:"role"`
	CatchAll       PreFlightCategory `json:"catch_all"`
	Stale          PreFlightCategory `json:"stale"`
	ReviewRequired PreFlightCategory `json:"review_required"`
}

// PreFlightAction is the HTTP-serialisable form of preflight.RecommendedAction.
type PreFlightAction struct {
	Priority      int    `json:"priority"`
	Category      string `json:"category"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	AffectedCount int    `json:"affected_count"`
}

// PreFlightReportResponse is the complete HTTP response body returned by
// GET /api/v1/bulk/jobs/{id}/preflight.
//
// All disclaimer fields are mandatory and must always be presented to users.
type PreFlightReportResponse struct {
	JobID          string             `json:"job_id"`
	FileName       string             `json:"file_name"`
	CreatedAt      time.Time          `json:"created_at"`
	GeneratedAt    time.Time          `json:"generated_at"`
	Grade          string             `json:"grade"`
	ReadinessScore int                `json:"readiness_score"`
	Summary        string             `json:"summary"`
	Signals        PreFlightSignals   `json:"signals"`
	Warnings       []PreFlightWarning `json:"warnings"`
	Actions        []PreFlightAction  `json:"recommended_actions"`
	Disclaimers    []string           `json:"disclaimers"`
}

// ToHTTPModel converts the domain PreFlightReport into the HTTP response model.
func ToHTTPPreFlightReport(r *preflight.PreFlightReport) *PreFlightReportResponse {
	if r == nil {
		return nil
	}

	warnings := make([]PreFlightWarning, len(r.Warnings))
	for i, w := range r.Warnings {
		warnings[i] = PreFlightWarning{
			Code:        w.Code,
			Level:       string(w.Level),
			Title:       w.Title,
			Description: w.Description,
			Suggestion:  w.Suggestion,
		}
	}

	actions := make([]PreFlightAction, len(r.RecommendedActions))
	for i, a := range r.RecommendedActions {
		actions[i] = PreFlightAction{
			Priority:      a.Priority,
			Category:      a.Category,
			Title:         a.Title,
			Description:   a.Description,
			AffectedCount: a.AffectedCount,
		}
	}

	s := r.Signals
	return &PreFlightReportResponse{
		JobID:       r.JobID,
		FileName:    r.FileName,
		CreatedAt:   r.CreatedAt,
		GeneratedAt: r.GeneratedAt,
		Grade:       string(r.Grade),
		ReadinessScore: r.ReadinessScore,
		Summary:     r.Summary,
		Signals: PreFlightSignals{
			Total:          s.Total,
			Deliverable:    PreFlightCategory(s.Deliverable),
			Undeliverable:  PreFlightCategory(s.Undeliverable),
			Risky:          PreFlightCategory(s.Risky),
			Unknown:        PreFlightCategory(s.Unknown),
			Disposable:     PreFlightCategory(s.Disposable),
			Role:           PreFlightCategory(s.Role),
			CatchAll:       PreFlightCategory(s.CatchAll),
			Stale:          PreFlightCategory(s.Stale),
			ReviewRequired: PreFlightCategory(s.ReviewRequired),
		},
		Warnings:    warnings,
		Actions:     actions,
		Disclaimers: r.Disclaimers,
	}
}
