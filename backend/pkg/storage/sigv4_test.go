package storage

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSigV4_DeriveSigningKey(t *testing.T) {
	key := DeriveSigningKey("wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "20130524", "us-east-1", "s3")
	if len(key) != 32 {
		t.Fatalf("expected 32-byte derived key, got %d", len(key))
	}
}

func TestSigV4_SignS3Request(t *testing.T) {
	req, _ := http.NewRequest("PUT", "https://mybucket.s3.us-east-1.amazonaws.com/test.csv", strings.NewReader("email\na@b.com\n"))
	req.Header.Set("Content-Type", "text/csv")
	req.Header.Set("x-amz-server-side-encryption", "AES256")

	fixedTime := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	payloadHash := sha256Hex([]byte("email\na@b.com\n"))

	SignS3Request(req, "us-east-1", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", payloadHash, fixedTime)

	auth := req.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 ") {
		t.Fatalf("invalid authorization header: %s", auth)
	}
	if !strings.Contains(auth, "Credential=AKIAIOSFODNN7EXAMPLE/20261005/us-east-1/s3/aws4_request") {
		t.Errorf("missing or incorrect credential in auth header: %s", auth)
	}
	if !strings.Contains(auth, "SignedHeaders=") || !strings.Contains(auth, "Signature=") {
		t.Errorf("missing signed headers or signature in auth header: %s", auth)
	}
	if req.Header.Get("x-amz-date") != "20261005T120000Z" {
		t.Errorf("incorrect x-amz-date: %s", req.Header.Get("x-amz-date"))
	}
}

func TestSigV4_GeneratePresignedDownloadURL(t *testing.T) {
	endpoint, _ := url.Parse("https://s3.us-east-1.amazonaws.com")
	fixedTime := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)

	presigned, err := GeneratePresignedDownloadURL(
		endpoint,
		"private-verifier-bucket",
		"processed/usr_1/job_2/results.csv",
		"us-east-1",
		"AKIAIOSFODNN7EXAMPLE",
		"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		"verified_leads.csv",
		15*time.Minute,
		fixedTime,
	)
	if err != nil {
		t.Fatalf("failed to generate presigned URL: %v", err)
	}

	parsed, err := url.Parse(presigned)
	if err != nil {
		t.Fatalf("invalid generated URL: %v", err)
	}

	q := parsed.Query()
	if q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" {
		t.Errorf("expected algorithm AWS4-HMAC-SHA256, got: %s", q.Get("X-Amz-Algorithm"))
	}
	if q.Get("X-Amz-Expires") != "900" {
		t.Errorf("expected 900 seconds expiration (15 min), got: %s", q.Get("X-Amz-Expires"))
	}
	if q.Get("X-Amz-Signature") == "" {
		t.Errorf("missing X-Amz-Signature")
	}
	if !strings.Contains(q.Get("response-content-disposition"), `attachment; filename="verified_leads.csv"`) {
		t.Errorf("expected attachment Content-Disposition with safe filename, got: %s", q.Get("response-content-disposition"))
	}
	if q.Get("response-content-type") != "text/csv; charset=utf-8" {
		t.Errorf("expected text/csv content type, got: %s", q.Get("response-content-type"))
	}

	// Virtual-hosted style bucket check
	if !strings.HasPrefix(parsed.Host, "private-verifier-bucket.s3.") {
		t.Errorf("expected virtual-hosted style host starting with bucket name, got: %s", parsed.Host)
	}
}
