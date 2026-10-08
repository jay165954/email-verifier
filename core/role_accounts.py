"""
Role-based account prefixes, Free Email Providers, and Typo Detection dictionary.
"""

# Common role-based / department email prefixes
ROLE_PREFIXES = {
    "admin", "administrator", "support", "help", "helpdesk",
    "info", "information", "sales", "billing", "invoice", "finance",
    "contact", "contactus", "feedback", "inquiries", "inquiry",
    "hr", "careers", "jobs", "recruiting", "recruiter",
    "marketing", "press", "media", "pr", "affiliates",
    "security", "privacy", "compliance", "legal",
    "office", "reception", "team", "hello", "hi",
    "no-reply", "noreply", "alert", "notifications", "mailer-daemon",
    "postmaster", "hostmaster", "webmaster", "abuse", "root"
}

# Popular free / consumer webmail providers
FREE_EMAIL_PROVIDERS = {
    "gmail.com", "googlemail.com", "yahoo.com", "yahoo.co.in", "yahoo.co.uk",
    "outlook.com", "hotmail.com", "live.com", "msn.com",
    "icloud.com", "me.com", "mac.com", "aol.com",
    "zoho.com", "protonmail.com", "proton.me", "mail.com",
    "gmx.com", "gmx.net", "yandex.com", "yandex.ru",
    "rediffmail.com", "tutanota.com", "fastmail.com", "inbox.com"
}

# Known common typos for top domains
COMMON_TYPOS = {
    # Gmail
    "gmai.com": "gmail.com",
    "gmaill.com": "gmail.com",
    "gamil.com": "gmail.com",
    "gmial.com": "gmail.com",
    "gmaik.com": "gmail.com",
    "gmail.co": "gmail.com",
    "gemail.com": "gmail.com",
    "googlemail.co": "googlemail.com",
    
    # Yahoo
    "yaho.com": "yahoo.com",
    "yahooo.com": "yahoo.com",
    "yaho.co.in": "yahoo.co.in",
    "yhaoo.com": "yahoo.com",
    "yaho.com": "yahoo.com",
    
    # Hotmail / Outlook
    "hotmial.com": "hotmail.com",
    "hotmaill.com": "hotmail.com",
    "hotmai.com": "hotmail.com",
    "outlok.com": "outlook.com",
    "outloo.com": "outlook.com",
    "outllok.com": "outlook.com",
    
    # iCloud
    "iclud.com": "icloud.com",
    "icoud.com": "icloud.com"
}


def is_role_account(username: str) -> bool:
    """Check if the email username is a generic/role-based department address."""
    clean_user = username.strip().lower()
    # Direct match or hyphen/dot variants (e.g. tech-support, sales.team)
    if clean_user in ROLE_PREFIXES:
        return True
    
    for prefix in ROLE_PREFIXES:
        if clean_user.startswith(f"{prefix}.") or clean_user.startswith(f"{prefix}-") or clean_user.startswith(f"{prefix}_"):
            return True
            
    return False


def is_free_provider(domain: str) -> bool:
    """Check if the domain is a known consumer free webmail provider."""
    return domain.strip().lower() in FREE_EMAIL_PROVIDERS


def suggest_domain_correction(domain: str) -> str | None:
    """Suggest correction if the user made an obvious typo in the domain."""
    domain_clean = domain.strip().lower()
    return COMMON_TYPOS.get(domain_clean, None)
