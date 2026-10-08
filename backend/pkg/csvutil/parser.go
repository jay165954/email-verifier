package csvutil

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
)

const (
	// MaxCSVSizeBytes limits incoming uploads to 10 MB
	MaxCSVSizeBytes = 10 * 1024 * 1024
	// MaxCSVRows limits single-batch processing to 50,000 unique rows
	MaxCSVRows = 50000
)

var (
	ErrFileTooLarge       = errors.New("CSV file exceeds maximum allowed size of 10MB")
	ErrEmptyCSV           = errors.New("CSV file is empty")
	ErrMissingEmailColumn = errors.New("CSV file must contain an 'email' column")
	ErrTooManyRows        = errors.New("CSV file exceeds maximum limit of 50,000 rows")
	ErrMalformedCSV       = errors.New("malformed CSV structure")
)

// ParsedCSVResult contains parsed, deduplicated, and normalized emails
type ParsedCSVResult struct {
	TotalRows         int
	UniqueEmails      []string
	DuplicatesRemoved int
	InvalidRows       int
	DetectedColumn    string
	Headers           []string
}

// Common header variations representing email addresses
var emailColumnAliases = []string{
	"email",
	"e-mail",
	"email_address",
	"email address",
	"mail",
	"e_mail",
	"contact_email",
	"contact email",
	"user_email",
	"recipient",
	"recipient_email",
}

// ParseAndValidateCSV reads, validates, normalizes, and deduplicates an uploaded CSV
func ParseAndValidateCSV(r io.Reader, maxBytes int64) (*ParsedCSVResult, error) {
	if maxBytes <= 0 {
		maxBytes = MaxCSVSizeBytes
	}

	// Limit reader to prevent memory bombs
	limitedReader := io.LimitReader(r, maxBytes+1)
	csvReader := csv.NewReader(limitedReader)
	csvReader.LazyQuotes = true
	csvReader.TrimLeadingSpace = true
	csvReader.FieldsPerRecord = -1 // Allow variable columns across rows

	// Read header
	header, err := csvReader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, ErrEmptyCSV
		}
		return nil, fmt.Errorf("%w: %v", ErrMalformedCSV, err)
	}

	if len(header) == 0 {
		return nil, ErrEmptyCSV
	}

	// Locate email column index
	emailColIdx := -1
	detectedColName := ""

	for i, h := range header {
		cleanHeader := strings.ToLower(strings.TrimSpace(h))
		for _, alias := range emailColumnAliases {
			if cleanHeader == alias {
				emailColIdx = i
				detectedColName = h
				break
			}
		}
		if emailColIdx != -1 {
			break
		}
	}

	// Read all remaining records
	records, err := csvReader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformedCSV, err)
	}

	if len(records) > MaxCSVRows {
		return nil, ErrTooManyRows
	}

	// If header didn't match known alias, inspect column 0 or scan first row for an '@'
	if emailColIdx == -1 {
		if len(records) > 0 {
			firstRow := records[0]
			for i, val := range firstRow {
				if strings.Contains(val, "@") && strings.Contains(val, ".") {
					emailColIdx = i
					detectedColName = fmt.Sprintf("column_%d", i+1)
					break
				}
			}
		}
	}

	if emailColIdx == -1 {
		return nil, ErrMissingEmailColumn
	}

	// Process and deduplicate rows
	uniqueMap := make(map[string]bool)
	var uniqueList []string
	duplicateCount := 0
	invalidCount := 0
	totalCount := 0

	for _, row := range records {
		totalCount++
		if len(row) <= emailColIdx {
			invalidCount++
			continue
		}

		rawEmail := strings.TrimSpace(row[emailColIdx])
		if rawEmail == "" || len(rawEmail) > 254 || strings.ContainsAny(rawEmail, "\r\n\x00\t ") || !strings.Contains(rawEmail, "@") || !strings.Contains(rawEmail, ".") {
			invalidCount++
			continue
		}

		// Normalize email (lowercase, trimmed)
		normalized := strings.ToLower(rawEmail)

		if uniqueMap[normalized] {
			duplicateCount++
			continue
		}

		uniqueMap[normalized] = true
		uniqueList = append(uniqueList, normalized)
	}

	if len(uniqueList) == 0 {
		return nil, errors.New("no valid email addresses found in CSV")
	}

	return &ParsedCSVResult{
		TotalRows:         totalCount,
		UniqueEmails:      uniqueList,
		DuplicatesRemoved: duplicateCount,
		InvalidRows:       invalidCount,
		DetectedColumn:    detectedColName,
		Headers:           header,
	}, nil
}

// SanitizeCSVCell prevents CSV Formula Injection (DDE attacks)
// Spreadsheet software executes cells beginning with =, +, -, @, \t, or \r
func SanitizeCSVCell(val string) string {
	if len(val) == 0 {
		return ""
	}

	firstChar := val[0]
	// Dangerous formula prefixes in Excel, LibreOffice, Google Sheets
	if firstChar == '=' || firstChar == '+' || firstChar == '-' || firstChar == '@' || firstChar == '\t' || firstChar == '\r' {
		return "'" + val // Prefix with single quote to force text literal
	}

	trimmed := strings.TrimSpace(val)
	if len(trimmed) > 0 {
		firstTrimmed := trimmed[0]
		if firstTrimmed == '=' || firstTrimmed == '+' || firstTrimmed == '-' || firstTrimmed == '@' {
			return "'" + val
		}
	}

	return val
}

// GenerateResultsCSV converts verification results into a safe downloadable CSV
func GenerateResultsCSV(results []*models.SingleVerificationResponse) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	// CSV Header
	headers := []string{
		"email",
		"status",
		"score",
		"risk_level",
		"reason",
		"domain",
		"provider",
		"is_disposable",
		"is_role",
		"is_catch_all",
		"verified_at",
	}
	if err := w.Write(headers); err != nil {
		return nil, err
	}

	// Write rows with CSV formula injection sanitization
	for _, res := range results {
		if res == nil {
			continue
		}

		row := []string{
			SanitizeCSVCell(res.Email),
			SanitizeCSVCell(res.Status),
			SanitizeCSVCell(fmt.Sprintf("%d", res.Score)),
			SanitizeCSVCell(res.RiskLevel),
			SanitizeCSVCell(res.Reason),
			SanitizeCSVCell(res.Domain),
			SanitizeCSVCell(res.Provider),
			SanitizeCSVCell(fmt.Sprintf("%t", res.IsDisposable)),
			SanitizeCSVCell(fmt.Sprintf("%t", res.IsRole)),
			SanitizeCSVCell(fmt.Sprintf("%t", res.IsCatchAll)),
			SanitizeCSVCell(res.VerifiedAt.Format(time.RFC3339)),
		}

		if err := w.Write(row); err != nil {
			return nil, err
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
