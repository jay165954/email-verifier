package storage

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var (
	safeCharRegex = regexp.MustCompile(`[^a-zA-Z0-9._-]`)
	multipleDots  = regexp.MustCompile(`\.{2,}`)
)

// Dangerous extensions that must never be permitted under any circumstance
var dangerousExtensions = map[string]bool{
	".exe": true, ".dll": true, ".so": true, ".bin": true,
	".sh": true, ".bat": true, ".cmd": true, ".ps1": true,
	".php": true, ".phtml": true, ".jsp": true, ".asp": true, ".aspx": true,
	".js": true, ".ts": true, ".html": true, ".htm": true, ".xhtml": true,
	".py": true, ".rb": true, ".pl": true, ".cgi": true,
	".jar": true, ".war": true, ".vbs": true, ".scr": true,
}

// SanitizeFilename cleans and normalizes user-provided filenames to prevent:
// 1. Path traversal attacks (../, ..\, null bytes)
// 2. Control characters & shell injection symbols
// 3. Dangerous executable extensions
// 4. Excessively long filenames
func SanitizeFilename(rawFilename string) string {
	if rawFilename == "" {
		return "data.csv"
	}

	// 1. Strip all directory components (both / and \)
	cleaned := filepath.Base(filepath.Clean(rawFilename))
	cleaned = path.Base(cleaned)

	// Remove any null bytes or control characters
	var buf strings.Builder
	for _, r := range cleaned {
		if unicode.IsControl(r) || r == 0 {
			continue
		}
		buf.WriteRune(r)
	}
	cleaned = buf.String()

	// 2. Replace all non-alphanumeric (except . - _) with underscore
	cleaned = safeCharRegex.ReplaceAllString(cleaned, "_")

	// 3. Collapse multiple consecutive dots to prevent extension masking
	cleaned = multipleDots.ReplaceAllString(cleaned, ".")

	// 4. Trim leading/trailing dots and dashes
	cleaned = strings.Trim(cleaned, ".-_")
	if cleaned == "" {
		return "data.csv"
	}

	// 5. Inspect extension and prevent executable disguise (e.g. data.csv.exe)
	ext := strings.ToLower(filepath.Ext(cleaned))
	if dangerousExtensions[ext] {
		// Strip dangerous extension
		cleaned = strings.TrimSuffix(cleaned, filepath.Ext(cleaned))
	}

	// 6. Ensure .csv extension
	if !strings.HasSuffix(strings.ToLower(cleaned), ".csv") {
		cleaned += ".csv"
	}

	// 7. Limit length (max 100 characters)
	if len(cleaned) > 100 {
		base := cleaned[:96]
		cleaned = strings.TrimRight(base, ".-_") + ".csv"
	}

	return cleaned
}

// BuildSafeS3Key creates a sanitized, strictly-partitioned S3 key
// Format: {prefix}/{userID}/{jobID}/{safeFilename}
func BuildSafeS3Key(prefix, userID, jobID, rawFilename string) (string, error) {
	if prefix == "" {
		prefix = DefaultUploadPrefix
	}
	prefix = strings.Trim(prefix, "/")
	cleanUser := safeCharRegex.ReplaceAllString(strings.TrimSpace(userID), "_")
	cleanJob := safeCharRegex.ReplaceAllString(strings.TrimSpace(jobID), "_")

	if cleanUser == "" {
		return "", fmt.Errorf("%w: user ID cannot be empty", ErrInvalidKey)
	}
	if cleanJob == "" {
		return "", fmt.Errorf("%w: job ID cannot be empty", ErrInvalidKey)
	}

	safeName := SanitizeFilename(rawFilename)
	return fmt.Sprintf("%s/%s/%s/%s", prefix, cleanUser, cleanJob, safeName), nil
}

// ValidateAndBufferCSV checks MIME type, size limit, and verifies non-binary content.
// It returns a reader reset to the beginning with exact content length.
func ValidateAndBufferCSV(r io.Reader, maxSizeBytes int64) (io.Reader, int64, error) {
	if r == nil {
		return nil, 0, ErrEmptyUpload
	}
	if maxSizeBytes <= 0 {
		maxSizeBytes = DefaultMaxFileSize
	}

	// Read initial 512 bytes for MIME sniffing
	sniffBuf := make([]byte, 512)
	n, err := io.ReadFull(r, sniffBuf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, 0, fmt.Errorf("failed to read stream for MIME inspection: %w", err)
	}

	if n == 0 {
		return nil, 0, ErrEmptyUpload
	}

	header := sniffBuf[:n]

	// 1. Check for known binary / executable magic numbers
	if isBinaryOrExecutable(header) {
		return nil, 0, ErrInvalidMimeType
	}

	// 2. MIME sniffing
	sniffedType := http.DetectContentType(header)
	if !isAcceptableCSVContentType(sniffedType, header) {
		return nil, 0, fmt.Errorf("%w: detected %s", ErrInvalidMimeType, sniffedType)
	}

	// 3. Read the remainder up to limit + 1 to detect overflow
	var bodyBuf bytes.Buffer
	bodyBuf.Write(header)

	copied, copyErr := io.CopyN(&bodyBuf, r, maxSizeBytes-int64(n)+1)
	if copyErr != nil && copyErr != io.EOF {
		return nil, 0, fmt.Errorf("failed reading body: %w", copyErr)
	}

	totalSize := int64(n) + copied
	if totalSize > maxSizeBytes {
		return nil, 0, fmt.Errorf("%w (limit: %d bytes, got > %d bytes)", ErrFileTooLarge, maxSizeBytes, maxSizeBytes)
	}

	// Return a fresh reader over buffered content with exact size
	contentBytes := bodyBuf.Bytes()
	return bytes.NewReader(contentBytes), int64(len(contentBytes)), nil
}

func isBinaryOrExecutable(header []byte) bool {
	if len(header) >= 2 && header[0] == 'M' && header[1] == 'Z' {
		return true // Windows PE / DOS executable
	}
	if len(header) >= 4 && header[0] == 0x7f && header[1] == 'E' && header[2] == 'L' && header[3] == 'F' {
		return true // Linux ELF binary
	}
	if len(header) >= 4 && (bytes.Equal(header[:4], []byte{0xfe, 0xed, 0xfa, 0xce}) ||
		bytes.Equal(header[:4], []byte{0xfe, 0xed, 0xfa, 0xcf}) ||
		bytes.Equal(header[:4], []byte{0xcf, 0xfa, 0xed, 0xfe})) {
		return true // Mach-O binary
	}
	if len(header) >= 3 && header[0] == 0x1f && header[1] == 0x8b {
		return true // Gzip binary archive
	}
	if len(header) >= 4 && header[0] == 'P' && header[1] == 'K' && header[2] == 0x03 && header[3] == 0x04 {
		return true // ZIP archive
	}
	if bytes.Contains(bytes.ToLower(header), []byte("<script")) ||
		bytes.Contains(bytes.ToLower(header), []byte("<?php")) {
		return true // Script injection
	}
	return false
}

func isAcceptableCSVContentType(detected string, header []byte) bool {
	// Standard plain text or CSV types
	if strings.HasPrefix(detected, "text/plain") ||
		strings.HasPrefix(detected, "text/csv") ||
		strings.HasPrefix(detected, "application/csv") ||
		strings.HasPrefix(detected, "application/octet-stream") {
		// Verify bytes are UTF-8 printable or common text whitespace
		for _, b := range header {
			if b < 0x09 || (b > 0x0d && b < 0x20) {
				return false // Non-printable control char (binary)
			}
		}
		return true
	}
	return false
}
