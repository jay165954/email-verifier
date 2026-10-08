export interface VerificationResultMock {
  id: string;
  email: string;
  domain: string;
  status: "deliverable" | "undeliverable" | "risky" | "unknown";
  score: number;
  reason: string;
  is_deliverable: boolean;
  is_risky: boolean;
  is_disposable: boolean;
  is_role: boolean;
  is_catch_all: boolean;
  provider: string;
  verified_at: string;
  verification_duration: number; // in ms
}

export interface DomainIntelligenceMock {
  domain: string;
  provider: string;
  primary_mx: string;
  health_score: number;
  has_spf: boolean;
  has_dmarc: boolean;
  is_catch_all: boolean;
  is_disposable: boolean;
  total_verified: number;
  last_verified: string;
}

export interface WebhookMock {
  id: string;
  url: string;
  events: string[];
  is_active: boolean;
  created_at: string;
  success_rate: number;
  last_delivery_status: number;
}

export interface ApiKeyMock {
  id: string;
  name: string;
  key_prefix: string;
  scopes: string[];
  created_at: string;
  last_used_at: string;
  rate_limit_rpm: number;
  is_revoked: boolean;
}

export interface CreditTransactionMock {
  id: string;
  type: string;
  amount: number;
  balance_after: number;
  description: string;
  created_at: string;
}

export const MOCK_METRICS = {
  total_verifications: 142850,
  deliverable: 118500,
  undeliverable: 14200,
  risky: 7850,
  unknown: 2300,
  credits_remaining: 8450,
  credits_total: 25000,
  deliverability_rate: 82.95,
  bounce_prevention_rate: 98.4,
};

export const MOCK_RECENT_VERIFICATIONS: VerificationResultMock[] = [
  {
    id: "rec_101",
    email: "sarah.connor@acmeenterprise.com",
    domain: "acmeenterprise.com",
    status: "deliverable",
    score: 98,
    reason: "Mailbox accepted recipient explicitly via port 25 SMTP handshake.",
    is_deliverable: true,
    is_risky: false,
    is_disposable: false,
    is_role: false,
    is_catch_all: false,
    provider: "Google Workspace",
    verified_at: "Just now",
    verification_duration: 342,
  },
  {
    id: "rec_102",
    email: "fake.account99@mailinator.com",
    domain: "mailinator.com",
    status: "undeliverable",
    score: 0,
    reason: "Domain is identified on the 50,000+ burner and temporary disposable blocklist.",
    is_deliverable: false,
    is_risky: false,
    is_disposable: true,
    is_role: false,
    is_catch_all: false,
    provider: "Mailinator Temporary Mail",
    verified_at: "2 mins ago",
    verification_duration: 85,
  },
  {
    id: "rec_103",
    email: "info@solardistributions.co.uk",
    domain: "solardistributions.co.uk",
    status: "risky",
    score: 55,
    reason: "Role-based departmental inbox (info@) and domain is configured as catch-all.",
    is_deliverable: true,
    is_risky: true,
    is_disposable: false,
    is_role: true,
    is_catch_all: true,
    provider: "Microsoft 365",
    verified_at: "5 mins ago",
    verification_duration: 512,
  },
  {
    id: "rec_104",
    email: "c.miller@securegov.state.tx.us",
    domain: "securegov.state.tx.us",
    status: "unknown",
    score: 40,
    reason: "Destination mail gateway enforces strict port 25 firewall challenge (anti-spam probe).",
    is_deliverable: false,
    is_risky: false,
    is_disposable: false,
    is_role: false,
    is_catch_all: false,
    provider: "Cisco IronPort",
    verified_at: "12 mins ago",
    verification_duration: 5000,
  },
  {
    id: "rec_105",
    email: "david.beckham@gmail.com",
    domain: "gmail.com",
    status: "deliverable",
    score: 95,
    reason: "Mailbox exists and recipient confirmed through Google MX cluster.",
    is_deliverable: true,
    is_risky: false,
    is_disposable: false,
    is_role: false,
    is_catch_all: false,
    provider: "Google Consumer Webmail",
    verified_at: "18 mins ago",
    verification_duration: 290,
  },
  {
    id: "rec_106",
    email: "support@hyperion-systems.de",
    domain: "hyperion-systems.de",
    status: "risky",
    score: 60,
    reason: "Role-based account with high shared inbox spam probability.",
    is_deliverable: true,
    is_risky: true,
    is_disposable: false,
    is_role: true,
    is_catch_all: false,
    provider: "ProtonMail Business",
    verified_at: "24 mins ago",
    verification_duration: 410,
  },
  {
    id: "rec_107",
    email: "nonexistent.user.test@yahoo.com",
    domain: "yahoo.com",
    status: "undeliverable",
    score: 10,
    reason: "SMTP 550 5.1.1: Requested action not taken: mailbox unavailable.",
    is_deliverable: false,
    is_risky: false,
    is_disposable: false,
    is_role: false,
    is_catch_all: false,
    provider: "Yahoo Mail",
    verified_at: "35 mins ago",
    verification_duration: 380,
  },
];

export const MOCK_DOMAINS: DomainIntelligenceMock[] = [
  {
    domain: "stripe.com",
    provider: "Google Workspace",
    primary_mx: "aspmx.l.google.com",
    health_score: 99,
    has_spf: true,
    has_dmarc: true,
    is_catch_all: false,
    is_disposable: false,
    total_verified: 4820,
    last_verified: "Today, 14:22",
  },
  {
    domain: "microsoft.com",
    provider: "Microsoft 365 Exchange",
    primary_mx: "microsoft-com.mail.protection.outlook.com",
    health_score: 98,
    has_spf: true,
    has_dmarc: true,
    is_catch_all: false,
    is_disposable: false,
    total_verified: 12400,
    last_verified: "Today, 11:05",
  },
  {
    domain: "guerrillamail.com",
    provider: "Burner Mail Service",
    primary_mx: "mail.guerrillamail.com",
    health_score: 0,
    has_spf: false,
    has_dmarc: false,
    is_catch_all: true,
    is_disposable: true,
    total_verified: 1450,
    last_verified: "Yesterday",
  },
  {
    domain: "acme-logistics.io",
    provider: "Amazon SES",
    primary_mx: "feedback-smtp.us-east-1.amazonses.com",
    health_score: 84,
    has_spf: true,
    has_dmarc: false,
    is_catch_all: true,
    is_disposable: false,
    total_verified: 890,
    last_verified: "2 days ago",
  },
  {
    domain: "techcorp-cloud.de",
    provider: "Postfix MTA",
    primary_mx: "mail.techcorp-cloud.de",
    health_score: 72,
    has_spf: true,
    has_dmarc: true,
    is_catch_all: false,
    is_disposable: false,
    total_verified: 310,
    last_verified: "3 days ago",
  },
];

export const MOCK_API_KEYS: ApiKeyMock[] = [
  {
    id: "key_prod_01",
    name: "Production Backend Service",
    key_prefix: "vfy_live_9a8b",
    scopes: ["verify:single", "verify:bulk", "domains:read"],
    created_at: "2026-09-15",
    last_used_at: "3 mins ago",
    rate_limit_rpm: 300,
    is_revoked: false,
  },
  {
    id: "key_staging_02",
    name: "Staging Pipeline & CI",
    key_prefix: "vfy_live_4f1c",
    scopes: ["verify:single"],
    created_at: "2026-09-28",
    last_used_at: "Yesterday",
    rate_limit_rpm: 60,
    is_revoked: false,
  },
  {
    id: "key_legacy_03",
    name: "Deprecated Zapier Webhook",
    key_prefix: "vfy_live_88d2",
    scopes: ["verify:single"],
    created_at: "2026-08-01",
    last_used_at: "2026-08-15",
    rate_limit_rpm: 60,
    is_revoked: true,
  },
];

export const MOCK_WEBHOOKS: WebhookMock[] = [
  {
    id: "whk_01",
    url: "https://api.acme.com/v1/email-verifier/notifications",
    events: ["job.completed", "job.failed"],
    is_active: true,
    created_at: "2026-09-18",
    success_rate: 99.8,
    last_delivery_status: 200,
  },
  {
    id: "whk_02",
    url: "https://hooks.slack.com/services/T00/B00/XXXXX",
    events: ["job.completed"],
    is_active: true,
    created_at: "2026-09-25",
    success_rate: 100.0,
    last_delivery_status: 200,
  },
];

export const MOCK_CREDIT_TRANSACTIONS: CreditTransactionMock[] = [
  {
    id: "tx_01",
    type: "signup_grant",
    amount: 100,
    balance_after: 100,
    description: "Welcome bonus starter credits",
    created_at: "2026-09-10",
  },
  {
    id: "tx_02",
    type: "purchase",
    amount: 10000,
    balance_after: 10100,
    description: "Credit Pack: Growth (10,000 credits)",
    created_at: "2026-09-15",
  },
  {
    id: "tx_03",
    type: "bulk_verification_charge",
    amount: -1650,
    balance_after: 8450,
    description: "Bulk Job: 'Q3_Outreach_Leads.csv' (1,650 verified)",
    created_at: "Yesterday",
  },
];
