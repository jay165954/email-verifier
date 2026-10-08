"""
FastAPI Server for OmniVerify Pro - Real-Time Email Verification Platform.
Like ZeroBounce, Hunter.io, and Verifalia.
"""

import os
from pathlib import Path
from fastapi import FastAPI, UploadFile, File, Form, HTTPException, Query, Response
from fastapi.staticfiles import StaticFiles
from fastapi.responses import HTMLResponse, PlainTextResponse
from fastapi.middleware.cors import CORSMiddleware
from pydantic import BaseModel, EmailStr
from typing import Optional

from core.verifier import EmailVerifier, VerificationResult
from core.bulk_processor import BulkVerifier

# Initialize FastAPI App
app = FastAPI(
    title="OmniVerify Pro API",
    description="Real-time email verification API like ZeroBounce and Hunter.io",
    version="1.0.0"
)

# Enable CORS for external API integrations
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=True,
    allow_methods=["*"],
    allow_headers=["*"],
)

# Directories
BASE_DIR = Path(__file__).resolve().parent
STATIC_DIR = BASE_DIR / "static"
TEMPLATES_DIR = BASE_DIR / "templates"

STATIC_DIR.mkdir(parents=True, exist_ok=True)
TEMPLATES_DIR.mkdir(parents=True, exist_ok=True)

# Mount static files
app.mount("/static", StaticFiles(directory=str(STATIC_DIR)), name="static")

# Verification Engines
verifier = EmailVerifier(smtp_timeout=5.0, perform_smtp=True)
bulk_verifier = BulkVerifier(verifier=verifier, max_concurrency=8)


class SingleVerifyRequest(BaseModel):
    email: str
    check_smtp: Optional[bool] = True


@app.get("/", response_class=HTMLResponse)
async def serve_dashboard():
    """Serve the main web dashboard."""
    index_file = TEMPLATES_DIR / "index.html"
    if not index_file.exists():
        return HTMLResponse("<h1>OmniVerify UI is loading...</h1>")
    return HTMLResponse(content=index_file.read_text(encoding="utf-8"))


@app.post("/api/verify", response_model=VerificationResult)
async def verify_single_email(payload: SingleVerifyRequest):
    """
    Real-time single email verification API endpoint.
    Performs RFC Syntax, DNS/MX lookup, Disposable check, Role-account check,
    and SMTP handshake mailbox ping.
    """
    if not payload.email or not payload.email.strip():
        raise HTTPException(status_code=400, detail="Email address cannot be empty.")
    
    result = await verifier.verify(payload.email.strip(), check_smtp=payload.check_smtp)
    return result


@app.get("/api/verify-quick")
async def verify_quick_get(email: str = Query(..., description="Email to verify"), check_smtp: bool = True):
    """Quick GET endpoint for lightweight integrations and testing."""
    return await verifier.verify(email.strip(), check_smtp=check_smtp)


@app.post("/api/verify-bulk")
async def verify_bulk_emails(file: UploadFile = File(...), check_smtp: bool = Form(False)):
    """
    Bulk email verification endpoint.
    Upload a CSV or TXT file containing email addresses.
    Returns a batch job_id to poll progress and download verified results.
    """
    try:
        content_bytes = await file.read()
        content_str = content_bytes.decode("utf-8", errors="ignore")
    except Exception as e:
        raise HTTPException(status_code=400, detail=f"Failed to read uploaded file: {str(e)}")

    emails = bulk_verifier.extract_emails_from_content(content_str)
    if not emails:
        raise HTTPException(status_code=400, detail="No valid email addresses found in the uploaded file.")

    job_id = await bulk_verifier.start_batch(emails, check_smtp=check_smtp)
    return {
        "success": True,
        "job_id": job_id,
        "total_emails_found": len(emails),
        "message": f"Verification started for {len(emails)} emails. Poll /api/batch-status/{job_id}"
    }


@app.get("/api/batch-status/{job_id}")
async def get_batch_status(job_id: str):
    """Poll progress status of an active or completed bulk verification job."""
    job = bulk_verifier.get_job(job_id)
    if not job:
        raise HTTPException(status_code=404, detail="Batch job not found.")
    return job.to_dict()


@app.get("/api/download/{job_id}")
async def download_verified_csv(job_id: str):
    """Download the verified and enriched CSV file."""
    job = bulk_verifier.get_job(job_id)
    if not job:
        raise HTTPException(status_code=404, detail="Batch job not found.")
        
    csv_data = bulk_verifier.generate_csv_report(job_id)
    return Response(
        content=csv_data,
        media_type="text/csv",
        headers={"Content-Disposition": f"attachment; filename=verified_emails_{job_id[:8]}.csv"}
    )


@app.get("/api/sample-csv")
async def get_sample_csv():
    """Provides a sample CSV for users to test the bulk upload feature."""
    sample = (
        "Email,Name,Company\n"
        "support@google.com,Google Support,Google\n"
        "alex@mailinator.com,Alex,Disposable Test\n"
        "test.user@gmai.com,Typo Test,Sample Corp\n"
        "invalid..email@domain.com,Invalid Syntax,None\n"
        "contact@stripe.com,Stripe Contact,Stripe\n"
        "fakeuser999888@nonexistentdomainxyz123.com,Fake Domain,None\n"
    )
    return Response(
        content=sample,
        media_type="text/csv",
        headers={"Content-Disposition": "attachment; filename=sample_emails.csv"}
    )


@app.get("/api/health")
async def health_check():
    return {"status": "ok", "app": "OmniVerify Pro", "version": "1.0.0"}


if __name__ == "__main__":
    import uvicorn
    uvicorn.run("main:app", host="127.0.0.1", port=8000, reload=True)
