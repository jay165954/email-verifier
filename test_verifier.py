"""
Self-contained automated test suite for OmniVerify engine.
Run this script to verify all core logic:
- Syntax validation
- Typo suggestions
- Disposable domain detection
- Role-based accounts
- DNS & MX resolution
- Bulk list parsing
"""

import asyncio
from core.verifier import EmailVerifier
from core.disposable_domains import is_disposable_domain
from core.role_accounts import is_role_account, suggest_domain_correction
from core.bulk_processor import BulkVerifier


async def run_tests():
    print("=" * 60)
    print("RUNNING OMNIVERIFY CORE VERIFICATION TESTS")
    print("=" * 60)

    # 1. Unit Tests for heuristics
    print("\n[1] Testing Heuristics & Helpers:")
    assert is_disposable_domain("mailinator.com") is True, "Mailinator must be disposable"
    assert is_disposable_domain("temp-mail.org") is True, "Temp-mail must be disposable"
    assert is_disposable_domain("gmail.com") is False, "Gmail must NOT be disposable"
    print("  ✓ Disposable domain detection passed.")

    assert is_role_account("admin") is True, "admin is a role account"
    assert is_role_account("support") is True, "support is a role account"
    assert is_role_account("john.doe") is False, "john.doe is a personal account"
    print("  ✓ Role account detection passed.")

    assert suggest_domain_correction("gmai.com") == "gmail.com", "gmai.com should suggest gmail.com"
    assert suggest_domain_correction("hotmial.com") == "hotmail.com", "hotmial.com should suggest hotmail.com"
    print("  ✓ Typo suggestion engine passed.")

    # 2. End-to-End Verification Pipeline
    print("\n[2] Testing Verification Engine Pipeline:")
    verifier = EmailVerifier(smtp_timeout=4.0, perform_smtp=True)

    # Test A: Invalid Syntax
    res_syntax = await verifier.verify("invalid@@email..com")
    print(f"  • Syntax check 'invalid@@email..com': Status={res_syntax.status}, Reason='{res_syntax.reason}'")
    assert res_syntax.status == "INVALID"
    assert res_syntax.syntax_valid is False
    print("  ✓ Invalid syntax rejected correctly.")

    # Test B: Disposable Email
    res_disp = await verifier.verify("testuser@mailinator.com", check_smtp=False)
    print(f"  • Disposable check 'testuser@mailinator.com': Status={res_disp.status}, Is_Disposable={res_disp.is_disposable}")
    assert res_disp.is_disposable is True
    assert res_disp.status == "RISKY"
    print("  ✓ Disposable email flagged correctly as RISKY.")

    # Test C: Typo Email
    res_typo = await verifier.verify("alex@gmai.com", check_smtp=False)
    print(f"  • Typo check 'alex@gmai.com': Did_You_Mean='{res_typo.did_you_mean}'")
    assert res_typo.did_you_mean == "alex@gmail.com"
    print("  ✓ Typo corrected to alex@gmail.com.")

    # Test D: Non-existent Domain
    res_nodomain = await verifier.verify("fake@randomnonexistentdomain123499.com", check_smtp=False)
    print(f"  • Non-existent domain: Status={res_nodomain.status}, MX_Found={res_nodomain.mx_records_found}")
    assert res_nodomain.status == "INVALID"
    assert res_nodomain.mx_records_found is False
    print("  ✓ Missing MX/DNS domain caught correctly.")

    # Test E: Active Domain
    res_valid = await verifier.verify("support@google.com", check_smtp=True)
    print(f"  • Active domain 'support@google.com': Status={res_valid.status}, Score={res_valid.score}%, MX={res_valid.mx_host}")
    assert res_valid.syntax_valid is True
    assert res_valid.mx_records_found is True
    print("  ✓ Real domain verified with MX records.")

    # 3. Bulk CSV Parser Test
    print("\n[3] Testing Bulk CSV Parser:")
    bulk = BulkVerifier(verifier)
    sample_csv = "email,first_name\nuser1@gmail.com,User 1\nuser2@yahoo.com,User 2\nuser1@gmail.com,Duplicate"
    extracted = bulk.extract_emails_from_content(sample_csv)
    print(f"  • Extracted {len(extracted)} unique emails: {extracted}")
    assert len(extracted) == 2
    assert "user1@gmail.com" in extracted
    assert "user2@yahoo.com" in extracted
    print("  ✓ CSV auto-detection and deduplication passed.")

    print("\n" + "=" * 60)
    print("ALL TESTS PASSED SUCCESSFULLY! (100% READY)")
    print("=" * 60)


if __name__ == "__main__":
    asyncio.run(run_tests())
