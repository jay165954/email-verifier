package verifier

import (
	"context"
	"errors"
	"net"
	"testing"
)

type mockDNSResolver struct {
	mxRecords map[string][]*net.MX
	ipRecords map[string][]net.IP
}

func (m *mockDNSResolver) LookupMX(ctx context.Context, domain string) ([]*net.MX, error) {
	if records, ok := m.mxRecords[domain]; ok {
		return records, nil
	}
	return nil, errors.New("no such host")
}

func (m *mockDNSResolver) LookupIP(ctx context.Context, host string) ([]net.IP, error) {
	if ips, ok := m.ipRecords[host]; ok {
		return ips, nil
	}
	return nil, errors.New("no such host")
}

func TestResolveMailExchangers(t *testing.T) {
	ctx := context.Background()

	mock := &mockDNSResolver{
		mxRecords: map[string][]*net.MX{
			"example.com": {
				{Host: "mail2.example.com.", Pref: 20},
				{Host: "mail1.example.com.", Pref: 10},
			},
			"no-mx.com": nil,
		},
		ipRecords: map[string][]net.IP{
			"no-mx.com": {
				net.ParseIP("192.0.2.1"),
			},
		},
	}

	t.Run("Standard MX resolution sorted by priority", func(t *testing.T) {
		records, err := ResolveMailExchangers(ctx, mock, "example.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(records) != 2 {
			t.Fatalf("expected 2 records, got %d", len(records))
		}

		if records[0].Host != "mail1.example.com" || records[0].Pref != 10 {
			t.Errorf("expected highest priority mail1.example.com (pref 10), got %+v", records[0])
		}
		if records[1].Host != "mail2.example.com" || records[1].Pref != 20 {
			t.Errorf("expected mail2.example.com (pref 20), got %+v", records[1])
		}
	})

	t.Run("RFC 5321 Implicit MX fallback", func(t *testing.T) {
		records, err := ResolveMailExchangers(ctx, mock, "no-mx.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(records) != 1 || records[0].Host != "no-mx.com" {
			t.Errorf("expected implicit MX fallback to domain host, got %+v", records)
		}
	})

	t.Run("Unresolvable domain returns ErrNoMXRecords", func(t *testing.T) {
		_, err := ResolveMailExchangers(ctx, mock, "nonexistent-domain.xyz")
		if err != ErrNoMXRecords {
			t.Errorf("expected ErrNoMXRecords, got %v", err)
		}
	})
}
