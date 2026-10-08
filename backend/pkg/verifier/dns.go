package verifier

import (
	"context"
	"errors"
	"net"
	"sort"
	"strings"
	"time"
)

var (
	ErrNoMXRecords = errors.New("no MX records found for domain")
	ErrDomainNX    = errors.New("domain does not resolve in DNS")
)

// MXRecord represents a mail exchange host with preference priority
type MXRecord struct {
	Host string
	Pref uint16
}

// DNSResolver interface enables mockability for deterministic testing
type DNSResolver interface {
	LookupMX(ctx context.Context, domain string) ([]*net.MX, error)
	LookupIP(ctx context.Context, host string) ([]net.IP, error)
}

// SystemDNSResolver utilizes the standard Go net.Resolver
type SystemDNSResolver struct {
	resolver *net.Resolver
	timeout  time.Duration
}

// NewSystemDNSResolver initializes a standard system DNS resolver
func NewSystemDNSResolver(timeout time.Duration) *SystemDNSResolver {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &SystemDNSResolver{
		resolver: net.DefaultResolver,
		timeout:  timeout,
	}
}

// LookupMX queries DNS for Mail Exchanger records
func (r *SystemDNSResolver) LookupMX(ctx context.Context, domain string) ([]*net.MX, error) {
	ctxTimeout, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	return r.resolver.LookupMX(ctxTimeout, domain)
}

// LookupIP queries DNS for A/AAAA IP records
func (r *SystemDNSResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	ctxTimeout, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	return r.resolver.LookupIP(ctxTimeout, "ip", host)
}

// ResolveMailExchangers queries DNS for MX records and sorts them by priority
func ResolveMailExchangers(ctx context.Context, resolver DNSResolver, domain string) ([]MXRecord, error) {
	mxList, err := resolver.LookupMX(ctx, domain)
	if err == nil && len(mxList) > 0 {
		// Sort by preference (lower number = higher priority)
		sort.Slice(mxList, func(i, j int) bool {
			return mxList[i].Pref < mxList[j].Pref
		})

		var records []MXRecord
		for _, mx := range mxList {
			host := strings.TrimSuffix(mx.Host, ".")
			if host != "" {
				records = append(records, MXRecord{
					Host: host,
					Pref: mx.Pref,
				})
			}
		}
		if len(records) > 0 {
			return records, nil
		}
	}

	// RFC 5321 Fallback: If no MX record exists, check if domain has an A record (implicit MX)
	ips, ipErr := resolver.LookupIP(ctx, domain)
	if ipErr == nil && len(ips) > 0 {
		return []MXRecord{
			{
				Host: domain,
				Pref: 0,
			},
		}, nil
	}

	return nil, ErrNoMXRecords
}
