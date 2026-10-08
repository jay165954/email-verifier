# Core package initialization
from .verifier import EmailVerifier, VerificationResult
from .bulk_processor import BulkVerifier

__all__ = ["EmailVerifier", "VerificationResult", "BulkVerifier"]
