package storage

import (
	"bytes"
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty filename",
			input:    "",
			expected: "data.csv",
		},
		{
			name:     "clean csv filename",
			input:    "users_contacts_2026.csv",
			expected: "users_contacts_2026.csv",
		},
		{
			name:     "directory traversal unix",
			input:    "../../../../etc/passwd",
			expected: "passwd.csv",
		},
		{
			name:     "directory traversal windows",
			input:    `..\..\..\boot.ini`,
			expected: "boot.ini.csv",
		},
		{
			name:     "null byte injection",
			input:    "malicious\x00file.csv",
			expected: "maliciousfile.csv",
		},
		{
			name:     "dangerous double extension exe",
			input:    "contacts.csv.exe",
			expected: "contacts.csv",
		},
		{
			name:     "dangerous script extension sh",
			input:    "deploy.sh",
			expected: "deploy.csv",
		},
		{
			name:     "dangerous php extension",
			input:    "webshell.php",
			expected: "webshell.csv",
		},
		{
			name:     "spaces and special characters",
			input:    "My Leads & Clients (Q3) *final*.csv",
			expected: "My_Leads___Clients__Q3___final_.csv",
		},
		{
			name:     "multiple consecutive dots",
			input:    "report...data....csv",
			expected: "report.data.csv",
		},
		{
			name:     "missing extension",
			input:    "email_list",
			expected: "email_list.csv",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := SanitizeFilename(tt.input)
			if result != tt.expected {
				t.Errorf("SanitizeFilename(%q) = %q, expected %q", tt.input, result, tt.expected)
			}
			if !strings.HasSuffix(result, ".csv") {
				t.Errorf("SanitizeFilename(%q) = %q does not end with .csv", tt.input, result)
			}
			if strings.Contains(result, "/") || strings.Contains(result, `\`) {
				t.Errorf("SanitizeFilename(%q) contains path separator: %q", tt.input, result)
			}
		})
	}
}

func TestBuildSafeS3Key(t *testing.T) {
	key, err := BuildSafeS3Key(DefaultUploadPrefix, "usr_123", "job_456", "my..contacts.csv")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "uploads/usr_123/job_456/my.contacts.csv"
	if key != expected {
		t.Errorf("BuildSafeS3Key = %q, expected %q", key, expected)
	}

	// Empty userID or jobID must fail
	_, err = BuildSafeS3Key(DefaultUploadPrefix, "", "job_456", "file.csv")
	if err == nil {
		t.Errorf("expected error for empty userID")
	}

	_, err = BuildSafeS3Key(DefaultUploadPrefix, "usr_123", "", "file.csv")
	if err == nil {
		t.Errorf("expected error for empty jobID")
	}
}

func TestValidateAndBufferCSV_ValidCSV(t *testing.T) {
	content := "email,first_name,last_name\nalice@example.com,Alice,Smith\nbob@example.com,Bob,Jones\n"
	reader := strings.NewReader(content)

	buffered, size, err := ValidateAndBufferCSV(reader, 1024*1024)
	if err != nil {
		t.Fatalf("valid CSV rejected: %v", err)
	}

	if size != int64(len(content)) {
		t.Errorf("expected size %d, got %d", len(content), size)
	}

	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(buffered)
	if buf.String() != content {
		t.Errorf("buffered content mismatch")
	}
}

func TestValidateAndBufferCSV_FileTooLarge(t *testing.T) {
	content := strings.Repeat("test@example.com,John,Doe\n", 500)
	reader := strings.NewReader(content)

	// Set low limit (100 bytes)
	_, _, err := ValidateAndBufferCSV(reader, 100)
	if err == nil {
		t.Fatalf("expected error for file exceeding limit")
	}
	if !strings.Contains(err.Error(), "exceeds maximum allowed size") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateAndBufferCSV_RejectBinaryMagicNumbers(t *testing.T) {
	// 1. Windows MZ executable
	mz := []byte{'M', 'Z', 0x90, 0x00, 0x03, 0x00, 0x00, 0x00}
	_, _, err := ValidateAndBufferCSV(bytes.NewReader(mz), 1024)
	if err == nil {
		t.Errorf("expected rejection of MZ executable header")
	}

	// 2. Linux ELF binary
	elf := []byte{0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00}
	_, _, err = ValidateAndBufferCSV(bytes.NewReader(elf), 1024)
	if err == nil {
		t.Errorf("expected rejection of ELF binary header")
	}

	// 3. Script tag
	script := []byte("<script>alert('xss')</script>")
	_, _, err = ValidateAndBufferCSV(bytes.NewReader(script), 1024)
	if err == nil {
		t.Errorf("expected rejection of script tag")
	}

	// 4. Empty upload
	_, _, err = ValidateAndBufferCSV(bytes.NewReader([]byte{}), 1024)
	if err == nil {
		t.Errorf("expected rejection of empty upload")
	}
}
