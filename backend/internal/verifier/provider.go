package verifier

import (
	"strings"
)

// Provider identifies the underlying email hosting infrastructure
const (
	ProviderGoogle    = "Google Workspace"
	ProviderMicrosoft = "Microsoft 365"
	ProviderYahoo     = "Yahoo Mail"
	ProviderApple     = "Apple iCloud"
	ProviderProton    = "Proton Mail"
	ProviderZoho      = "Zoho Mail"
	ProviderFastmail  = "Fastmail"
	ProviderAmazonSES = "Amazon SES"
	ProviderMimecast  = "Mimecast"
	ProviderProofpoint= "Proofpoint"
	ProviderCloudflare= "Cloudflare"
	ProviderCustom    = "Custom / Private"
)

// DetectProvider maps MX record hostnames to recognized major email providers
func DetectProvider(mxHosts []string) string {
	if len(mxHosts) == 0 {
		return "None"
	}

	for _, host := range mxHosts {
		h := strings.ToLower(host)
		switch {
		case strings.Contains(h, "google.com") || strings.Contains(h, "googlemail.com") || strings.Contains(h, "aspmx"):
			return ProviderGoogle
		case strings.Contains(h, "outlook.com") || strings.Contains(h, "microsoft.com") || strings.Contains(h, "hotmail.com"):
			return ProviderMicrosoft
		case strings.Contains(h, "yahoodns.net") || strings.Contains(h, "yahoo.com"):
			return ProviderYahoo
		case strings.Contains(h, "icloud.com") || strings.Contains(h, "apple.com"):
			return ProviderApple
		case strings.Contains(h, "protonmail.ch") || strings.Contains(h, "proton.me"):
			return ProviderProton
		case strings.Contains(h, "zoho.com") || strings.Contains(h, "zoho.eu"):
			return ProviderZoho
		case strings.Contains(h, "messagingengine.com"):
			return ProviderFastmail
		case strings.Contains(h, "amazonses.com"):
			return ProviderAmazonSES
		case strings.Contains(h, "mimecast.com"):
			return ProviderMimecast
		case strings.Contains(h, "pphosted.com") || strings.Contains(h, "proofpoint.com"):
			return ProviderProofpoint
		case strings.Contains(h, "cloudflare.net"):
			return ProviderCloudflare
		}
	}

	return ProviderCustom
}
