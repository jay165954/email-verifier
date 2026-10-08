package verifier

import (
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	tests := []struct {
		input       string
		expectedNorm string
		expectedLoc  string
		expectedDom  string
		expectErr    bool
	}{
		{
			input:        "  User.Name@Example.COM  ",
			expectedNorm: "user.name@example.com",
			expectedLoc:  "user.name",
			expectedDom:  "example.com",
			expectErr:    false,
		},
		{
			input:        "SUPPORT@SUB.DOMAIN.ORG.",
			expectedNorm: "support@sub.domain.org",
			expectedLoc:  "support",
			expectedDom:  "sub.domain.org",
			expectErr:    false,
		},
		{
			input:        "",
			expectErr:    true,
		},
		{
			input:        "invalid-email",
			expectErr:    true,
		},
		{
			input:        "user@extra@domain.com",
			expectErr:    true,
		},
		{
			input:        "@domain.com",
			expectErr:    true,
		},
		{
			input:        "user@",
			expectErr:    true,
		},
	}

	for _, tc := range tests {
		norm, loc, dom, err := NormalizeEmail(tc.input)
		if tc.expectErr {
			if err == nil {
				t.Errorf("NormalizeEmail(%q) expected error, got nil", tc.input)
			}
			continue
		}

		if err != nil {
			t.Errorf("NormalizeEmail(%q) unexpected error: %v", tc.input, err)
			continue
		}

		if norm != tc.expectedNorm {
			t.Errorf("NormalizeEmail(%q) normalized = %q, expected %q", tc.input, norm, tc.expectedNorm)
		}
		if loc != tc.expectedLoc {
			t.Errorf("NormalizeEmail(%q) local = %q, expected %q", tc.input, loc, tc.expectedLoc)
		}
		if dom != tc.expectedDom {
			t.Errorf("NormalizeEmail(%q) domain = %q, expected %q", tc.input, dom, tc.expectedDom)
		}
	}
}
