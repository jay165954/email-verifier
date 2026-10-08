"use client";

import React, { useState, useEffect } from "react";
import Link from "next/link";
import {
  History,
  FileSpreadsheet,
  Mail,
  RefreshCw,
  Search,
  Download,
  ShieldAlert,
  ArrowRight,
  ExternalLink,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Modal } from "@/components/ui/modal";
import { EmptyState } from "@/components/ui/empty-state";
import { VerificationTable } from "@/components/verification-table";
import { VerificationDetailCard } from "@/components/verification-detail-card";
import { SingleVerificationResult, BulkJobState } from "@/lib/types";
import {
  getVerifications,
  getBulkJobs,
  getPresignedDownloadURL,
  reverifyRecord,
  verifyEmail,
} from "@/lib/api";

export default function HistoryPage() {
  const [activeTab, setActiveTab] = useState<"single" | "bulk">("single");
  const [verifications, setVerifications] = useState<SingleVerificationResult[]>([]);
  const [bulkJobs, setBulkJobs] = useState<BulkJobState[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [selectedRecord, setSelectedRecord] = useState<SingleVerificationResult | null>(null);

  const handleReverifyRecord = async (record: SingleVerificationResult) => {
    try {
      const updated = record.id
        ? await reverifyRecord(record.id)
        : await verifyEmail(record.email, undefined, true);
      setSelectedRecord(updated);
      await fetchHistory();
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : "Failed to reverify mailbox");
    }
  };

  const fetchHistory = async () => {
    setIsLoading(true);
    setError(null);

    try {
      const [verifResp, bulkResp] = await Promise.allSettled([
        getVerifications({ limit: 100 }),
        getBulkJobs(),
      ]);

      if (verifResp.status === "fulfilled") {
        setVerifications(verifResp.value.verifications || []);
      }
      if (bulkResp.status === "fulfilled") {
        setBulkJobs(bulkResp.value.jobs || []);
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to load audit history";
      setError(msg);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    fetchHistory();
  }, []);

  const handlePresignedDownload = async (jobId: string) => {
    try {
      const presigned = await getPresignedDownloadURL(jobId);
      if (presigned?.download_url) {
        const a = document.createElement("a");
        a.href = presigned.download_url;
        a.download = presigned.file_name || "verified_leads.csv";
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
      }
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : "Failed to obtain download URL");
    }
  };

  return (
    <div className="max-w-6xl mx-auto space-y-8">
      {/* Top Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold tracking-tight text-slate-100 flex items-center gap-2.5">
            <History className="w-8 h-8 text-indigo-400" />
            <span>Verification Audit History</span>
          </h1>
          <p className="text-slate-400 mt-1 text-sm">
            Search, filter, inspect, and export all single verification telemetry and bulk batch operations.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={fetchHistory}
            disabled={isLoading}
            className="text-xs"
          >
            <RefreshCw className={`w-3.5 h-3.5 mr-1.5 ${isLoading ? "animate-spin" : ""}`} />
            <span>Refresh Data</span>
          </Button>

          <Link href="/verify">
            <Button size="sm" className="text-xs bg-indigo-600 hover:bg-indigo-500">
              <Mail className="w-3.5 h-3.5 mr-1.5" />
              <span>New Single Check</span>
            </Button>
          </Link>
        </div>
      </div>

      {/* Main Mode Switcher: Single vs Bulk */}
      <div className="flex items-center gap-2 p-1.5 rounded-2xl bg-slate-950 border border-slate-800 w-fit">
        <button
          onClick={() => setActiveTab("single")}
          className={`flex items-center gap-2 px-5 py-2 rounded-xl text-xs font-bold uppercase tracking-wider transition ${
            activeTab === "single"
              ? "bg-indigo-600 text-white shadow-lg shadow-indigo-600/30"
              : "text-slate-400 hover:text-slate-200"
          }`}
        >
          <Mail className="w-4 h-4" />
          <span>Single Verifications ({verifications.length})</span>
        </button>

        <button
          onClick={() => setActiveTab("bulk")}
          className={`flex items-center gap-2 px-5 py-2 rounded-xl text-xs font-bold uppercase tracking-wider transition ${
            activeTab === "bulk"
              ? "bg-indigo-600 text-white shadow-lg shadow-indigo-600/30"
              : "text-slate-400 hover:text-slate-200"
          }`}
        >
          <FileSpreadsheet className="w-4 h-4" />
          <span>Bulk Batches ({bulkJobs.length})</span>
        </button>
      </div>

      {/* Tab 1: Single Verifications */}
      {activeTab === "single" && (
        <VerificationTable
          records={verifications}
          isLoading={isLoading}
          error={error}
          onRetry={fetchHistory}
          onInspect={(rec) => setSelectedRecord(rec)}
          onReverify={handleReverifyRecord}
          title="Single Verification Records"
          description="Detailed mailbox deliverability audits from RFC 5321 verification engine."
          showExport={true}
        />
      )}

      {/* Tab 2: Bulk Verification Batches */}
      {activeTab === "bulk" && (
        <Card className="border-slate-800/80 bg-slate-900/60 backdrop-blur-md">
          <CardHeader className="p-6 border-b border-slate-800/60">
            <CardTitle className="text-xl font-bold text-slate-100 flex items-center gap-2">
              <FileSpreadsheet className="w-5 h-5 text-indigo-400" />
              <span>Bulk Verification Batches ({bulkJobs.length})</span>
            </CardTitle>
            <CardDescription className="text-xs text-slate-400">
              CSV lists processed asynchronously with worker distribution and S3 storage.
            </CardDescription>
          </CardHeader>

          <CardContent className="p-0">
            {isLoading && (
              <div className="p-12 text-center text-slate-400 text-sm">
                <RefreshCw className="w-6 h-6 animate-spin mx-auto mb-2 text-indigo-400" />
                <span>Loading bulk batch history...</span>
              </div>
            )}

            {!isLoading && bulkJobs.length === 0 && (
              <EmptyState
                icon={FileSpreadsheet}
                title="No Bulk Batches Found"
                description="Upload your first CSV list on the Bulk page to verify thousands of mailboxes."
              />
            )}

            {!isLoading && bulkJobs.length > 0 && (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead className="bg-slate-950/70 text-slate-400 text-xs uppercase font-mono tracking-wider border-b border-slate-800/80">
                    <tr>
                      <th className="py-3 px-6">File Name</th>
                      <th className="py-3 px-6">Status</th>
                      <th className="py-3 px-6">Progress</th>
                      <th className="py-3 px-6">Deliverable / Undeliverable / Risky</th>
                      <th className="py-3 px-6 text-right">Action</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-800/60">
                    {bulkJobs.map((b) => (
                      <tr key={b.job_id} className="hover:bg-slate-800/40 transition">
                        <td className="py-4 px-6 font-mono text-xs font-semibold text-slate-200">
                          <div>{b.file_name}</div>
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

                        <td className="py-4 px-6 text-xs font-mono font-bold text-slate-200">
                          <div>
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

                        <td className="py-4 px-6 text-right">
                          {b.status === "completed" ? (
                            <Button
                              variant="outline"
                              size="sm"
                              onClick={() => handlePresignedDownload(b.job_id)}
                              className="text-xs text-indigo-400 hover:text-indigo-300 border-indigo-500/30 bg-indigo-950/20"
                            >
                              <Download className="w-3.5 h-3.5 mr-1" />
                              <span>Download S3</span>
                            </Button>
                          ) : (
                            <Link href="/bulk">
                              <Button variant="ghost" size="sm" className="text-xs text-slate-400">
                                View Monitor
                              </Button>
                            </Link>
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
      )}

      {/* Detail Modal */}
      {selectedRecord && (
        <Modal
          isOpen={Boolean(selectedRecord)}
          onClose={() => setSelectedRecord(null)}
          title="Mailbox Deliverability Audit"
          description={`Comprehensive 13-stage diagnostic check results for ${selectedRecord.email}`}
          className="max-w-3xl"
        >
          <VerificationDetailCard
            result={selectedRecord}
            onClose={() => setSelectedRecord(null)}
            onReverify={handleReverifyRecord}
          />
        </Modal>
      )}
    </div>
  );
}
