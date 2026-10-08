package csvutil

import (
	"strings"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/pkg/models"
)

func TestParseAndValidateCSV_Valid(t *testing.T) {
	csvData := `name,email,company
Alice,Alice@example.com,Acme
Bob,BOB@EXAMPLE.COM,Widgets
Charlie,charlie@test.org,Tech
`
	res, err := ParseAndValidateCSV(strings.NewReader(csvData), 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.TotalRows != 3 {
		t.Errorf("expected 3 total rows, got %d", res.TotalRows)
	}
	if len(res.UniqueEmails) != 3 {
		t.Fatalf("expected 3 unique emails, got %d", len(res.UniqueEmails))
	}
	if res.UniqueEmails[0] != "alice@example.com" {
		t.Errorf("expected normalized email alice@example.com, got %s", res.UniqueEmails[0])
	}
	if res.UniqueEmails[1] != "bob@example.com" {
		t.Errorf("expected normalized email bob@example.com, got %s", res.UniqueEmails[1])
	}
	if res.DetectedColumn != "email" {
		t.Errorf("expected detected column 'email', got '%s'", res.DetectedColumn)
	}
}

func TestParseAndValidateCSV_Deduplication(t *testing.T) {
	csvData := `email
test@domain.com
TEST@DOMAIN.COM
test@domain.com
other@domain.com
`
	res, err := ParseAndValidateCSV(strings.NewReader(csvData), 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.TotalRows != 4 {
		t.Errorf("expected 4 total rows, got %d", res.TotalRows)
	}
	if len(res.UniqueEmails) != 2 {
		t.Errorf("expected 2 unique emails, got %d", len(res.UniqueEmails))
	}
	if res.DuplicatesRemoved != 2 {
		t.Errorf("expected 2 duplicates removed, got %d", res.DuplicatesRemoved)
	}
}

func TestParseAndValidateCSV_ColumnAliases(t *testing.T) {
	aliases := []string{"email_address", "contact email", "e-mail", "mail", "user_email"}
	for _, alias := range aliases {
		data := alias + ",name\nuser@test.com,User\n"
		res, err := ParseAndValidateCSV(strings.NewReader(data), 0)
		if err != nil {
			t.Fatalf("failed to parse with alias %s: %v", alias, err)
		}
		if len(res.UniqueEmails) != 1 || res.UniqueEmails[0] != "user@test.com" {
			t.Errorf("alias %s failed to extract email", alias)
		}
	}
}

func TestParseAndValidateCSV_InvalidRowsAndMalformations(t *testing.T) {
	csvData := `email,name
valid@example.com,Valid User
,Empty Email
notanemailwithspace @bad.com,Invalid
has\newline
valid2@example.com,Valid Two
`
	res, err := ParseAndValidateCSV(strings.NewReader(csvData), 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(res.UniqueEmails) != 2 {
		t.Errorf("expected 2 unique emails, got %d", len(res.UniqueEmails))
	}
}

func TestParseAndValidateCSV_Empty(t *testing.T) {
	_, err := ParseAndValidateCSV(strings.NewReader(""), 0)
	if err == nil {
		t.Fatal("expected error on empty CSV, got nil")
	}
}

func TestParseAndValidateCSV_MissingEmailColumn(t *testing.T) {
	data := "first_name,last_name,city\nJohn,Doe,Seattle\n"
	_, err := ParseAndValidateCSV(strings.NewReader(data), 0)
	if err == nil {
		t.Fatal("expected error on missing email column, got nil")
	}
}

func TestSanitizeCSVCell_FormulaInjection(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"=cmd|' /C calc'!A0", "'=cmd|' /C calc'!A0"},
		{"+12345", "'+12345"},
		{"-SUM(A1:A10)", "'-SUM(A1:A10)"},
		{"@SUM(A1:A10)", "'@SUM(A1:A10)"},
		{"\tmalicious", "'\tmalicious"},
		{"\rmalicious", "'\rmalicious"},
		{"user@example.com", "user@example.com"},
		{"normal text", "normal text"},
		{"", ""},
	}

	for _, tt := range tests {
		got := SanitizeCSVCell(tt.input)
		if got != tt.expected {
			t.Errorf("SanitizeCSVCell(%q) = %q; expected %q", tt.input, got, tt.expected)
		}
	}
}

func TestGenerateResultsCSV(t *testing.T) {
	results := []*models.SingleVerificationResponse{
		{
			Email:         "user@example.com",
			Status:        "deliverable",
			Score:         98,
			RiskLevel:     "low",
			Reason:        "valid_mailbox",
			Domain:        "example.com",
			Provider:      "google",
			IsDeliverable: true,
			VerifiedAt:    time.Now().UTC(),
		},
		{
			Email:         "=cmd|' /C calc'!A0", // Injected payload
			Status:        "undeliverable",
			Score:         10,
			RiskLevel:     "high",
			Reason:        "invalid_syntax",
			Domain:        "example.com",
			VerifiedAt:    time.Now().UTC(),
		},
	}

	csvBytes, err := GenerateResultsCSV(results)
	if err != nil {
		t.Fatalf("GenerateResultsCSV failed: %v", err)
	}

	output := string(csvBytes)
	if !strings.Contains(output, "email,status,score") {
		t.Errorf("expected header row, got %s", output)
	}
	if !strings.Contains(output, "user@example.com") {
		t.Errorf("expected clean email in output")
	}
	// Check formula injection escaping
	if !strings.Contains(output, "'=cmd|' /C calc'!A0") {
		t.Errorf("expected formula injection to be sanitized with leading quote, got %s", output)
	}
}
