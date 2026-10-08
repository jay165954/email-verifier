package netsec

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

var (
	ErrRestrictedIP   = errors.New("destination IP address is in a private, loopback, or cloud metadata range")
	ErrRestrictedHost = errors.New("target host resolves to a restricted or private IP address")
	ErrInvalidHost    = errors.New("invalid or empty host")
)

var restrictedCIDRs []*net.IPNet

func init() {
	cidrs := []string{
		"0.0.0.0/8",          // Current network
		"10.0.0.0/8",         // Private-use (RFC 1918)
		"100.64.0.0/10",      // Shared Address Space / CGNAT (RFC 6598)
		"127.0.0.0/8",        // Loopback (RFC 1122)
		"169.254.0.0/16",     // Link-Local / Cloud Metadata (RFC 3927)
		"172.16.0.0/12",      // Private-use (RFC 1918)
		"192.0.0.0/24",       // IETF Protocol Assignments
		"192.0.2.0/24",       // TEST-NET-1 (RFC 5737)
		"192.168.0.0/16",     // Private-use (RFC 1918)
		"198.18.0.0/15",      // Network benchmark tests
		"198.51.100.0/24",    // TEST-NET-2 (RFC 5737)
		"203.0.113.0/24",     // TEST-NET-3 (RFC 5737)
		"224.0.0.0/4",        // Multicast (RFC 5771)
		"240.0.0.0/4",        // Reserved for future use (RFC 1112)
		"255.255.255.255/32", // Limited Broadcast
		"::/128",             // Unspecified IPv6
		"::1/128",            // Loopback IPv6
		"fc00::/7",           // Unique Local IPv6 (RFC 4193)
		"fe80::/10",          // Link-Local IPv6 (RFC 4291)
		"ff00::/8",           // Multicast IPv6
	}

	for _, cidr := range cidrs {
		_, ipNet, err := net.ParseCIDR(cidr)
		if err == nil {
			restrictedCIDRs = append(restrictedCIDRs, ipNet)
		}
	}
}

// IsRestrictedIP tests whether an IP falls into private, loopback, link-local, or cloud metadata ranges
func IsRestrictedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}

	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}

	for _, block := range restrictedCIDRs {
		if block.Contains(ip) {
			return true
		}
	}

	return false
}

// ValidateTargetHost resolves the given host and ensures none of its resolved IPs are restricted
func ValidateTargetHost(ctx context.Context, host string) error {
	cleanHost := strings.TrimSpace(host)
	if cleanHost == "" {
		return ErrInvalidHost
	}

	// Remove port if present
	if strings.Contains(cleanHost, ":") {
		if h, _, err := net.SplitHostPort(cleanHost); err == nil {
			cleanHost = h
		}
	}

	// If host is already an IP literal
	if ip := net.ParseIP(cleanHost); ip != nil {
		if IsRestrictedIP(ip) {
			return fmt.Errorf("%w: %s", ErrRestrictedIP, ip.String())
		}
		return nil
	}

	// Block standard localhost aliases immediately
	lowerHost := strings.ToLower(cleanHost)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
		return fmt.Errorf("%w: %s", ErrRestrictedHost, cleanHost)
	}

	resolver := net.DefaultResolver
	ips, err := resolver.LookupIP(ctx, "ip", cleanHost)
	if err != nil {
		return err
	}

	if len(ips) == 0 {
		return fmt.Errorf("no IP addresses resolved for host: %s", cleanHost)
	}

	for _, ip := range ips {
		if IsRestrictedIP(ip) {
			return fmt.Errorf("%w: host %s resolved to restricted IP %s", ErrRestrictedHost, cleanHost, ip.String())
		}
	}

	return nil
}

// ValidateWebhookURLForSSRF checks that the URL scheme is valid and that its host does not resolve to an internal/private IP
func ValidateWebhookURLForSSRF(ctx context.Context, targetURL string) error {
	trimmed := strings.TrimSpace(targetURL)
	if trimmed == "" {
		return errors.New("webhook URL cannot be empty")
	}

	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return fmt.Errorf("invalid URL format: %w", err)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("invalid URL scheme %q, only http and https are allowed", scheme)
	}

	hostname := parsed.Hostname()
	if hostname == "" {
		return errors.New("webhook URL missing hostname")
	}

	return ValidateTargetHost(ctx, hostname)
}
