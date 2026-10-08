package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	ErrNoCredentials = errors.New("no AWS credentials found in credential provider chain")
)

// Credentials holds AWS authentication keys and optional temporary session tokens
type Credentials struct {
	AccessKeyID     string    `json:"AccessKeyId"`
	SecretAccessKey string    `json:"SecretAccessKey"`
	SessionToken    string    `json:"Token,omitempty"`
	Expiration      time.Time `json:"Expiration,omitempty"`
}

// Expired returns true if credentials are missing or expiring within 5 minutes
func (c *Credentials) Expired() bool {
	if c == nil || c.AccessKeyID == "" || c.SecretAccessKey == "" {
		return true
	}
	if c.Expiration.IsZero() {
		return false // Permanent static keys do not expire
	}
	return time.Now().UTC().Add(5 * time.Minute).After(c.Expiration)
}

// CredentialsProvider resolves AWS credentials from an authentication source
type CredentialsProvider interface {
	GetCredentials(ctx context.Context) (*Credentials, error)
}

// StaticCredentialsProvider provides fixed, in-memory AWS credentials
type StaticCredentialsProvider struct {
	creds *Credentials
}

func NewStaticCredentialsProvider(accessKeyID, secretAccessKey, sessionToken string) *StaticCredentialsProvider {
	if accessKeyID == "" || secretAccessKey == "" {
		return &StaticCredentialsProvider{creds: nil}
	}
	return &StaticCredentialsProvider{
		creds: &Credentials{
			AccessKeyID:     accessKeyID,
			SecretAccessKey: secretAccessKey,
			SessionToken:    sessionToken,
		},
	}
}

func (p *StaticCredentialsProvider) GetCredentials(ctx context.Context) (*Credentials, error) {
	if p.creds == nil || p.creds.AccessKeyID == "" || p.creds.SecretAccessKey == "" {
		return nil, ErrNoCredentials
	}
	return p.creds, nil
}

// EnvCredentialsProvider retrieves AWS credentials from standard environment variables
type EnvCredentialsProvider struct{}

func (p *EnvCredentialsProvider) GetCredentials(ctx context.Context) (*Credentials, error) {
	accessKey := os.Getenv("AWS_ACCESS_KEY_ID")
	if accessKey == "" {
		accessKey = os.Getenv("S3_ACCESS_KEY_ID")
	}

	secretKey := os.Getenv("AWS_SECRET_ACCESS_KEY")
	if secretKey == "" {
		secretKey = os.Getenv("S3_SECRET_ACCESS_KEY")
	}

	if accessKey == "" || secretKey == "" {
		return nil, ErrNoCredentials
	}

	sessionToken := os.Getenv("AWS_SESSION_TOKEN")
	if sessionToken == "" {
		sessionToken = os.Getenv("S3_SESSION_TOKEN")
	}

	return &Credentials{
		AccessKeyID:     accessKey,
		SecretAccessKey: secretKey,
		SessionToken:    sessionToken,
	}, nil
}

// EC2RoleCredentialsProvider retrieves temporary IAM role credentials from EC2 Instance Metadata Service (IMDS)
// Implements secure IMDSv2 token flow with IMDSv1 fallback for production EC2 instances
type EC2RoleCredentialsProvider struct {
	httpClient *http.Client
	baseURL    string
}

func NewEC2RoleCredentialsProvider(httpClient *http.Client, customEndpoint string) *EC2RoleCredentialsProvider {
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 2 * time.Second,
		}
	}
	endpoint := customEndpoint
	if endpoint == "" {
		endpoint = os.Getenv("AWS_EC2_METADATA_SERVICE_ENDPOINT")
	}
	if endpoint == "" {
		endpoint = "http://169.254.169.254"
	}
	endpoint = strings.TrimRight(endpoint, "/")

	return &EC2RoleCredentialsProvider{
		httpClient: httpClient,
		baseURL:    endpoint,
	}
}

func (p *EC2RoleCredentialsProvider) GetCredentials(ctx context.Context) (*Credentials, error) {
	// 1. Fetch IMDSv2 Token (with 6-hour TTL)
	tokenURL := p.baseURL + "/latest/api/token"
	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPut, tokenURL, nil)
	if err != nil {
		return nil, err
	}
	tokenReq.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")

	var imdsToken string
	tokenResp, err := p.httpClient.Do(tokenReq)
	if err == nil && tokenResp.StatusCode == http.StatusOK {
		tokenBytes, _ := io.ReadAll(tokenResp.Body)
		_ = tokenResp.Body.Close()
		imdsToken = strings.TrimSpace(string(tokenBytes))
	} else if tokenResp != nil {
		_ = tokenResp.Body.Close()
	}

	// 2. Discover attached IAM role name
	rolesURL := p.baseURL + "/latest/meta-data/iam/security-credentials/"
	roleReq, err := http.NewRequestWithContext(ctx, http.MethodGet, rolesURL, nil)
	if err != nil {
		return nil, err
	}
	if imdsToken != "" {
		roleReq.Header.Set("X-aws-ec2-metadata-token", imdsToken)
	}

	roleResp, err := p.httpClient.Do(roleReq)
	if err != nil {
		return nil, fmt.Errorf("%w: ec2 imds unreachable: %v", ErrNoCredentials, err)
	}
	defer roleResp.Body.Close()

	if roleResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: ec2 metadata returned status %d", ErrNoCredentials, roleResp.StatusCode)
	}

	roleListBytes, err := io.ReadAll(roleResp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed reading ec2 role list: %w", err)
	}

	roles := strings.Fields(string(roleListBytes))
	if len(roles) == 0 {
		return nil, fmt.Errorf("%w: no ec2 iam role attached", ErrNoCredentials)
	}
	roleName := roles[0]

	// 3. Fetch temporary security credentials for the role
	credsURL := fmt.Sprintf("%s/latest/meta-data/iam/security-credentials/%s", p.baseURL, roleName)
	credsReq, err := http.NewRequestWithContext(ctx, http.MethodGet, credsURL, nil)
	if err != nil {
		return nil, err
	}
	if imdsToken != "" {
		credsReq.Header.Set("X-aws-ec2-metadata-token", imdsToken)
	}

	credsResp, err := p.httpClient.Do(credsReq)
	if err != nil {
		return nil, fmt.Errorf("failed fetching ec2 role credentials: %w", err)
	}
	defer credsResp.Body.Close()

	if credsResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ec2 credentials request returned status %d", credsResp.StatusCode)
	}

	var parsed struct {
		Code            string    `json:"Code"`
		AccessKeyId     string    `json:"AccessKeyId"`
		SecretAccessKey string    `json:"SecretAccessKey"`
		Token           string    `json:"Token"`
		Expiration      time.Time `json:"Expiration"`
	}

	if err := json.NewDecoder(credsResp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("failed decoding ec2 credentials response: %w", err)
	}

	if parsed.AccessKeyId == "" || parsed.SecretAccessKey == "" {
		return nil, fmt.Errorf("%w: empty credentials returned from ec2 imds", ErrNoCredentials)
	}

	return &Credentials{
		AccessKeyID:     parsed.AccessKeyId,
		SecretAccessKey: parsed.SecretAccessKey,
		SessionToken:    parsed.Token,
		Expiration:      parsed.Expiration,
	}, nil
}

// CachedCredentialsProvider caches credentials in memory and automatically refreshes when expiring
type CachedCredentialsProvider struct {
	underlying CredentialsProvider
	mu         sync.RWMutex
	cached     *Credentials
}

func NewCachedCredentialsProvider(underlying CredentialsProvider) *CachedCredentialsProvider {
	return &CachedCredentialsProvider{
		underlying: underlying,
	}
}

func (c *CachedCredentialsProvider) GetCredentials(ctx context.Context) (*Credentials, error) {
	c.mu.RLock()
	if c.cached != nil && !c.cached.Expired() {
		defer c.mu.RUnlock()
		return c.cached, nil
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double check lock
	if c.cached != nil && !c.cached.Expired() {
		return c.cached, nil
	}

	creds, err := c.underlying.GetCredentials(ctx)
	if err != nil {
		return nil, err
	}

	c.cached = creds
	return creds, nil
}

// ChainCredentialsProvider evaluates multiple credential providers in order
type ChainCredentialsProvider struct {
	providers []CredentialsProvider
}

func NewChainCredentialsProvider(providers ...CredentialsProvider) *ChainCredentialsProvider {
	return &ChainCredentialsProvider{
		providers: providers,
	}
}

func (c *ChainCredentialsProvider) GetCredentials(ctx context.Context) (*Credentials, error) {
	for _, provider := range c.providers {
		if provider == nil {
			continue
		}
		creds, err := provider.GetCredentials(ctx)
		if err == nil && creds != nil && creds.AccessKeyID != "" && creds.SecretAccessKey != "" {
			return creds, nil
		}
	}
	return nil, ErrNoCredentials
}

// NewDefaultCredentialsProvider creates the AWS SDK standard credential provider chain:
// 1. Explicit S3Config values (if provided)
// 2. Environment variables (AWS_ACCESS_KEY_ID / S3_ACCESS_KEY_ID)
// 3. EC2 Instance Metadata Service (IMDSv2 / IMDSv1 for IAM role EmailVerifierEC2Role)
func NewDefaultCredentialsProvider(cfg S3Config) CredentialsProvider {
	chain := NewChainCredentialsProvider(
		NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, cfg.SessionToken),
		&EnvCredentialsProvider{},
		NewEC2RoleCredentialsProvider(nil, ""),
	)
	return NewCachedCredentialsProvider(chain)
}
