"""
Core Email Verification Engine.
Orchestrates syntax, DNS/MX, disposable, role, SMTP, catch-all checks and computes deliverability score.
"""

import re
import socket
import asyncio
from typing import Dict, Any, List, Optional
from pydantic import BaseModel, Field

try:
    import dns.resolver
    DNS_AVAILABLE = True
except ImportError:
    DNS_AVAILABLE = False

from .disposable_domains import is_disposable_domain
from .role_accounts import is_role_account, is_free_provider, suggest_domain_correction
from .smtp_checker import SMTPChecker


# RFC 5322 compliant regex for basic structural validation
EMAIL_REGEX = re.compile(
    r"^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$"
)


class VerificationResult(BaseModel):
    email: str
    username: str = ""
    domain: str = ""
    status: str = "INVALID"  # "VALID", "INVALID", "RISKY"
    score: int = 0  # 0 to 100
    
    # Check flags
    syntax_valid: bool = False
    mx_records_found: bool = False
    mx_host: Optional[str] = None
    is_disposable: bool = False
    is_role_account: bool = False
    is_free_email: bool = False
    is_catch_all: bool = False
    mailbox_exists: Optional[bool] = None
    smtp_checked: bool = False
    port_25_blocked: bool = False
    
    # Suggestions & diagnostics
    did_you_mean: Optional[str] = None
    reason: str = ""
    execution_time_ms: float = 0.0
    details: Dict[str, Any] = Field(default_factory=dict)


class EmailVerifier:
    def __init__(self, smtp_timeout: float = 5.0, perform_smtp: bool = True):
        self.smtp_timeout = smtp_timeout
        self.perform_smtp = perform_smtp
        self.smtp_checker = SMTPChecker(timeout=smtp_timeout)
        
        # Configure DNS resolver with fast public servers if available
        if DNS_AVAILABLE:
            self.resolver = dns.resolver.Resolver()
            self.resolver.timeout = 3.0
            self.resolver.lifetime = 3.0
            self.resolver.nameservers = ["8.8.8.8", "1.1.1.1", "8.8.4.4"]

    def validate_syntax(self, email: str) -> tuple[bool, str, str, str]:
        """Validate email format and length according to RFC standards."""
        email = email.strip()
        if not email:
            return False, "", "", "Email address is empty."
        
        if len(email) > 254:
            return False, "", "", "Email address exceeds maximum length of 254 characters."
            
        if "@" not in email:
            return False, "", "", "Missing '@' symbol."
            
        parts = email.rsplit("@", 1)
        username, domain = parts[0], parts[1].lower()
        
        if len(username) > 64:
            return False, username, domain, "Username part exceeds 64 characters."
            
        if not domain or "." not in domain:
            return False, username, domain, "Invalid domain format."
            
        if ".." in email:
            return False, username, domain, "Consecutive dots are not allowed."
            
        if not EMAIL_REGEX.match(email):
            return False, username, domain, "Email contains invalid characters or structure."
            
        return True, username, domain, "Syntax is valid."

    async def get_mx_records(self, domain: str) -> tuple[bool, Optional[str], List[str]]:
        """Query DNS for MX records. Fallback to A record if no MX."""
        if not DNS_AVAILABLE:
            # Fallback to standard socket lookup
            try:
                loop = asyncio.get_running_loop()
                await loop.run_in_executor(None, socket.gethostbyname, domain)
                return True, domain, [domain]
            except Exception:
                return False, None, []

        loop = asyncio.get_running_loop()
        
        def _resolve_dns():
            mx_hosts = []
            try:
                answers = self.resolver.resolve(domain, "MX")
                # Sort by priority
                sorted_answers = sorted(answers, key=lambda r: r.preference)
                for rdata in sorted_answers:
                    mx_hosts.append(str(rdata.exchange).rstrip("."))
                if mx_hosts:
                    return True, mx_hosts[0], mx_hosts
            except (dns.resolver.NoAnswer, dns.resolver.NXDOMAIN, dns.resolver.NoNameservers, Exception):
                pass
                
            # If no MX, check for A / AAAA record (RFC allows fallback to domain A record)
            try:
                a_answers = self.resolver.resolve(domain, "A")
                if a_answers:
                    return True, domain, [domain]
            except Exception:
                pass
                
            return False, None, []

        return await loop.run_in_executor(None, _resolve_dns)

    async def verify(self, email: str, check_smtp: Optional[bool] = None) -> VerificationResult:
        """Run complete real-time verification pipeline for single email."""
        start_time = asyncio.get_event_loop().time()
        should_smtp = self.perform_smtp if check_smtp is None else check_smtp
        
        email_clean = email.strip()
        syntax_ok, username, domain, syntax_msg = self.validate_syntax(email_clean)
        
        result = VerificationResult(
            email=email_clean,
            username=username,
            domain=domain,
            syntax_valid=syntax_ok
        )
        
        if not syntax_ok:
            result.status = "INVALID"
            result.score = 0
            result.reason = syntax_msg
            result.execution_time_ms = round((asyncio.get_event_loop().time() - start_time) * 1000, 2)
            return result
            
        # Check domain typos
        suggested = suggest_domain_correction(domain)
        if suggested:
            result.did_you_mean = f"{username}@{suggested}"
            
        # Check Disposable
        result.is_disposable = is_disposable_domain(domain)
        
        # Check Role-based
        result.is_role_account = is_role_account(username)
        
        # Check Free provider
        result.is_free_email = is_free_provider(domain)
        
        # Check DNS & MX records
        has_mx, primary_mx, all_mx = await self.get_mx_records(domain)
        result.mx_records_found = has_mx
        result.mx_host = primary_mx
        result.details["all_mx_records"] = all_mx
        
        if not has_mx:
            result.status = "INVALID"
            result.score = 5
            result.reason = f"Domain '{domain}' does not have any active mail exchange (MX) or DNS records."
            result.execution_time_ms = round((asyncio.get_event_loop().time() - start_time) * 1000, 2)
            return result

        # Check SMTP mailbox if requested and MX exists
        if should_smtp and primary_mx:
            smtp_res = await self.smtp_checker.verify_mailbox(primary_mx, email_clean)
            result.smtp_checked = smtp_res["smtp_checked"]
            result.port_25_blocked = smtp_res["port_25_blocked"]
            result.mailbox_exists = smtp_res["mailbox_exists"]
            result.is_catch_all = smtp_res["is_catch_all"]
            result.details["smtp_code"] = smtp_res["smtp_code"]
            result.details["smtp_diagnostic"] = smtp_res["diagnostic"]

        # Calculate final deliverability score and status
        score = 0
        if result.syntax_valid:
            score += 25
        if result.mx_records_found:
            score += 35
        if not result.is_disposable:
            score += 20
        else:
            score = 10  # Disposable emails capped at 10
            result.status = "RISKY"
            result.reason = "Disposable/temporary burner email address."
            result.score = score
            result.execution_time_ms = round((asyncio.get_event_loop().time() - start_time) * 1000, 2)
            return result

        if not result.is_role_account:
            score += 10
        else:
            score += 5  # Minor role account deduction

        # Mailbox verification scoring
        if result.mailbox_exists is True:
            score += 10
            if result.is_catch_all:
                result.status = "RISKY"
                result.reason = "Mail server is Catch-All (accepts all incoming emails)."
                score = min(score, 75)
            elif result.is_role_account:
                result.status = "RISKY"
                result.reason = f"Role-based department address ({username}@). Deliverable but higher spam risk."
                score = min(score, 80)
            else:
                result.status = "VALID"
                result.reason = "Email address is valid and mailbox exists."
        elif result.mailbox_exists is False:
            score = 0
            result.status = "INVALID"
            result.reason = result.details.get("smtp_diagnostic", "Mailbox does not exist on destination server.")
        else:
            # SMTP check inconclusive or port 25 blocked
            if result.port_25_blocked:
                # Still healthy domain with MX
                score += 10
                if result.is_role_account:
                    result.status = "RISKY"
                    result.reason = f"Role-based department address. Domain MX is healthy (SMTP ping restricted by local port 25)."
                else:
                    result.status = "VALID"
                    result.reason = f"Domain MX is verified and active. Deliverable score estimated (Local port 25 restricted)."
            else:
                if result.is_role_account:
                    result.status = "RISKY"
                    result.reason = "Role-based account with active MX records."
                else:
                    result.status = "VALID"
                    result.reason = "Valid syntax and active mail exchange records."

        result.score = min(max(score, 0), 100)
        result.execution_time_ms = round((asyncio.get_event_loop().time() - start_time) * 1000, 2)
        return result
