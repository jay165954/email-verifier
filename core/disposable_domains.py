"""
Disposable / Temporary / Burner Email Domains Blocklist.
Fast O(1) lookup set containing popular disposable email providers.
"""

DISPOSABLE_DOMAINS = {
    # Mailinator & variants
    "mailinator.com", "mailinater.com", "mailinator2.com", "suremail.info", "spamherelots.com",
    "binkmail.com", "bobmail.info", "chammy.info", "devnullmail.com", "letthemeatspam.com",
    "mailin8r.com", "safetymail.info", "tradermail.info", "veryrealemail.com", "zippymail.info",
    
    # 10 Minute Mail & variants
    "10minutemail.com", "10minutemail.net", "10minutemail.org", "10minmail.com", "10minutemail.co.za",
    "10minutemail.de", "10minutemail.be", "10minutemailbox.com",
    
    # Guerrilla Mail
    "guerrillamail.com", "guerrillamail.net", "guerrillamail.org", "guerrillamail.biz",
    "guerrillamailblock.com", "sharklasers.com", "grr.la", "pokemail.net", "spam4.me",
    
    # Temp Mail
    "tempmail.com", "tempmail.net", "tempmail.org", "temp-mail.org", "temp-mail.ru",
    "tempmailaddress.com", "tempmailo.com", "tempail.com", "tempinbox.com", "tempr.email",
    
    # YopMail
    "yopmail.com", "yopmail.fr", "yopmail.net", "cool.fr.nf", "jetable.fr.nf",
    "nospam.ze.tc", "nomail.xl.cx", "mega.zik.dj", "speed.1s.fr", "courriel.fr.nf",
    
    # TrashMail / Dispostable / DropMail
    "trashmail.com", "trashmail.net", "trashmail.org", "trashmail.me", "trashmail.at",
    "dispostable.com", "dropmail.me", "getairmail.com", "fakemailgenerator.com", "generator.email",
    "nada.ltd", "nada.email", "mohmal.com", "mohmal.im", "inboxkitten.com",
    
    # Other common throwaways
    "crazymailing.com", "throwawaymail.com", "burnermail.io", "getnada.com", "abv.bg",
    "mytemp.email", "emailondeck.com", "anonymbox.com", "fakeinbox.com", "mytrashmail.com",
    "spambox.us", "jetable.org", "maildrop.cc", "discard.email", "discardmail.com",
    "spamevader.com", "mailnesia.com", "mailcatch.com", "tmailor.com", "muellmail.com",
    "wegwerfmail.de", "wegwerfemail.de", "tempmailgen.com", "luxusmail.org", "byom.de",
    "trashymail.com", "kasmail.com", "guerrilla.com", "crazymail.net", "maildrop.com",
    "owlymail.com", "tmail.ws", "mintemail.com", "maildu.de", "soodonims.com",
    "incognitomail.org", "mailhazard.com", "tempmail.ninja", "harakirimail.com",
    "easytrashmail.com", "deadaddress.com", "mailimate.com", "filzmail.com",
    "drdrb.net", "instantemailaddress.com", "noclickemail.com", "mailforspam.com",
    "hidemail.de", "hidemyass.com", "inboxclean.com", "mailnull.com", "sneakemail.com",
    "zillamail.com", "fakemail.net", "emailfake.com", "crazymailing.net", "crazymailing.org"
}


def is_disposable_domain(domain: str) -> bool:
    """Check if domain or any parent domain is in the disposable blocklist."""
    domain = domain.strip().lower()
    if domain in DISPOSABLE_DOMAINS:
        return True
    
    # Check subdomain case (e.g. sub.mailinator.com)
    parts = domain.split(".")
    if len(parts) > 2:
        root_domain = ".".join(parts[-2:])
        if root_domain in DISPOSABLE_DOMAINS:
            return True
            
    return False
