package storage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestStaticCredentialsProvider(t *testing.T) {
	p := NewStaticCredentialsProvider("AKIA123", "secret456", "session789")
	creds, err := p.GetCredentials(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if creds.AccessKeyID != "AKIA123" || creds.SecretAccessKey != "secret456" || creds.SessionToken != "session789" {
		t.Errorf("unexpected credentials: %+v", creds)
	}
	if creds.Expired() {
		t.Errorf("static credentials should never expire")
	}

	pEmpty := NewStaticCredentialsProvider("", "", "")
	_, errEmpty := pEmpty.GetCredentials(context.Background())
	if errEmpty != ErrNoCredentials {
		t.Errorf("expected ErrNoCredentials for empty static keys, got %v", errEmpty)
	}
}

func TestEnvCredentialsProvider(t *testing.T) {
	// Clear any existing env
	oldAccess := os.Getenv("AWS_ACCESS_KEY_ID")
	oldSecret := os.Getenv("AWS_SECRET_ACCESS_KEY")
	oldToken := os.Getenv("AWS_SESSION_TOKEN")
	defer func() {
		os.Setenv("AWS_ACCESS_KEY_ID", oldAccess)
		os.Setenv("AWS_SECRET_ACCESS_KEY", oldSecret)
		os.Setenv("AWS_SESSION_TOKEN", oldToken)
	}()

	os.Unsetenv("AWS_ACCESS_KEY_ID")
	os.Unsetenv("AWS_SECRET_ACCESS_KEY")
	os.Unsetenv("AWS_SESSION_TOKEN")
	os.Unsetenv("S3_ACCESS_KEY_ID")
	os.Unsetenv("S3_SECRET_ACCESS_KEY")
	os.Unsetenv("S3_SESSION_TOKEN")

	envProvider := &EnvCredentialsProvider{}
	_, err := envProvider.GetCredentials(context.Background())
	if err != ErrNoCredentials {
		t.Errorf("expected ErrNoCredentials when env vars empty, got %v", err)
	}

	os.Setenv("AWS_ACCESS_KEY_ID", "ENVKEY123")
	os.Setenv("AWS_SECRET_ACCESS_KEY", "ENVSECRET456")
	os.Setenv("AWS_SESSION_TOKEN", "ENVTOKEN789")

	creds, err := envProvider.GetCredentials(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if creds.AccessKeyID != "ENVKEY123" || creds.SecretAccessKey != "ENVSECRET456" || creds.SessionToken != "ENVTOKEN789" {
		t.Errorf("credentials mismatch: %+v", creds)
	}
}

func TestEC2RoleCredentialsProvider_IMDSv2(t *testing.T) {
	expectedToken := "imds-v2-test-token"
	expectedRole := "EmailVerifierEC2Role"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/api/token":
			if r.Method != http.MethodPut {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if r.Header.Get("X-aws-ec2-metadata-token-ttl-seconds") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(expectedToken))

		case "/latest/meta-data/iam/security-credentials/":
			if r.Header.Get("X-aws-ec2-metadata-token") != expectedToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(expectedRole + "\n"))

		case "/latest/meta-data/iam/security-credentials/" + expectedRole:
			if r.Header.Get("X-aws-ec2-metadata-token") != expectedToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Code":            "Success",
				"AccessKeyId":     "ASIA_ROLE_KEY",
				"SecretAccessKey": "ROLE_SECRET_KEY",
				"Token":           "ROLE_SECURITY_TOKEN",
				"Expiration":      time.Now().UTC().Add(6 * time.Hour).Format(time.RFC3339),
			})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	provider := NewEC2RoleCredentialsProvider(server.Client(), server.URL)
	creds, err := provider.GetCredentials(context.Background())
	if err != nil {
		t.Fatalf("failed fetching ec2 credentials: %v", err)
	}

	if creds.AccessKeyID != "ASIA_ROLE_KEY" {
		t.Errorf("expected ASIA_ROLE_KEY, got %s", creds.AccessKeyID)
	}
	if creds.SecretAccessKey != "ROLE_SECRET_KEY" {
		t.Errorf("expected ROLE_SECRET_KEY, got %s", creds.SecretAccessKey)
	}
	if creds.SessionToken != "ROLE_SECURITY_TOKEN" {
		t.Errorf("expected ROLE_SECURITY_TOKEN, got %s", creds.SessionToken)
	}
	if creds.Expired() {
		t.Errorf("credentials should not be expired")
	}
}

func TestCachedCredentialsProvider(t *testing.T) {
	callCount := 0
	mockProvider := &mockCredentialsProvider{
		fetchFunc: func() (*Credentials, error) {
			callCount++
			return &Credentials{
				AccessKeyID:     "CACHED_KEY",
				SecretAccessKey: "CACHED_SECRET",
				Expiration:      time.Now().UTC().Add(10 * time.Minute),
			}, nil
		},
	}

	cached := NewCachedCredentialsProvider(mockProvider)

	// First call -> calls underlying
	c1, err := cached.GetCredentials(context.Background())
	if err != nil || c1.AccessKeyID != "CACHED_KEY" {
		t.Fatalf("first call failed: %v", err)
	}

	// Second call -> should hit cache, not call underlying
	c2, err := cached.GetCredentials(context.Background())
	if err != nil || c2.AccessKeyID != "CACHED_KEY" {
		t.Fatalf("second call failed: %v", err)
	}

	if callCount != 1 {
		t.Errorf("expected callCount 1 due to cache, got %d", callCount)
	}
}

type mockCredentialsProvider struct {
	fetchFunc func() (*Credentials, error)
}

func (m *mockCredentialsProvider) GetCredentials(ctx context.Context) (*Credentials, error) {
	return m.fetchFunc()
}
