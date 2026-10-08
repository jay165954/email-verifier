package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	sigV4Algorithm = "AWS4-HMAC-SHA256"
	sigV4Service   = "s3"
	sigV4Request   = "aws4_request"
)

func hmacSHA256(key []byte, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func sha256Hex(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// DeriveSigningKey computes the 4-tier HMAC-SHA256 signing key specified by AWS SigV4
func DeriveSigningKey(secretKey, dateStr, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secretKey), []byte(dateStr))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	return hmacSHA256(kService, []byte(sigV4Request))
}

// SignS3Request signs an HTTP request with AWS SigV4 Authorization header
func SignS3Request(
	req *http.Request,
	region, accessKeyID, secretAccessKey string,
	payloadHash string,
	signTime time.Time,
) {
	if payloadHash == "" {
		payloadHash = "UNSIGNED-PAYLOAD"
	}

	dateStr := signTime.UTC().Format("20060102")
	timeStr := signTime.UTC().Format("20060102T150405Z")

	req.Header.Set("x-amz-date", timeStr)
	req.Header.Set("x-amz-content-sha256", payloadHash)

	// Canonical headers must include host, x-amz-date, and x-amz-content-sha256
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}

	headersToSign := map[string]string{
		"host":                 host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           timeStr,
	}

	// Copy other x-amz- headers
	for k, v := range req.Header {
		lower := strings.ToLower(k)
		if strings.HasPrefix(lower, "x-amz-") {
			headersToSign[lower] = strings.TrimSpace(v[0])
		}
	}

	var headerKeys []string
	for k := range headersToSign {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)

	var canonicalHeaders strings.Builder
	for _, k := range headerKeys {
		canonicalHeaders.WriteString(fmt.Sprintf("%s:%s\n", k, headersToSign[k]))
	}
	signedHeaders := strings.Join(headerKeys, ";")

	// Canonical Query String
	canonicalQuery := buildCanonicalQuery(req.URL.Query())

	// Canonical URI
	canonicalURI := req.URL.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}

	canonicalRequest := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s",
		req.Method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	)

	credentialScope := fmt.Sprintf("%s/%s/%s/%s", dateStr, region, sigV4Service, sigV4Request)
	stringToSign := fmt.Sprintf("%s\n%s\n%s\n%s",
		sigV4Algorithm,
		timeStr,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	)

	signingKey := DeriveSigningKey(secretAccessKey, dateStr, region, sigV4Service)
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	authHeader := fmt.Sprintf("%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		sigV4Algorithm,
		accessKeyID,
		credentialScope,
		signedHeaders,
		signature,
	)
	req.Header.Set("Authorization", authHeader)
}

// GeneratePresignedDownloadURL generates an AWS SigV4 authenticated temporary GET download URL
// It enforces Content-Disposition to attachment so browsers safely prompt for file download
func GeneratePresignedDownloadURL(
	endpointURL *url.URL,
	bucket, key string,
	region, accessKeyID, secretAccessKey string,
	downloadFilename string,
	ttl time.Duration,
	now time.Time,
) (string, error) {
	return GeneratePresignedDownloadURLWithToken(
		endpointURL,
		bucket,
		key,
		region,
		accessKeyID,
		secretAccessKey,
		"",
		downloadFilename,
		ttl,
		now,
	)
}

// GeneratePresignedDownloadURLWithToken generates an AWS SigV4 authenticated temporary GET download URL
// including X-Amz-Security-Token when using temporary IAM role or STS credentials
func GeneratePresignedDownloadURLWithToken(
	endpointURL *url.URL,
	bucket, key string,
	region, accessKeyID, secretAccessKey, sessionToken string,
	downloadFilename string,
	ttl time.Duration,
	now time.Time,
) (string, error) {
	if ttl <= 0 {
		ttl = DefaultPresignedTTL
	}
	if ttl > MaxPresignedTTL {
		ttl = MaxPresignedTTL
	}

	dateStr := now.UTC().Format("20060102")
	timeStr := now.UTC().Format("20060102T150405Z")
	credentialScope := fmt.Sprintf("%s/%s/%s/%s", dateStr, region, sigV4Service, sigV4Request)

	// Determine host and path
	u := *endpointURL
	var canonicalURI string

	if strings.Contains(u.Host, "amazonaws.com") && !strings.HasPrefix(u.Host, bucket+".") {
		// Virtual-hosted style for standard AWS S3
		u.Host = fmt.Sprintf("%s.%s", bucket, u.Host)
		canonicalURI = "/" + strings.TrimPrefix(key, "/")
	} else if u.Host != "" && !strings.Contains(u.Host, bucket) {
		// Path style (e.g. MinIO or LocalStack)
		canonicalURI = fmt.Sprintf("/%s/%s", bucket, strings.TrimPrefix(key, "/"))
	} else {
		canonicalURI = "/" + strings.TrimPrefix(key, "/")
	}
	u.Path = canonicalURI

	// Build presigned query params
	queryParams := make(url.Values)
	queryParams.Set("X-Amz-Algorithm", sigV4Algorithm)
	queryParams.Set("X-Amz-Credential", fmt.Sprintf("%s/%s", accessKeyID, credentialScope))
	queryParams.Set("X-Amz-Date", timeStr)
	queryParams.Set("X-Amz-Expires", fmt.Sprintf("%d", int(ttl.Seconds())))
	queryParams.Set("X-Amz-SignedHeaders", "host")
	if sessionToken != "" {
		queryParams.Set("X-Amz-Security-Token", sessionToken)
	}

	// Safe attachment content disposition
	safeName := SanitizeFilename(downloadFilename)
	queryParams.Set("response-content-disposition", fmt.Sprintf("attachment; filename=%q", safeName))
	queryParams.Set("response-content-type", "text/csv; charset=utf-8")

	canonicalQuery := buildCanonicalQuery(queryParams)

	canonicalHeaders := fmt.Sprintf("host:%s\n", u.Host)
	signedHeaders := "host"
	payloadHash := "UNSIGNED-PAYLOAD"

	canonicalRequest := fmt.Sprintf("GET\n%s\n%s\n%s\n%s\n%s",
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	)

	stringToSign := fmt.Sprintf("%s\n%s\n%s\n%s",
		sigV4Algorithm,
		timeStr,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	)

	signingKey := DeriveSigningKey(secretAccessKey, dateStr, region, sigV4Service)
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	queryParams.Set("X-Amz-Signature", signature)
	u.RawQuery = queryParams.Encode()

	return u.String(), nil
}

func buildCanonicalQuery(values url.Values) string {
	if len(values) == 0 {
		return ""
	}

	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		escapedKey := url.QueryEscape(k)
		vals := values[k]
		sort.Strings(vals)
		for _, v := range vals {
			escapedVal := url.QueryEscape(v)
			// S3 requires space to be %20 instead of +
			escapedVal = strings.ReplaceAll(escapedVal, "+", "%20")
			escapedKey = strings.ReplaceAll(escapedKey, "+", "%20")
			parts = append(parts, fmt.Sprintf("%s=%s", escapedKey, escapedVal))
		}
	}
	return strings.Join(parts, "&")
}
