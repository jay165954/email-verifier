"use client";

import React, { useState, useEffect, useRef } from "react";
import {
  FileSpreadsheet,
  UploadCloud,
  CheckCircle2,
  XCircle,
  AlertTriangle,
  HelpCircle,
  Download,
  ShieldCheck,
  ShieldAlert,
  FileCheck,
  Trash2,
  Loader2,
  ArrowRight,
  Ban,
  RefreshCw,
  Coins,
  ExternalLink,
  Layers,
  Rocket,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { EmptyState } from "@/components/ui/empty-state";
import { BulkJobState, PreFlightReport } from "@/lib/types";
import { PreFlightModal } from "@/components/preflight-report";
import {
  uploadBulkCSV,
  getBulkJob,
  getBulkJobs,
  cancelBulkJob,
  getPresignedDownloadURL,
  getPreFlightReport,
  APIError,
} from "@/lib/api";

const MAX_CSV_SIZE_BYTES = 50 * 1024 * 1024; // 50 MB

export default function BulkVerifyPage() {
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [fileMeta, setFileMeta] = useState<{ name: string; size: string } | null>(null);
  const [isUploading, setIsUploading] = useState(false);
  const [job, setJob] = useState<BulkJobState | null>(null);
  const [recentJobs, setRecentJobs] = useState<BulkJobState[]>([]);
  const [isLoadingRecent, setIsLoadingRecent] = useState(false);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [cancelMessage, setCancelMessage] = useState<string | null>(null);
  const [isCancelling, setIsCancelling] = useState(false);
  const [isDownloadingPresigned, setIsDownloadingPresigned] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const [preFlightReport, setPreFlightReport] = useState<PreFlightReport | null>(null);
  const [preFlightJobId, setPreFlightJobId] = useState<string | null>(null);
  const [isLoadingPreflight, setIsLoadingPreflight] = useState<string | null>(null); // holds jobId being loaded
  const [preFlightModalOpen, setPreFlightModalOpen] = useState(false);

  const pollIntervalRef = useRef<NodeJS.Timeout | null>(null);

  // Fetch recent bulk jobs list
  const fetchRecentJobs = async () => {
    setIsLoadingRecent(true);
    try {
      const resp = await getBulkJobs();
      setRecentJobs(resp.jobs || []);
    } catch {
      // Soft fail for recent list
    } finally {
      setIsLoadingRecent(false);
    }
  };

  useEffect(() => {
    fetchRecentJobs();
  }, []);

  // Poll active bulk job progress until terminal state (completed, failed, cancelled)
  useEffect(() => {
    if (!job || !job.job_id) return;
    if (job.status === "completed" || job.status === "failed" || job.status === "cancelled") {
      if (pollIntervalRef.current) clearInterval(pollIntervalRef.current);
      fetchRecentJobs();
      return;
    }

    pollIntervalRef.current = setInterval(async () => {
      try {
        const updated = await getBulkJob(job.job_id);
        setJob(updated);
        if (updated.status === "completed" || updated.status === "failed" || updated.status === "cancelled") {
          if (pollIntervalRef.current) clearInterval(pollIntervalRef.current);
          fetchRecentJobs();
        }
      } catch (err) {
        console.error("Failed to poll bulk job progress:", err);
      }
    }, 1500);

    return () => {
      if (pollIntervalRef.current) clearInterval(pollIntervalRef.current);
    };
  }, [job]);

  const validateAndSetFile = (file: File) => {
    setErrorMessage(null);
    setCancelMessage(null);

    // Validate size limit (<= 50MB)
    if (file.size > MAX_CSV_SIZE_BYTES) {
      setErrorMessage("File exceeds maximum allowed size limit of 50 MB.");
      return;
    }

    // Validate extension
    if (!file.name.toLowerCase().endsWith(".csv") && !file.type.includes("csv") && !file.type.includes("text")) {
      setErrorMessage("Invalid file format. Please upload a valid CSV file (.csv).");
      return;
    }

    setSelectedFile(file);
    setFileMeta({
      name: file.name,
      size: `${(file.size / 1024).toFixed(1)} KB`,
    });
    setJob(null);
  };

  const handleSelectFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (file) validateAndSetFile(file);
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    setIsDragging(true);
  };

  const handleDragLeave = (e: React.DragEvent) => {
    e.preventDefault();
    setIsDragging(false);
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setIsDragging(false);
    const file = e.dataTransfer.files?.[0];
    if (file) validateAndSetFile(file);
  };

  const handleStartVerification = async () => {
    if (!selectedFile) return;
    setIsUploading(true);
    setErrorMessage(null);
    setCancelMessage(null);

    try {
      const uploadResp = await uploadBulkCSV(selectedFile);
      setJob({
        job_id: uploadResp.job_id,
        file_name: uploadResp.file_name,
        status: uploadResp.status || "queued",
        total_rows: uploadResp.total_rows || 0,
        processed_rows: 0,
        progress_percentage: 0,
        deliverable_count: 0,
        undeliverable_count: 0,
        risky_count: 0,
        unknown_count: 0,
        credits_reserved: uploadResp.credits_reserved || 0,
        credits_used: 0,
      });
      setSelectedFile(null);
      setFileMeta(null);
    } catch (err: unknown) {
      if (err instanceof APIError) {
        setErrorMessage(err.message);
      } else if (err instanceof Error) {
        setErrorMessage(err.message);
      } else {
        setErrorMessage("Bulk upload failed. Please verify your connection.");
      }
    } finally {
      setIsUploading(false);
    }
  };

  const handleCancelJob = async () => {
    if (!job?.job_id) return;
    setIsCancelling(true);
    try {
      const res = await cancelBulkJob(job.job_id);
      setCancelMessage(`Job cancelled. ${res.credits_refunded} unused credits refunded.`);
      setJob((prev) => (prev ? { ...prev, status: "cancelled" } : null));
      fetchRecentJobs();
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to cancel job";
      setErrorMessage(msg);
    } finally {
      setIsCancelling(false);
    }
  };

  const handlePresignedDownload = async (jobId: string) => {
    setIsDownloadingPresigned(true);
    try {
      const presigned = await getPresignedDownloadURL(jobId);
      if (presigned?.download_url) {
        // Trigger browser download via presigned S3 URL
        const a = document.createElement("a");
        a.href = presigned.download_url;
        a.download = presigned.file_name || "verified_leads.csv";
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to obtain presigned download URL";
      alert(msg);
    } finally {
      setIsDownloadingPresigned(false);
    }
  };

  return (
    <div className="max-w-5xl mx-auto space-y-8">
      {/* Header */}
      <div>
        <h1 className="text-3xl font-extrabold tracking-tight text-slate-100 flex items-center gap-2.5">
          <FileSpreadsheet className="w-8 h-8 text-indigo-400" />
          <span>Bulk CSV Verification</span>
        </h1>
        <p className="text-slate-400 mt-1 text-sm">
          Upload list files up to 50MB. Verified asynchronously using distributed Redis workers with automated S3 storage.
        </p>
      </div>

      {/* Main Upload Box */}
      <Card className="border-indigo-500/30 bg-slate-900/80 backdrop-blur-md shadow-xl">
        <CardContent className="p-8">
          <div
            onDragOver={handleDragOver}
            onDragLeave={handleDragLeave}
            onDrop={handleDrop}
            className={`border-2 border-dashed rounded-2xl p-8 text-center transition-all ${
              isDragging
                ? "border-indigo-500 bg-indigo-500/10 scale-[1.01]"
                : "border-slate-700/80 hover:border-slate-600 bg-slate-950/40"
            }`}
          >
            <input
              type="file"
              id="bulk-csv-upload"
              accept=".csv,text/csv"
              onChange={handleSelectFile}
              className="hidden"
            />

            {!selectedFile ? (
              <label
                htmlFor="bulk-csv-upload"
                className="cursor-pointer flex flex-col items-center space-y-3"
              >
                <div className="w-16 h-16 rounded-2xl bg-indigo-500/10 text-indigo-400 flex items-center justify-center border border-indigo-500/20">
                  <UploadCloud className="w-8 h-8" />
                </div>
                <div>
                  <span className="font-bold text-slate-200 hover:text-indigo-300 transition text-sm">
                    Click to select CSV
                  </span>
                  <span className="text-slate-400 text-sm"> or drag and drop file here</span>
                </div>
                <p className="text-xs text-slate-500">
                  Supported format: RFC 4180 CSV with header row • Maximum size: 50 MB
                </p>
              </label>
            ) : (
              <div className="space-y-4">
                <div className="inline-flex items-center gap-3 px-4 py-2.5 rounded-xl bg-slate-900 border border-slate-700 text-slate-200">
                  <FileCheck className="w-5 h-5 text-emerald-400 flex-shrink-0" />
                  <div className="text-left font-mono text-xs">
                    <div className="font-semibold text-slate-100">{fileMeta?.name}</div>
                    <div className="text-slate-500">{fileMeta?.size}</div>
                  </div>
                  <button
                    onClick={() => {
                      setSelectedFile(null);
                      setFileMeta(null);
                    }}
                    className="ml-2 text-slate-500 hover:text-rose-400 transition"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                </div>

                <div className="flex justify-center gap-3">
                  <Button
                    onClick={handleStartVerification}
                    disabled={isUploading}
                    className="bg-indigo-600 hover:bg-indigo-500 text-white font-semibold shadow-lg shadow-indigo-600/30"
                  >
                    {isUploading ? (
                      <>
                        <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                        <span>Uploading & Queuing Tasks...</span>
                      </>
                    ) : (
                      <>
                        <UploadCloud className="w-4 h-4 mr-2" />
                        <span>Start Bulk Verification</span>
                      </>
                    )}
                  </Button>
                </div>
              </div>
            )}
          </div>

          {/* Error Banner */}
          {errorMessage && (
            <div className="mt-4 p-4 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 flex items-start gap-3">
              <ShieldAlert className="w-5 h-5 text-rose-400 flex-shrink-0 mt-0.5" />
              <div className="text-xs space-y-1">
                <div className="font-bold text-rose-200">Bulk Operation Failed</div>
                <div>{errorMessage}</div>
              </div>
            </div>
          )}

          {/* Cancel & Refund Banner */}
          {cancelMessage && (
            <div className="mt-4 p-4 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 flex items-center gap-3 text-xs">
              <CheckCircle2 className="w-4 h-4 text-emerald-400 flex-shrink-0" />
              <span>{cancelMessage}</span>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Active Job Real-Time Telemetry Monitor */}
      {job && (
        <Card className="border-indigo-500/40 bg-slate-900/90 shadow-2xl space-y-6 p-6">
          {/* Header & Status */}
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 pb-4 border-b border-slate-800">
            <div>
              <div className="flex items-center gap-2">
                <span className="text-xs font-mono text-slate-500 uppercase tracking-wider">
                  Active Batch Task
                </span>
                <Badge
                  variant={
                    job.status === "completed"
                      ? "deliverable"
                      : job.status === "failed" || job.status === "cancelled"
                      ? "undeliverable"
                      : "risky"
                  }
                >
                  {job.status.toUpperCase()}
                </Badge>
              </div>
              <h3 className="text-xl font-bold text-slate-100 font-mono mt-1">
                {job.file_name}
              </h3>
              <p className="text-xs text-slate-400 font-mono">Job ID: {job.job_id}</p>
            </div>

            {/* Action Buttons: Cancel & Download */}
            <div className="flex items-center gap-2">
              {(job.status === "queued" || job.status === "processing") && (
                <Button
                  variant="outline"
                  size="sm"
                  disabled={isCancelling}
                  onClick={handleCancelJob}
                  className="text-xs text-rose-400 border-rose-500/30 hover:bg-rose-500/10"
                >
                  {isCancelling ? (
                    <Loader2 className="w-3.5 h-3.5 mr-1.5 animate-spin" />
                  ) : (
                    <Ban className="w-3.5 h-3.5 mr-1.5" />
                  )}
                  <span>Cancel Job & Refund</span>
                </Button>
              )}

              {job.status === "completed" && (
                <div className="flex items-center gap-2">
                  <Button
                    size="sm"
                    onClick={() => handlePresignedDownload(job.job_id)}
                    disabled={isDownloadingPresigned}
                    className="text-xs bg-emerald-600 hover:bg-emerald-500 text-white font-semibold"
                  >
                    {isDownloadingPresigned ? (
                      <Loader2 className="w-3.5 h-3.5 mr-1.5 animate-spin" />
                    ) : (
                      <Download className="w-3.5 h-3.5 mr-1.5" />
                    )}
                    <span>Download Verified CSV (S3)</span>
                  </Button>
                </div>
              )}
            </div>
          </div>

          {/* Progress Bar */}
          <div className="space-y-2">
            <div className="flex justify-between text-xs font-semibold">
              <span className="text-slate-300">
                {job.status === "completed"
                  ? "Verification Finished"
                  : `Processing ${job.processed_rows} of ${job.total_rows} mailboxes...`}
              </span>
              <span className="text-indigo-400 font-mono font-bold">
                {Math.round(job.progress_percentage || 0)}%
              </span>
            </div>
            <div className="w-full bg-slate-950 h-3 rounded-full overflow-hidden p-0.5 border border-slate-800">
              <div
                className="bg-gradient-to-r from-indigo-500 to-emerald-500 h-full rounded-full transition-all duration-500"
                style={{ width: `${Math.min(100, Math.max(0, job.progress_percentage || 0))}%` }}
              />
            </div>
          </div>

          {/* Metrics Pill Grid */}
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div className="p-3.5 rounded-xl bg-slate-950 border border-slate-800 space-y-1">
              <div className="text-[11px] font-bold uppercase tracking-wider text-slate-500">
                Total Rows
              </div>
              <div className="text-xl font-extrabold font-mono text-slate-100">
                {job.total_rows}
              </div>
            </div>

            <div className="p-3.5 rounded-xl bg-emerald-500/10 border border-emerald-500/20 space-y-1">
              <div className="text-[11px] font-bold uppercase tracking-wider text-emerald-400 flex items-center gap-1">
                <CheckCircle2 className="w-3.5 h-3.5" />
                <span>Deliverable</span>
              </div>
              <div className="text-xl font-extrabold font-mono text-emerald-400">
                {job.deliverable_count}
              </div>
            </div>

            <div className="p-3.5 rounded-xl bg-rose-500/10 border border-rose-500/20 space-y-1">
              <div className="text-[11px] font-bold uppercase tracking-wider text-rose-400 flex items-center gap-1">
                <XCircle className="w-3.5 h-3.5" />
                <span>Undeliverable</span>
              </div>
              <div className="text-xl font-extrabold font-mono text-rose-400">
                {job.undeliverable_count}
              </div>
            </div>

            <div className="p-3.5 rounded-xl bg-amber-500/10 border border-amber-500/20 space-y-1">
              <div className="text-[11px] font-bold uppercase tracking-wider text-amber-400 flex items-center gap-1">
                <AlertTriangle className="w-3.5 h-3.5" />
                <span>Risky</span>
              </div>
              <div className="text-xl font-extrabold font-mono text-amber-400">
                {job.risky_count}
              </div>
            </div>
          </div>
        </Card>
      )}

      {/* Recent Bulk Batches Audit Table */}
      <Card className="border-slate-800/80 bg-slate-900/60 backdrop-blur-md">
        <CardHeader className="p-6 border-b border-slate-800/60 flex flex-row items-center justify-between">
          <div>
            <CardTitle className="text-xl font-bold text-slate-100 flex items-center gap-2">
              <Layers className="w-5 h-5 text-indigo-400" />
              <span>Bulk Verification Batches</span>
            </CardTitle>
            <CardDescription className="text-xs text-slate-400">
              Historical batches uploaded and processed via Redis and S3.
            </CardDescription>
          </div>

          <Button
            variant="ghost"
            size="sm"
            onClick={fetchRecentJobs}
            disabled={isLoadingRecent}
            className="text-xs text-slate-400 hover:text-slate-200"
          >
            <RefreshCw className={`w-3.5 h-3.5 mr-1 ${isLoadingRecent ? "animate-spin" : ""}`} />
            <span>Refresh</span>
          </Button>
        </CardHeader>

        <CardContent className="p-0">
          {isLoadingRecent && (
            <div className="p-12 text-center text-slate-400 text-sm">
              <RefreshCw className="w-6 h-6 animate-spin mx-auto mb-2 text-indigo-400" />
              <span>Loading batch audit history...</span>
            </div>
          )}

          {!isLoadingRecent && recentJobs.length === 0 && (
            <EmptyState
              icon={FileSpreadsheet}
              title="No Bulk Batches Yet"
              description="Upload your first CSV file above to process thousands of email addresses concurrently."
            />
          )}

          {!isLoadingRecent && recentJobs.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="bg-slate-950/70 text-slate-400 text-xs uppercase font-mono tracking-wider border-b border-slate-800/80">
                  <tr>
                    <th className="py-3 px-6">File Name</th>
                    <th className="py-3 px-6">Status</th>
                    <th className="py-3 px-6">Progress</th>
                    <th className="py-3 px-6">Results (D / U / R)</th>
                    <th className="py-3 px-6">Pre-Flight</th>
                    <th className="py-3 px-6 text-right">Download</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/60 font-sans">
                  {recentJobs.map((b) => (
                    <tr
                      key={b.job_id}
                      className="hover:bg-slate-800/40 transition cursor-pointer"
                      onClick={() => setJob(b)}
                    >
                      <td className="py-4 px-6">
                        <div className="font-mono text-xs font-semibold text-slate-100">
                          {b.file_name}
                        </div>
                        <div className="text-[11px] text-slate-500 font-mono">
                          {b.job_id}
                        </div>
                      </td>

                      <td className="py-4 px-6">
                        <Badge
                          variant={
                            b.status === "completed"
                              ? "deliverable"
                              : b.status === "failed" || b.status === "cancelled"
                              ? "undeliverable"
                              : "risky"
                          }
                        >
                          {b.status}
                        </Badge>
                      </td>

                      <td className="py-4 px-6">
                        <div className="text-xs font-mono font-bold text-slate-200">
                          {b.processed_rows} / {b.total_rows}
                        </div>
                        <div className="w-24 bg-slate-950 h-1.5 rounded-full overflow-hidden mt-1 border border-slate-800">
                          <div
                            className="bg-indigo-500 h-full rounded-full"
                            style={{
                              width: `${Math.min(
                                100,
                                Math.round((b.processed_rows / (b.total_rows || 1)) * 100)
                              )}%`,
                            }}
                          />
                        </div>
                      </td>

                      <td className="py-4 px-6 font-mono text-xs">
                        <span className="text-emerald-400 font-bold">{b.deliverable_count}</span>
                        <span className="text-slate-600"> / </span>
                        <span className="text-rose-400 font-bold">{b.undeliverable_count}</span>
                        <span className="text-slate-600"> / </span>
                        <span className="text-amber-400 font-bold">{b.risky_count}</span>
                      </td>

                      {/* Pre-Flight column */}
                      <td
                        className="py-4 px-6"
                        onClick={(e) => e.stopPropagation()}
                      >
                        {b.status === "completed" ? (
                          <Button
                            variant="outline"
                            size="sm"
                            disabled={isLoadingPreflight === b.job_id}
                            onClick={async () => {
                              setIsLoadingPreflight(b.job_id);
                              try {
                                const report = await getPreFlightReport(b.job_id);
                                setPreFlightReport(report);
                                setPreFlightJobId(b.job_id);
                                setPreFlightModalOpen(true);
                              } catch (err) {
                                console.error("Pre-flight failed:", err);
                              } finally {
                                setIsLoadingPreflight(null);
                              }
                            }}
                            className="text-xs text-violet-400 hover:text-violet-300 border-violet-500/30 bg-violet-950/20 gap-1"
                          >
                            {isLoadingPreflight === b.job_id ? (
                              <Loader2 className="w-3.5 h-3.5 animate-spin" />
                            ) : (
                              <Rocket className="w-3.5 h-3.5" />
                            )}
                            <span>Pre-Flight</span>
                          </Button>
                        ) : (
                          <span className="text-xs text-slate-700">—</span>
                        )}
                      </td>

                      {/* Download column */}
                      <td
                        className="py-4 px-6 text-right"
                        onClick={(e) => e.stopPropagation()}
                      >
                        {b.status === "completed" ? (
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={() => handlePresignedDownload(b.job_id)}
                            className="text-xs text-indigo-400 hover:text-indigo-300 border-indigo-500/30 bg-indigo-950/20"
                          >
                            <Download className="w-3.5 h-3.5 mr-1" />
                            <span>Presigned S3</span>
                          </Button>
                        ) : (
                          <span className="text-xs text-slate-600 italic">In progress</span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Campaign Pre-Flight Modal */}
      <PreFlightModal
        report={preFlightReport}
        open={preFlightModalOpen}
        onClose={() => setPreFlightModalOpen(false)}
      />
    </div>
  );
}
