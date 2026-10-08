package verifier

import (
	"testing"
)

func TestIsRoleAccount(t *testing.T) {
	tests := []struct {
		localPart string
		isRole    bool
	}{
		{"admin", true},
		{"ADMIN", true},
		{"support", true},
		{"support+billing", true},
		{"billing", true},
		{"sales.team", true},
		{"customer-service", true},
		{"info", true},
		{"jobs", true},
		{"security", true},
		{"hello", true},
		{"postmaster", true},
		{"john.doe", false},
		{"alice.smith", false},
		{"sarah123", false},
		{"alexander", false},
		{"contactperson", false}, // "contact" prefix alone is checked; unless delimited
	}

	for _, tc := range tests {
		result := IsRoleAccount(tc.localPart)
		if result != tc.isRole {
			t.Errorf("IsRoleAccount(%q) = %v, expected %v", tc.localPart, result, tc.isRole)
		}
	}
}
