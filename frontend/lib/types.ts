export type VerificationStatus = "deliverable" | "undeliverable" | "risky" | "unknown";
export type RiskLevel = "low" | "medium" | "high" | "unknown";
export type FreshnessState = "fresh" | "aging" | "stale";
export type BulkJobStatus = "queued" | "processing" | "completed" | "failed" | "cancelled";

export interface VerificationCheck {
  name: string;
  passed?: boolean;
  status: "pass" | "fail" | "warn" | "warning" | "passed" | "failed" | "skipped";
  description?: string;
  details?: string;
  duration_ms: number;
}

export interface SingleVerificationResult {
  id?: string;
  user_id?: string;
  email: string;
  status: VerificationStatus;
  score: number;
  risk_level: RiskLevel;
  risk_score?: number;
  reason: string;
  reason_codes?: string[];
  checks: VerificationCheck[];
  domain: string;
  provider: string;
  is_deliverable: boolean;
  is_risky: boolean;
  is_disposable: boolean;
  is_role: boolean;
  is_catch_all: boolean;
  verified_at: string;
  verification_duration: number; // in seconds

  // Freshness telemetry and staleness warning
  freshness?: FreshnessState;
  freshness_age_days?: number;
  freshness_label?: string;
  staleness_warning?: string;
  accuracy_notice?: string;
  is_cached?: boolean;
  credits_deducted?: number;
  needs_reverification?: boolean;

  // Historical verification and domain change detection
  change_detection?: VerificationChangeReport;
}

export interface VerificationChangeRecord {
  type: "status_changed" | "domain_mx_changed" | "spf_changed" | "dmarc_changed" | "provider_changed";
  field_name: string;
  previous_value: string;
  current_value: string;
  explanation_previous: string;   // e.g. "Previous verification: Deliverable"
  explanation_current: string;    // e.g. "Current verification: Undeliverable"
  explanation_detected_at: string;// e.g. "Detected at: 2026-10-05T12:00:00Z"
  factual_reason: string;
  detected_at: string;
}

export interface VerificationChangeReport {
  has_changed: boolean;
  email: string;
  domain: string;
  previous_status?: string;
  current_status: string;
  previous_verified_at?: string;
  current_verified_at: string;
  explanation_lines?: string[];
  changes?: VerificationChangeRecord[];
  factual_diagnostics?: string[];
}

export interface VerificationsListResponse {
  verifications: SingleVerificationResult[];
  total: number;
  limit: number;
  offset: number;
}

export interface BulkUploadResponse {
  job_id: string;
  file_name: string;
  status: BulkJobStatus;
  total_rows: number;
  unique_emails: number;
  duplicates_removed: number;
  credits_reserved: number;
  created_at: string;
}

export interface BulkJobState {
  job_id: string;
  file_name: string;
  status: BulkJobStatus;
  total_rows: number;
  processed_rows: number;
  progress_percentage: number;
  deliverable_count: number;
  undeliverable_count: number;
  risky_count: number;
  unknown_count: number;
  credits_reserved: number;
  credits_used: number;
  started_at?: string | null;
  completed_at?: string | null;
  error_message?: string;
}

export interface BulkCancelResponse {
  job_id: string;
  status: string;
  credits_refunded: number;
  message: string;
}

export interface PresignedDownloadResponse {
  job_id: string;
  download_url: string;
  file_name: string;
  expires_in: number;
}

export interface UserProfile {
  user_id: string;
  email: string;
  role: string;
  credits: number;
  created_at: string;
}

export interface APIResponse<T> {
  status: "success" | "error";
  data?: T;
  message?: string;
  error?: string;
}

// -------------------------------------------------------------
// Domain Intelligence & Domain Health Types
// -------------------------------------------------------------

export interface DNSAvailability {
  resolves: boolean;
  response_time_ms: number;
  ipv4_addresses: string[];
  ipv6_addresses: string[];
  error?: string;
}

export interface MXRecordInfo {
  host: string;
  pref: number;
  ips?: string[];
}

export interface MXStatus {
  has_mx: boolean;
  records: MXRecordInfo[];
  primary_host: string;
  primary_pref: number;
  redundant: boolean;
  error?: string;
}

export interface SPFInfo {
  present: boolean;
  raw_record?: string;
  version?: string;
  all_mechanism?: string;
  mechanisms?: string[];
  valid: boolean;
  status: string; // "enforced_hardfail", "softfail", "neutral", "permissive", "missing", "invalid_multiple_records"
  warnings?: string[];
}

export interface DMARCInfo {
  present: boolean;
  raw_record?: string;
  policy?: string; // "reject", "quarantine", "none", "missing"
  subdomain_policy?: string;
  percentage?: number;
  reporting_addresses?: string[];
  forensic_addresses?: string[];
  valid: boolean;
  status: string; // "enforced_reject", "enforced_quarantine", "monitoring_none", "missing", "syntax_error"
  warnings?: string[];
}

export interface DKIMInfo {
  status: string; // "discovered", "not_discovered", "undetermined"
  probed_selectors: string[];
  discovered_selector?: string;
  key_type?: string;
  public_key_preview?: string;
  raw_record?: string;
  note: string;
}

export interface CatchAllLikelihood {
  status: string; // "likely", "unlikely", "verified_catch_all", "verified_not_catch_all", "unknown"
  confidence: "high" | "medium" | "low";
  reason: string;
}

export interface DomainVerificationHistory {
  total_verified: number;
  deliverable_count: number;
  undeliverable_count: number;
  risky_count: number;
  unknown_count: number;
  deliverability_rate: number;
  last_verified_at?: string;
}

export interface DomainHealth {
  score: number; // 0 - 100
  status: "healthy" | "degraded" | "failing" | "unknown";
  grade: string; // "A+", "A", "B", "C", "D", "F"
  summary: string;
  dns_score: number;
  mx_score: number;
  spf_score: number;
  dmarc_score: number;
  security_score: number;
  issues?: string[];
  recommendations?: string[];
  last_checked_at: string;
}

export interface DomainChange {
  id: string;
  domain: string;
  change_type: string; // "mx_changed", "provider_changed", "spf_updated", "dmarc_policy_changed", "health_score_changed", "dns_status_changed"
  field_name: string;
  old_value: string;
  new_value: string;
  description: string;
  detected_at: string;
}

export interface DomainIntelligenceReport {
  domain: string;
  mail_provider: string;
  mx_provider: string;
  dns: DNSAvailability;
  mx: MXStatus;
  spf: SPFInfo;
  dmarc: DMARCInfo;
  dkim: DKIMInfo;
  catch_all: CatchAllLikelihood;
  history: DomainVerificationHistory;
  health: DomainHealth;
  recent_changes: DomainChange[];
  last_checked_at: string;
}

export interface DomainSummary {
  domain: string;
  mail_provider: string;
  health_score: number;
  health_status: string;
  has_mx: boolean;
  has_spf: boolean;
  has_dmarc: boolean;
  catch_all_likely: boolean;
  total_verified: number;
  last_checked_at: string;
  health: DomainHealth;
}

export interface DomainsListResponse {
  domains: DomainSummary[];
  total: number;
  limit: number;
  offset: number;
}

// -------------------------------------------------------------
// Campaign Pre-Flight Analysis Types
// -------------------------------------------------------------

export type PreFlightGrade = "excellent" | "good" | "fair" | "poor" | "critical";
export type PreFlightWarningLevel = "info" | "caution" | "warning" | "critical";
export type PreFlightActionCategory = "remove" | "review" | "reverify";

export interface PreFlightCategory {
  count: number;
  percentage: number; // 0.0 – 100.0
}

export interface PreFlightSignals {
  total: number;
  deliverable: PreFlightCategory;
  undeliverable: PreFlightCategory;
  risky: PreFlightCategory;
  unknown: PreFlightCategory;
  disposable: PreFlightCategory;
  role: PreFlightCategory;
  catch_all: PreFlightCategory;
  stale: PreFlightCategory;
  review_required: PreFlightCategory;
}

export interface PreFlightWarning {
  code: string;
  level: PreFlightWarningLevel;
  title: string;
  description: string;
  suggestion?: string;
}

export interface PreFlightAction {
  priority: number;
  category: PreFlightActionCategory;
  title: string;
  description: string;
  affected_count: number;
}

export interface PreFlightReport {
  job_id: string;
  file_name: string;
  created_at: string;
  generated_at: string;
  grade: PreFlightGrade;
  readiness_score: number; // 0 – 100
  summary: string;
  signals: PreFlightSignals;
  warnings: PreFlightWarning[];
  recommended_actions: PreFlightAction[];
  disclaimers: string[];
}

// -------------------------------------------------------------
// Credit System & Usage Billing Types
// -------------------------------------------------------------

export interface CreditAccount {
  user_id: string;
  balance: number;
  reserved: number;
  available: number;
  lifetime_purchased: number;
  lifetime_consumed: number;
  updated_at: string;
}

export interface CreditTransaction {
  id: string;
  user_id: string;
  amount: number;
  balance_after: number;
  type: string;
  reference_id?: string;
  description: string;
  metadata?: Record<string, unknown>;
  created_at: string;
}

export interface CreditTransactionsResponse {
  transactions: CreditTransaction[];
  total: number;
  limit: number;
  offset: number;
}

export interface CreditPackage {
  id: string;
  name: string;
  credits: number;
  price_usd: number;
  price_formatted: string;
  popular: boolean;
  features: string[];
}

export interface BulkEstimateResponse {
  email_count: number;
  required_credits: number;
  cost_per_email: number;
  current_balance: number;
  reserved_balance: number;
  has_sufficient_credits: boolean;
  shortfall: number;
}

export interface PurchaseResponse {
  success: boolean;
  transaction: CreditTransaction;
  new_balance: number;
  package_name: string;
  credits_added: number;
}

// -------------------------------------------------------------
// API Key Management Types
// -------------------------------------------------------------

export interface ApiKeyMetadata {
  id: string;
  user_id: string;
  name: string;
  key_prefix: string;
  scopes: string[];
  rate_limit_rpm: number;
  is_revoked: boolean;
  last_used_at?: string;
  expires_at?: string;
  created_at: string;
}

export interface CreateKeyRequest {
  name: string;
  scopes?: string[];
  expires_in_days?: number;
  rate_limit_rpm?: number;
}

export interface CreateKeyResponse {
  success: boolean;
  key: ApiKeyMetadata;
  raw_key: string;
  warning: string;
}

export interface RotateKeyResponse {
  success: boolean;
  old_key_id: string;
  new_key: ApiKeyMetadata;
  raw_key: string;
  warning: string;
}

export interface ApiKeysListResponse {
  keys: ApiKeyMetadata[];
  total: number;
}
