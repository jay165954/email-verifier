package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
)

var (
	ErrEmptyBody         = errors.New("request body cannot be empty")
	ErrInvalidEmail      = errors.New("invalid email address format")
	ErrMissingField      = errors.New("missing required field")
	ErrStringTooLong     = errors.New("string exceeds maximum allowed length")
	domainRegex          = regexp.MustCompile(`^[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
)

// ValidateEmail checks both syntax and domain formatting
func ValidateEmail(email string) error {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return errors.New("email address cannot be empty")
	}

	if len(trimmed) > 254 {
		return ErrStringTooLong
	}

	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return ErrInvalidEmail
	}

	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 {
		return ErrInvalidEmail
	}

	domain := parts[1]
	if !domainRegex.MatchString(domain) {
		return errors.New("invalid email domain format")
	}

	return nil
}

// ValidateRequired verifies that a required string parameter is non-empty
func ValidateRequired(value, fieldName string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%w: %s", ErrMissingField, fieldName)
	}
	return nil
}

// DecodeAndValidateJSON decodes JSON body into target with max size limit
func DecodeAndValidateJSON(r *http.Request, maxBytes int64, dst interface{}) error {
	if r.Body == nil {
		return ErrEmptyBody
	}

	// Limit reader to prevent payload size DOS
	r.Body = http.MaxBytesReader(nil, r.Body, maxBytes)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return ErrEmptyBody
		}
		return fmt.Errorf("malformed JSON body: %w", err)
	}

	return nil
}
