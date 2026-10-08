import {
  SingleVerificationResult,
  VerificationsListResponse,
  BulkUploadResponse,
  BulkJobState,
  BulkCancelResponse,
  PresignedDownloadResponse,
  UserProfile,
  APIResponse,
  DomainsListResponse,
  DomainIntelligenceReport,
  DomainSummary,
  PreFlightReport,
  CreditAccount,
  CreditTransaction,
  CreditTransactionsResponse,
  CreditPackage,
  BulkEstimateResponse,
  PurchaseResponse,
  ApiKeyMetadata,
  CreateKeyRequest,
  CreateKeyResponse,
  RotateKeyResponse,
  ApiKeysListResponse,
} from "./types";

const getBaseURL = (): string => {
  if (typeof window !== "undefined") {
    // In browser, use relative path so Next.js rewrites proxy to backend cleanly
    return "";
  }
  return process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";
};

const getAuthToken = (): string => {
  if (typeof window === "undefined") return "";
  return (
    localStorage.getItem("auth_token") ||
    sessionStorage.getItem("auth_token") ||
    ""
  );
};

export class APIError extends Error {
  status: number;
  data?: unknown;

  constructor(message: string, status: number, data?: unknown) {
    super(message);
    this.name = "APIError";
    this.status = status;
    this.data = data;
  }
}

async function request<T>(
  endpoint: string,
  options: RequestInit = {}
): Promise<T> {
  const baseURL = getBaseURL();
  const url = `${baseURL}${endpoint}`;

  const token = getAuthToken();
  const headers = new Headers(options.headers || {});

  if (token && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  // Set default Content-Type for JSON payloads if not already set (e.g. multipart/form-data)
  if (options.body && !(options.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const response = await fetch(url, {
    ...options,
    headers,
  });

  if (!response.ok) {
    let errorMessage = `Request failed with status ${response.status}`;
    let errorData: unknown = null;

    try {
      const errJson = await response.json();
      errorData = errJson;
      errorMessage = errJson.message || errJson.error || errorMessage;
    } catch {
      const text = await response.text();
      if (text) errorMessage = text;
    }

    if (response.status === 402) {
      errorMessage = "Insufficient verification credits. Please top up your balance.";
    } else if (response.status === 401) {
      errorMessage = "Authentication required. Please sign in or provide a valid API token.";
    }

    throw new APIError(errorMessage, response.status, errorData);
  }

  const json: APIResponse<T> | T = await response.json();

  // If response matches APIResponse<T> wrapper
  if (json && typeof json === "object" && "data" in json && json.data !== undefined) {
    return json.data as T;
  }

  return json as T;
}

// -------------------------------------------------------------
// Verification API Endpoints
// -------------------------------------------------------------

/**
 * Verify a single email address via RFC-compliant 13-stage pipeline
 * Supports smart fresh cache replay (0 credits) and force_reverify (1 credit)
 */
export async function verifyEmail(
  email: string,
  idempotencyKey?: string,
  forceReverify?: boolean
): Promise<SingleVerificationResult> {
  const headers: Record<string, string> = {};
  if (idempotencyKey) {
    headers["Idempotency-Key"] = idempotencyKey;
  }

  return request<SingleVerificationResult>("/api/v1/verify", {
    method: "POST",
    headers,
    body: JSON.stringify({
      email: email.trim().toLowerCase(),
      force_reverify: Boolean(forceReverify),
    }),
  });
}

/**
 * Reverify an existing verification record by ID (deducts 1 credit and refreshes verified_at)
 */
export async function reverifyRecord(
  id: string
): Promise<SingleVerificationResult> {
  return request<SingleVerificationResult>(`/api/v1/verifications/${id}/reverify`, {
    method: "POST",
  });
}

/**
 * Retrieve paginated verification history for the current user
 */
export async function getVerifications(params: {
  limit?: number;
  offset?: number;
  status?: string;
  search?: string;
} = {}): Promise<VerificationsListResponse> {
  const query = new URLSearchParams();
  if (params.limit !== undefined) query.set("limit", params.limit.toString());
  if (params.offset !== undefined) query.set("offset", params.offset.toString());
  if (params.status && params.status !== "all") query.set("status", params.status);
  if (params.search) query.set("search", params.search);

  const qs = query.toString();
  const endpoint = `/api/v1/verifications${qs ? `?${qs}` : ""}`;
  return request<VerificationsListResponse>(endpoint, { method: "GET" });
}

/**
 * Retrieve single verification audit record by ID
 */
export async function getVerificationById(
  id: string
): Promise<SingleVerificationResult> {
  return request<SingleVerificationResult>(`/api/v1/verifications/${id}`, {
    method: "GET",
  });
}

// -------------------------------------------------------------
// Bulk Verification API Endpoints
// -------------------------------------------------------------

/**
 * Upload CSV file for bulk verification
 */
export async function uploadBulkCSV(file: File): Promise<BulkUploadResponse> {
  const formData = new FormData();
  formData.append("file", file);

  return request<BulkUploadResponse>("/api/v1/bulk/verify", {
    method: "POST",
    body: formData,
  });
}

/**
 * Get real-time progress and counts for a bulk job
 */
export async function getBulkJob(jobId: string): Promise<BulkJobState> {
  return request<BulkJobState>(`/api/v1/bulk/jobs/${jobId}`, {
    method: "GET",
  });
}

/**
 * List all bulk verification jobs for current user
 */
export async function getBulkJobs(): Promise<{ jobs: BulkJobState[]; total: number }> {
  return request<{ jobs: BulkJobState[]; total: number }>("/api/v1/bulk/jobs", {
    method: "GET",
  });
}

/**
 * Cancel an in-progress or queued bulk verification job and refund unused credits
 */
export async function cancelBulkJob(jobId: string): Promise<BulkCancelResponse> {
  return request<BulkCancelResponse>(`/api/v1/bulk/jobs/${jobId}/cancel`, {
    method: "POST",
  });
}

/**
 * Generate a short-lived (15 min) presigned S3 download link
 */
export async function getPresignedDownloadURL(
  jobId: string
): Promise<PresignedDownloadResponse> {
  return request<PresignedDownloadResponse>(
    `/api/v1/bulk/jobs/${jobId}/presigned-download`,
    { method: "GET" }
  );
}

/**
 * Generate a Campaign Pre-Flight Analysis report for a completed bulk job.
 * The report includes quality signals, warnings, recommended actions, and
 * mandatory disclaimers distinguishing technical verification from delivery prediction.
 */
export async function getPreFlightReport(jobId: string): Promise<PreFlightReport> {
  return request<PreFlightReport>(`/api/v1/bulk/jobs/${jobId}/preflight`, {
    method: "GET",
  });
}

/**
 * Get current authenticated user profile and credit balance
 */
export async function getMe(): Promise<UserProfile> {
  return request<UserProfile>("/api/v1/me", {
    method: "GET",
  });
}

// -------------------------------------------------------------
// Client-Side Export Utilities
// -------------------------------------------------------------

export function sanitizeCSVCell(val: string): string {
  if (!val) return "";
  const firstChar = val.charAt(0);
  // Neutralize formula triggers in Excel/Google Sheets (=, +, -, @, tab, CR)
  if (firstChar === "=" || firstChar === "+" || firstChar === "-" || firstChar === "@" || firstChar === "\t" || firstChar === "\r") {
    return `'${val}`;
  }
  const trimmed = val.trimStart();
  if (trimmed.length > 0) {
    const firstTrimmed = trimmed.charAt(0);
    if (firstTrimmed === "=" || firstTrimmed === "+" || firstTrimmed === "-" || firstTrimmed === "@") {
      return `'${val}`;
    }
  }
  return val;
}

export function exportToCSV(filename: string, rows: Record<string, unknown>[]): void {
  if (!rows || rows.length === 0) return;

  const keys = Object.keys(rows[0]);
  const csvContent = [
    keys.map(k => `"${sanitizeCSVCell(k).replace(/"/g, '""')}"`).join(","),
    ...rows.map((row) =>
      keys
        .map((k) => {
          let val = row[k];
          if (val === null || val === undefined) return '""';
          if (typeof val === "object") val = JSON.stringify(val);
          val = sanitizeCSVCell(String(val)).replace(/"/g, '""');
          return `"${val}"`;
        })
        .join(",")
    ),
  ].join("\n");

  const blob = new Blob([csvContent], { type: "text/csv;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.setAttribute("href", url);
  link.setAttribute("download", filename.endsWith(".csv") ? filename : `${filename}.csv`);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

export function exportToJSON(filename: string, data: unknown): void {
  const jsonContent = JSON.stringify(data, null, 2);
  const blob = new Blob([jsonContent], { type: "application/json;charset=utf-8;" });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.setAttribute("href", url);
  link.setAttribute("download", filename.endsWith(".json") ? filename : `${filename}.json`);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

// -------------------------------------------------------------
// Domain Intelligence API Endpoints
// -------------------------------------------------------------

/**
 * Retrieve list of tracked domains with health scores and telemetry
 */
export async function getDomains(params: {
  limit?: number;
  offset?: number;
  search?: string;
} = {}): Promise<DomainsListResponse> {
  const query = new URLSearchParams();
  if (params.limit !== undefined) query.set("limit", params.limit.toString());
  if (params.offset !== undefined) query.set("offset", params.offset.toString());
  if (params.search) query.set("search", params.search);

  const qs = query.toString();
  const endpoint = `/api/v1/domains${qs ? `?${qs}` : ""}`;
  return request<DomainsListResponse>(endpoint, { method: "GET" });
}

/**
 * Retrieve full comprehensive domain intelligence report
 */
export async function getDomainReport(
  domain: string
): Promise<DomainIntelligenceReport> {
  const clean = domain.trim().toLowerCase();
  return request<DomainIntelligenceReport>(`/api/v1/domains/${clean}`, {
    method: "GET",
  });
}

/**
 * Force live re-scan of DNS, MX, SPF, DMARC, and DKIM telemetry
 */
export async function refreshDomain(
  domain: string
): Promise<DomainIntelligenceReport> {
  const clean = domain.trim().toLowerCase();
  return request<DomainIntelligenceReport>(`/api/v1/domains/${clean}/refresh`, {
    method: "POST",
  });
}

// -------------------------------------------------------------
// Credit System & Usage Billing API Calls
// -------------------------------------------------------------

/**
 * Fetch the authenticated user's live credit account and balances
 */
export async function getCreditAccount(): Promise<CreditAccount> {
  return request<CreditAccount>("/api/v1/credits", {
    method: "GET",
  });
}

/**
 * Retrieve the official server-side catalog of authorized credit packages
 */
export async function getCreditPackages(): Promise<{ packages: CreditPackage[] }> {
  return request<{ packages: CreditPackage[] }>("/api/v1/credits/packages", {
    method: "GET",
  });
}

/**
 * Retrieve the user's paginated credit transaction audit ledger
 */
export async function getCreditTransactions(
  limit: number = 20,
  offset: number = 0
): Promise<CreditTransactionsResponse> {
  return request<CreditTransactionsResponse>(
    `/api/v1/credits/transactions?limit=${limit}&offset=${offset}`,
    {
      method: "GET",
    }
  );
}

/**
 * Strictly calculate required credits on the server for a bulk email list
 */
export async function estimateBulkCredits(
  emailCount: number
): Promise<BulkEstimateResponse> {
  return request<BulkEstimateResponse>("/api/v1/credits/estimate", {
    method: "POST",
    body: JSON.stringify({ email_count: emailCount }),
  });
}

/**
 * Execute authorized package purchase validated strictly by server-side package ID
 */
export async function purchaseCreditPackage(
  packageId: string,
  paymentReference?: string
): Promise<PurchaseResponse> {
  return request<PurchaseResponse>("/api/v1/credits/purchase", {
    method: "POST",
    body: JSON.stringify({
      package_id: packageId,
      payment_reference: paymentReference || `checkout_${Date.now()}`,
    }),
  });
}

// -------------------------------------------------------------
// API Key Management Client Calls
// -------------------------------------------------------------

/**
 * List all API keys owned by user (metadata only, raw key is never returned)
 */
export async function getApiKeys(): Promise<ApiKeysListResponse> {
  return request<ApiKeysListResponse>("/api/v1/keys", {
    method: "GET",
  });
}

/**
 * Generate a new API key. Raw key is returned ONLY in this response.
 */
export async function createApiKey(
  payload: CreateKeyRequest
): Promise<CreateKeyResponse> {
  return request<CreateKeyResponse>("/api/v1/keys", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

/**
 * Permanently revoke an active API key
 */
export async function revokeApiKey(
  keyId: string
): Promise<{ success: boolean; message: string; key_id: string }> {
  return request<{ success: boolean; message: string; key_id: string }>(
    `/api/v1/keys/${keyId}/revoke`,
    {
      method: "POST",
    }
  );
}

/**
 * Rotate an existing key: revokes old key and returns replacement raw key once
 */
export async function rotateApiKey(
  keyId: string
): Promise<RotateKeyResponse> {
  return request<RotateKeyResponse>(`/api/v1/keys/${keyId}/rotate`, {
    method: "POST",
  });
}


