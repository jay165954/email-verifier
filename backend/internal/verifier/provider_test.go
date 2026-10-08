package verifier

import (
	"testing"
)

func TestDetectProvider(t *testing.T) {
	tests := []struct {
		mxHosts          []string
		expectedProvider string
	}{
		{[]string{"aspmx.l.google.com", "alt1.aspmx.l.google.com"}, ProviderGoogle},
		{[]string{"company-com.mail.protection.outlook.com"}, ProviderMicrosoft},
		{[]string{"mta5.am0.yahoodns.net"}, ProviderYahoo},
		{[]string{"mx1.mail.icloud.com"}, ProviderApple},
		{[]string{"mail.protonmail.ch"}, ProviderProton},
		{[]string{"mx.zoho.com"}, ProviderZoho},
		{[]string{"in1-smtp.messagingengine.com"}, ProviderFastmail},
		{[]string{"inbound-smtp.us-east-1.amazonaws.com", "feedback-smtp.us-east-1.amazonses.com"}, ProviderAmazonSES},
		{[]string{"us-smtp-inbound-1.mimecast.com"}, ProviderMimecast},
		{[]string{"mxa-001a.pphosted.com"}, ProviderProofpoint},
		{[]string{"isaac.mx.cloudflare.net"}, ProviderCloudflare},
		{[]string{"mail.private-server.org"}, ProviderCustom},
		{[]string{}, "None"},
	}

	for _, tc := range tests {
		provider := DetectProvider(tc.mxHosts)
		if provider != tc.expectedProvider {
			t.Errorf("DetectProvider(%v) = %q, expected %q", tc.mxHosts, provider, tc.expectedProvider)
		}
	}
}
