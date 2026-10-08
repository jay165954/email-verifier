# Deterministic Risk Engine Specification & Scoring Logic

## 1. Overview & Anti-Hallucination Invariant

The **Email Verifier Pro** platform employs a **100% deterministic, rules-based risk engine**.

### Core Invariants:
1. **Zero Artificial Intelligence / Heuristic Hallucination:** The engine never uses generative models, probabilities, or guesses to invent verification facts.
2. **Explainability by Design:** Every risk decision and score calculation is tied to concrete, verifiable physical signals (e.g. SMTP status codes, DNS records, RFC syntax checks, domain hash lookups).
3. **Conservative Inconclusive Policy:** When an external mail server blocks verification, times out, greylists, or gives ambiguous responses, the engine explicitly reports **`unknown`** rather than claiming delivery certainty.

---

## 2. Risk Levels & Score Ranges

| Risk Level | Score Range (Deliverability) | Score Range (Risk Index) | Definition | Recommended Sending Action |
| :--- | :--- | :--- | :--- | :--- |
| **`low`** | **80 – 100** | **0 – 25** | High confidence deliverable. Clean individual mailbox, reputable infrastructure, authenticated domain. | **Safe to send.** Zero expected deliverability bounces. |
| **`medium`** | **40 – 79** | **26 – 65** | Potential deliverability risk. Role/department mailbox, catch-all server, newly registered domain, or unauthenticated domain. | **Proceed with caution.** Segment campaigns and monitor bounce telemetry. |
| **`high`** | **0 – 39** | **66 – 100** | Critical bounce hazard. Invalid syntax, nonexistent domain, no MX records, disposable burner domain, or permanent 5xx rejection. | **Do not send.** High probability of hard bounce or spam-trap trigger. |
| **`unknown`** | **40 – 55** (Inconclusive) | **45 – 55** (Inconclusive) | Physical signals inconclusive due to remote greylisting (450), rate limiting (421), anti-spam blocks, or timeouts. | **Requires re-queue or review.** Never treat as deliverable without re-verification. |

---

## 3. Mathematical Scoring Engine

The engine calculates two correlated indices:
- **`DeliverabilityScore` (0 to 100):** Probability of successful inbox delivery.
- **`RiskScore` (0 to 100):** Risk of bounce, spam placement, or delivery failure (`RiskScore = 100 - DeliverabilityScore`).

### Step 1: Critical Disqualifiers (Hard Bounces & Non-Deliverables)

If any critical failure condition is detected, the engine halts further score computation and assigns immediate maximum risk:

| Trigger Condition | Physical Evidence | Risk Score | Deliverability Score | Risk Level | Status | Primary Reason Code |
| :--- | :--- | :---: | :---: | :---: | :---: | :--- |
| **Syntax Error** | RFC 5321/5322 syntax failure | `100` | `0` | `high` | `undeliverable` | `SYNTAX_INVALID` |
| **Invalid Domain** | RFC 1035/1123 label violation | `100` | `0` | `high` | `undeliverable` | `DOMAIN_INVALID` |
| **Nonexistent Domain** | No DNS A/AAAA records | `100` | `0` | `high` | `undeliverable` | `DOMAIN_NOT_FOUND` |
| **No MX Records** | Zero Mail Exchanger records | `100` | `0` | `high` | `undeliverable` | `NO_MX_RECORDS` |
| **Mailbox Rejected** | SMTP 550–554 permanent reject | `100` | `0` | `high` | `undeliverable` | `MAILBOX_REJECTED` |
| **Disposable Email** | Known burner provider hash match | `95` | `10` | `high` | `risky` | `DISPOSABLE_DOMAIN` |

---

### Step 2: Inconclusive Conditions (Unknown Level Mapping)

When physical evidence is hindered by remote server policies or connectivity issues, the engine assigns an explicit `unknown` risk level:

| Condition | Diagnostic Signal | Risk Score | Deliverability | Risk Level | Status | Primary Reason Code |
| :--- | :--- | :---: | :---: | :---: | :---: | :--- |
| **Greylisting** | SMTP 450 / 451 temporary deferral | `45` | `45` | `unknown` | `unknown` | `SMTP_GREYLISTED` |
| **Rate Limited** | SMTP 421 server busy / throttled | `50` | `40` | `unknown` | `unknown` | `SMTP_RATE_LIMITED` |
| **TLS Abort** | STARTTLS handshake error | `50` | `40` | `unknown` | `unknown` | `TLS_HANDSHAKE_FAILED` |
| **Blocked / Timeout** | Port 25 firewall drop or TCP RST | `55` | `40` | `unknown` | `unknown` | `SMTP_BLOCKED` |
| **Ambiguous Reply** | Non-standard reply | `50` | `50` | `unknown` | `unknown` | `SMTP_INCONCLUSIVE` |

---

### Step 3: Deliverable Candidates & Weighted Modifiers

When the target server returns `250 OK` for the recipient mailbox, the engine starts with a baseline deliverability score of **98** (Risk Score = **2**), and evaluates graduated modifiers:

| Signal Category | Evaluation Rule | Risk Delta ($\Delta R$) | Reason Code Emitted | Explanation Added |
| :--- | :--- | :---: | :--- | :--- |
| **Baseline Handshake** | Recipient accepted with 250 OK | `0` | `SMTP_ACCEPTED` | *"Target mail server confirmed recipient mailbox existence."* |
| **Catch-All Domain** | Server accepts random nonexistent addresses | `+40` | `CATCH_ALL_DOMAIN` | *"Domain server accepts all incoming mail, preventing definitive single recipient validation."* |
| **Role Account** | Operational prefix (`support`, `admin`, `sales`) | `+25` | `ROLE_ACCOUNT` | *"Recipient is an operational/department address with shared responsibility."* |
| **New Domain** | Registered within the last 30 days | `+15` | `NEW_DOMAIN` | *"Domain was registered recently (< 30 days old)."* |
| **Established Domain** | Domain registered for over 1 year | `-2` | `ESTABLISHED_DOMAIN` | *"Domain has established history (> 1 year)."* |
| **Verified Email Auth** | Active SPF and DMARC DNS records | `-3` | `VERIFIED_EMAIL_AUTH` | *"Domain implements full email security authentication (SPF and DMARC verified)."* |
| **Missing Email Auth** | Missing both SPF and DMARC records | `+8` | `MISSING_EMAIL_AUTH` | *"Domain lacks SPF and DMARC authentication records."* |
| **Tier-1 Provider** | Google Workspace, Microsoft 365, Apple, Proton | `-2` | `REPUTABLE_PROVIDER` | *"Hosted on tier-1 enterprise email infrastructure."* |
| **Stale Verification** | Verification record older than 30 days | `+15` | `STALE_VERIFICATION` | *"Verification data is older than 30 days; mailbox status may have changed."* |

Final risk score calculation:
$$\text{RiskScore} = \text{clamp}\left(2 + \sum \Delta R,\; 0,\; 100\right)$$
$$\text{DeliverabilityScore} = 100 - \text{RiskScore}$$

---

## 4. Reason Codes Reference Dictionary

All API responses include the `reason_codes` array for programmatic evaluation:

- `SYNTAX_INVALID`: Local-part or domain formatting violates RFC 5321/5322.
- `DOMAIN_INVALID`: Domain labels violate RFC 1035/1123 constraints.
- `DOMAIN_NOT_FOUND`: Domain has no A or AAAA records in DNS.
- `NO_MX_RECORDS`: Domain has no Mail Exchanger records.
- `MAILBOX_REJECTED`: Remote MTA returned 550 (mailbox does not exist).
- `DISPOSABLE_DOMAIN`: Domain is registered in the disposable burner directory.
- `CATCH_ALL_DOMAIN`: Remote MTA accepts mail for all non-existent addresses.
- `ROLE_ACCOUNT`: Mailbox prefix represents a shared or department alias.
- `SMTP_ACCEPTED`: Remote MTA returned 250 OK for the target recipient.
- `SMTP_GREYLISTED`: Remote MTA returned 450 temporary deferral.
- `SMTP_RATE_LIMITED`: Remote MTA returned 421 service busy.
- `SMTP_BLOCKED`: Connection dropped or anti-spam block detected.
- `TLS_HANDSHAKE_FAILED`: STARTTLS encryption handshake failed.
- `SMTP_INCONCLUSIVE`: Non-definitive response code.
- `NEW_DOMAIN`: Domain registration age is under 30 days.
- `ESTABLISHED_DOMAIN`: Domain registration age exceeds 365 days.
- `MISSING_EMAIL_AUTH`: Domain lacks SPF and DMARC records.
- `VERIFIED_EMAIL_AUTH`: Domain has confirmed SPF and DMARC records.
- `REPUTABLE_PROVIDER`: Domain is hosted on enterprise tier-1 infrastructure.
- `STALE_VERIFICATION`: Stored verification record exceeds 30-day freshness window.

---

## 5. Decision Matrix Examples

| Scenario | Input Signals | Computed Risk Score | Deliverability | Risk Level | Reason Codes |
| :--- | :--- | :---: | :---: | :---: | :--- |
| **Clean Corporate Exec** | Valid syntax, MX on Google, SMTP 250, SPF+DMARC, >1yr domain | **0** | **100** | `low` | `SMTP_ACCEPTED`, `VERIFIED_EMAIL_AUTH`, `REPUTABLE_PROVIDER`, `ESTABLISHED_DOMAIN` |
| **Sales Support Role** | Valid syntax, MX on Microsoft, SMTP 250, Role (`sales@`) | **25** | **75** | `low` | `SMTP_ACCEPTED`, `ROLE_ACCOUNT`, `REPUTABLE_PROVIDER` |
| **Corporate Catch-All** | Valid syntax, MX on Custom, SMTP 250, Catch-All `true`, No SPF/DMARC | **50** | **50** | `medium` | `SMTP_ACCEPTED`, `CATCH_ALL_DOMAIN`, `MISSING_EMAIL_AUTH` |
| **Role on Catch-All** | Valid syntax, MX on Custom, SMTP 250, Catch-All `true`, Role (`info@`) | **75** | **25** | `high` | `SMTP_ACCEPTED`, `CATCH_ALL_DOMAIN`, `ROLE_ACCOUNT`, `MISSING_EMAIL_AUTH` |
| **Greylisted Server** | Valid syntax, MX found, SMTP 450 deferral | **45** | **45** | `unknown` | `SMTP_GREYLISTED` |
| **Hard Bounce** | Valid syntax, MX found, SMTP 550 User Unknown | **100** | **0** | `high` | `MAILBOX_REJECTED` |
| **Burner Domain** | Valid syntax, MX found, Domain on Mailinator blocklist | **95** | **10** | `high` | `DISPOSABLE_DOMAIN` |
| **Malformed Address** | Syntax error: `john..doe@` | **100** | **0** | `high` | `SYNTAX_INVALID` |
