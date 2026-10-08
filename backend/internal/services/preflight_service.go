package services

import (
	"context"
	"strings"

	"github.com/emailverifierpro/backend/internal/models"
	"github.com/emailverifierpro/backend/pkg/preflight"
)

// PreFlightService generates Campaign Pre-Flight reports for completed bulk jobs.
type PreFlightService interface {
	GetPreFlightReport(ctx context.Context, userID, jobID string) (*models.PreFlightReportResponse, error)
}

// DefaultPreFlightService wires together the BulkVerificationService and the
// preflight Analyzer.
type DefaultPreFlightService struct {
	bulkSvc  BulkVerificationService
	analyzer *preflight.Analyzer
}

// NewPreFlightService returns an initialised PreFlightService.
func NewPreFlightService(bulkSvc BulkVerificationService) *DefaultPreFlightService {
	return &DefaultPreFlightService{
		bulkSvc:  bulkSvc,
		analyzer: preflight.NewAnalyzer(),
	}
}

// GetPreFlightReport fetches the bulk job and runs the pre-flight analysis.
// The job does not need to be 100 % complete — partial results are analysed as-is.
func (s *DefaultPreFlightService) GetPreFlightReport(ctx context.Context, userID, jobID string) (*models.PreFlightReportResponse, error) {
	job, err := s.bulkSvc.GetJob(ctx, userID, jobID)
	if err != nil {
		return nil, err
	}

	// Convert internal result rows into preflight.EmailRow values.
	rows := make([]preflight.EmailRow, 0, len(job.Results))
	for _, r := range job.Results {
		if r == nil {
			continue
		}
		rows = append(rows, preflight.EmailRow{
			Status:       strings.ToLower(r.Status),
			IsDisposable: r.IsDisposable,
			IsRole:       r.IsRole,
			IsCatchAll:   r.IsCatchAll,
			Freshness:    strings.ToLower(r.Freshness),
		})
	}

	report := s.analyzer.Analyze(job.ID, job.FileName, job.CreatedAt, rows)
	return models.ToHTTPPreFlightReport(report), nil
}
