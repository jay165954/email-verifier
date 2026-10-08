"""
Bulk CSV / List Verification Engine.
Handles asynchronous batch processing with live progress tracking and CSV export.
"""

import io
import csv
import uuid
import asyncio
from typing import Dict, Any, List, Optional
from .verifier import EmailVerifier, VerificationResult


class BulkJob:
    def __init__(self, job_id: str, total_items: int):
        self.job_id = job_id
        self.total = total_items
        self.processed = 0
        self.valid_count = 0
        self.invalid_count = 0
        self.risky_count = 0
        self.status = "processing"  # "processing", "completed", "failed"
        self.results: List[VerificationResult] = []
        self.error: Optional[str] = None

    @property
    def progress_percentage(self) -> int:
        if self.total == 0:
            return 100
        return int((self.processed / self.total) * 100)

    def to_dict(self) -> Dict[str, Any]:
        return {
            "job_id": self.job_id,
            "status": self.status,
            "total": self.total,
            "processed": self.processed,
            "valid": self.valid_count,
            "invalid": self.invalid_count,
            "risky": self.risky_count,
            "progress_percent": self.progress_percentage,
            "error": self.error,
            "preview": [r.model_dump() for r in self.results[:10]]
        }


class BulkVerifier:
    def __init__(self, verifier: EmailVerifier, max_concurrency: int = 10):
        self.verifier = verifier
        self.max_concurrency = max_concurrency
        self.jobs: Dict[str, BulkJob] = {}

    def extract_emails_from_content(self, content_str: str) -> List[str]:
        """Extract email list from CSV or text content, auto-detecting column."""
        emails = []
        lines = content_str.splitlines()
        if not lines:
            return []

        # Try CSV parsing first
        try:
            reader = csv.reader(io.StringIO(content_str))
            header = next(reader, None)
            email_col_idx = -1
            
            if header:
                # Find column named 'email', 'e-mail', 'mail'
                for idx, col in enumerate(header):
                    if col.strip().lower() in ("email", "e-mail", "mail", "email_address", "email address"):
                        email_col_idx = idx
                        break
                        
                if email_col_idx == -1:
                    # If header itself looks like an email, process header row too
                    if "@" in header[0]:
                        emails.append(header[0].strip())
                    # Check first row for '@'
                    for idx, col in enumerate(header):
                        if "@" in col:
                            email_col_idx = idx
                            break

            for row in reader:
                if not row:
                    continue
                if email_col_idx != -1 and len(row) > email_col_idx:
                    val = row[email_col_idx].strip()
                    if val and "@" in val:
                        emails.append(val)
                else:
                    # Scan any column that has an '@'
                    for item in row:
                        if "@" in item:
                            emails.append(item.strip())
                            break
        except Exception:
            pass

        # Fallback to line-by-line extraction if CSV parsing found few or none
        if not emails:
            for line in lines:
                cleaned = line.strip().strip(",;\"'")
                if cleaned and "@" in cleaned:
                    emails.append(cleaned)

        # Remove duplicate emails while preserving order
        seen = set()
        unique_emails = []
        for em in emails:
            em_low = em.lower()
            if em_low not in seen:
                seen.add(em_low)
                unique_emails.append(em)

        return unique_emails

    async def start_batch(self, emails: List[str], check_smtp: bool = False) -> str:
        """Initialize batch job and start asynchronous processing task."""
        job_id = str(uuid.uuid4())
        job = BulkJob(job_id=job_id, total_items=len(emails))
        self.jobs[job_id] = job

        # Launch background worker
        asyncio.create_task(self._process_batch(job, emails, check_smtp))
        return job_id

    async def _process_batch(self, job: BulkJob, emails: List[str], check_smtp: bool):
        semaphore = asyncio.Semaphore(self.max_concurrency)

        async def _check_single(email: str):
            async with semaphore:
                try:
                    res = await self.verifier.verify(email, check_smtp=check_smtp)
                except Exception as e:
                    res = VerificationResult(
                        email=email,
                        status="INVALID",
                        score=0,
                        reason=f"Verification failure: {str(e)}"
                    )
                
                job.results.append(res)
                job.processed += 1
                if res.status == "VALID":
                    job.valid_count += 1
                elif res.status == "RISKY":
                    job.risky_count += 1
                else:
                    job.invalid_count += 1

        try:
            tasks = [_check_single(em) for em in emails]
            await asyncio.gather(*tasks)
            job.status = "completed"
        except Exception as e:
            job.status = "failed"
            job.error = str(e)

    def get_job(self, job_id: str) -> Optional[BulkJob]:
        return self.jobs.get(job_id)

    def generate_csv_report(self, job_id: str) -> str:
        """Generate enriched CSV report for completed batch."""
        job = self.jobs.get(job_id)
        if not job:
            return ""

        output = io.StringIO()
        writer = csv.writer(output)
        
        # Write CSV header
        writer.writerow([
            "Email", "Status", "Deliverability_Score", "Syntax_Valid",
            "MX_Found", "Primary_MX", "Is_Disposable", "Is_Role_Account",
            "Is_Free_Email", "Mailbox_Confirmed", "Is_Catch_All",
            "Typo_Correction", "Reason"
        ])

        for r in job.results:
            writer.writerow([
                r.email,
                r.status,
                f"{r.score}%",
                "YES" if r.syntax_valid else "NO",
                "YES" if r.mx_records_found else "NO",
                r.mx_host or "N/A",
                "YES" if r.is_disposable else "NO",
                "YES" if r.is_role_account else "NO",
                "YES" if r.is_free_email else "NO",
                "YES" if r.mailbox_exists is True else ("NO" if r.mailbox_exists is False else "UNKNOWN"),
                "YES" if r.is_catch_all else "NO",
                r.did_you_mean or "",
                r.reason
            ])

        return output.getvalue()
