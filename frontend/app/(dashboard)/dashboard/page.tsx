"use client";

import React, { useState, useEffect } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { 
  CheckCircle2, 
  XCircle, 
  AlertTriangle, 
  HelpCircle, 
  Coins, 
  Activity, 
  Mail, 
  FileSpreadsheet, 
  ShieldCheck, 
  ArrowUpRight, 
  Clock, 
  Search, 
  ExternalLink,
  RefreshCw,
  Plus
} from "lucide-react";
import { StatCard } from "@/components/ui/stat-card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Modal } from "@/components/ui/modal";
import { EmptyState } from "@/components/ui/empty-state";
import { VerificationDetailCard } from "@/components/verification-detail-card";
import { SingleVerificationResult, BulkJobState, UserProfile } from "@/lib/types";
import { getMe, getVerifications, getBulkJobs, reverifyRecord, verifyEmail } from "@/lib/api";

export default function DashboardPage() {
  const router = useRouter();
  const [searchTerm, setSearchTerm] = useState("");
  const [selectedRecord, setSelectedRecord] = useState<SingleVerificationResult | null>(null);

  const [isLoading, setIsLoading] = useState(true);
  const [userProfile, setUserProfile] = useState<UserProfile | null>(null);
  const [recentVerifications, setRecentVerifications] = useState<SingleVerificationResult[]>([]);
  const [bulkJobs, setBulkJobs] = useState<BulkJobState[]>([]);

  const handleReverifyRecord = async (record: SingleVerificationResult) => {
    try {
      const updated = record.id
        ? await reverifyRecord(record.id)
        : await verifyEmail(record.email, undefined, true);
      setSelectedRecord(updated);
      await fetchDashboardData();
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : "Failed to reverify mailbox");
    }
  };

  const fetchDashboardData = async () => {
    setIsLoading(true);
    try {
      const [profileRes, verifRes, bulkRes] = await Promise.allSettled([
        getMe(),
        getVerifications({ limit: 10 }),
        getBulkJobs(),
      ]);

      if (profileRes.status === "fulfilled") {
        setUserProfile(profileRes.value);
      }
      if (verifRes.status === "fulfilled") {
        setRecentVerifications(verifRes.value.verifications || []);
      }
      if (bulkRes.status === "fulfilled") {
        setBulkJobs(bulkRes.value.jobs || []);
      }
    } catch (err) {
      console.error("Dashboard fetch error:", err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    fetchDashboardData();
  }, []);

  // Compute live aggregated metrics from verification telemetry
  const totalSingle = recentVerifications.length;
  const singleDeliverable = recentVerifications.filter((r) => r.status === "deliverable").length;
  const singleUndeliverable = recentVerifications.filter((r) => r.status === "undeliverable").length;
  const singleRisky = recentVerifications.filter((r) => r.status === "risky").length;
  const singleUnknown = recentVerifications.filter((r) => r.status === "unknown").length;

  const bulkDeliverable = bulkJobs.reduce((acc, j) => acc + (j.deliverable_count || 0), 0);
  const bulkUndeliverable = bulkJobs.reduce((acc, j) => acc + (j.undeliverable_count || 0), 0);
  const bulkRisky = bulkJobs.reduce((acc, j) => acc + (j.risky_count || 0), 0);
  const bulkUnknown = bulkJobs.reduce((acc, j) => acc + (j.unknown_count || 0), 0);
  const totalBulkProcessed = bulkJobs.reduce((acc, j) => acc + (j.processed_rows || 0), 0);

  const deliverableCount = singleDeliverable + bulkDeliverable;
  const undeliverableCount = singleUndeliverable + bulkUndeliverable;
  const riskyCount = singleRisky + bulkRisky;
  const unknownCount = singleUnknown + bulkUnknown;
  const totalVerifications = totalSingle + totalBulkProcessed;

  const deliverablePct = totalVerifications > 0 ? ((deliverableCount / totalVerifications) * 100).toFixed(1) : "0.0";
  const riskyPct = totalVerifications > 0 ? ((riskyCount / totalVerifications) * 100).toFixed(1) : "0.0";
  const undeliverablePct = totalVerifications > 0 ? ((undeliverableCount / totalVerifications) * 100).toFixed(1) : "0.0";
  const unknownPct = totalVerifications > 0 ? ((unknownCount / totalVerifications) * 100).toFixed(1) : "0.0";

  const creditsRemaining = userProfile?.credits !== undefined ? userProfile.credits : 24950;

  const filteredRecords = recentVerifications.filter((r) =>
    r.email.toLowerCase().includes(searchTerm.toLowerCase()) ||
    (r.domain && r.domain.toLowerCase().includes(searchTerm.toLowerCase()))
  );

  return (
    <div className="space-y-8">
      {/* Top Banner / Welcome */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 p-6 rounded-3xl bg-gradient-to-r from-blue-950/40 via-indigo-950/30 to-purple-950/40 border border-indigo-500/20 backdrop-blur-md">
        <div>
          <h2 className="text-2xl font-extrabold text-white tracking-tight">
            Email Deliverability Console
          </h2>
          <p className="text-sm text-slate-400 mt-1">
            Real-time mailbox health monitoring, MX priority routing, and bounce prevention.
          </p>
        </div>

        <div className="flex items-center space-x-3">
          <Link href="/verify">
            <Button size="md" className="shadow-lg shadow-indigo-600/20">
              <Mail className="w-4 h-4 mr-2" />
              <span>Verify Single Email</span>
            </Button>
          </Link>
          <Link href="/bulk">
            <Button variant="secondary" size="md">
              <FileSpreadsheet className="w-4 h-4 mr-2" />
              <span>Upload List</span>
            </Button>
          </Link>
          <Button
            variant="ghost"
            size="md"
            onClick={fetchDashboardData}
            disabled={isLoading}
            className="text-slate-400 hover:text-white"
          >
            <RefreshCw className={`w-4 h-4 ${isLoading ? "animate-spin" : ""}`} />
          </Button>
        </div>
      </div>

      {/* Required Core Metric Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6 gap-4">
        <StatCard
          title="Total Verifications"
          value={totalVerifications.toLocaleString()}
          subtitle="All time requests"
          icon={Activity}
          colorScheme="blue"
        />
        <StatCard
          title="Deliverable"
          value={deliverableCount.toLocaleString()}
          subtitle={`${deliverablePct}% Valid rate`}
          icon={CheckCircle2}
          colorScheme="emerald"
        />
        <StatCard
          title="Undeliverable"
          value={undeliverableCount.toLocaleString()}
          subtitle="Prevented bounces"
          icon={XCircle}
          colorScheme="rose"
        />
        <StatCard
          title="Risky"
          value={riskyCount.toLocaleString()}
          subtitle="Role & Catch-all"
          icon={AlertTriangle}
          colorScheme="amber"
        />
        <StatCard
          title="Unknown"
          value={unknownCount.toLocaleString()}
          subtitle="Inconclusive probes"
          icon={HelpCircle}
          colorScheme="slate"
        />
        <StatCard
          title="Credits Remaining"
          value={creditsRemaining.toLocaleString()}
          subtitle="Auto top-up active"
          icon={Coins}
          colorScheme="purple"
        />
      </div>

      {/* Deliverability Quality Visual Breakdown */}
      <Card>
        <CardHeader className="flex flex-row items-center justify-between pb-3">
          <div>
            <CardTitle>List Quality & Risk Distribution</CardTitle>
            <CardDescription>
              Aggregated deliverability ratio calculated across active verification pipelines.
            </CardDescription>
          </div>
          <div className="text-right">
            <span className="text-xl font-bold font-mono text-emerald-400">
              {totalVerifications > 0
                ? `${deliverablePct}%`
                : "100.0%"}
            </span>
            <p className="text-xs text-slate-500">Bounce Protection Index</p>
          </div>
        </CardHeader>
        <CardContent>
          <div className="space-y-3">
            {/* Multi-segment Progress Bar */}
            <div className="h-4 w-full rounded-full bg-slate-800 flex overflow-hidden p-0.5 space-x-0.5">
              <div
                style={{ width: `${totalVerifications > 0 ? (deliverableCount / totalVerifications) * 100 : 0}%` }}
                className="bg-emerald-500 rounded-l-full h-full transition-all"
                title={`Deliverable: ${deliverablePct}%`}
              />
              <div
                style={{ width: `${totalVerifications > 0 ? (riskyCount / totalVerifications) * 100 : 0}%` }}
                className="bg-amber-500 h-full transition-all"
                title={`Risky: ${riskyPct}%`}
              />
              <div
                style={{ width: `${totalVerifications > 0 ? (undeliverableCount / totalVerifications) * 100 : 0}%` }}
                className="bg-rose-500 h-full transition-all"
                title={`Undeliverable: ${undeliverablePct}%`}
              />
              <div
                style={{ width: `${totalVerifications > 0 ? (unknownCount / totalVerifications) * 100 : 0}%` }}
                className="bg-slate-500 rounded-r-full h-full transition-all"
                title={`Unknown: ${unknownPct}%`}
              />
            </div>

            {/* Legend */}
            <div className="flex flex-wrap items-center justify-between text-xs text-slate-400 pt-2 gap-4">
              <div className="flex items-center space-x-2">
                <span className="w-3 h-3 rounded bg-emerald-500" />
                <span>Deliverable ({deliverablePct}%)</span>
              </div>
              <div className="flex items-center space-x-2">
                <span className="w-3 h-3 rounded bg-amber-500" />
                <span>Risky / Catch-All ({riskyPct}%)</span>
              </div>
              <div className="flex items-center space-x-2">
                <span className="w-3 h-3 rounded bg-rose-500" />
                <span>Undeliverable ({undeliverablePct}%)</span>
              </div>
              <div className="flex items-center space-x-2">
                <span className="w-3 h-3 rounded bg-slate-500" />
                <span>Unknown / Inconclusive ({unknownPct}%)</span>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Active Bulk Verification Queues */}
      {bulkJobs.length > 0 && (
        <Card className="border-indigo-500/20">
          <CardHeader className="flex flex-row items-center justify-between pb-3">
            <div>
              <CardTitle>Bulk Verification Batches &amp; Queues</CardTitle>
              <CardDescription>
                Live Redis worker telemetry for asynchronous CSV verification jobs.
              </CardDescription>
            </div>
            <Link href="/bulk">
              <Button variant="outline" size="sm">
                <span>Upload New List</span>
                <ArrowUpRight className="w-3.5 h-3.5 ml-1" />
              </Button>
            </Link>
          </CardHeader>
          <CardContent className="space-y-4">
            {bulkJobs.slice(0, 3).map((bJob) => (
              <div
                key={bJob.job_id}
                className="p-4 rounded-2xl bg-slate-950/60 border border-slate-800/80 space-y-3"
              >
                <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
                  <div className="flex items-center space-x-3">
                    <div className="p-2 rounded-xl bg-indigo-500/10 text-indigo-400 border border-indigo-500/20">
                      <FileSpreadsheet className="w-4 h-4" />
                    </div>
                    <div>
                      <h4 className="font-bold text-slate-200 text-sm font-mono">{bJob.file_name}</h4>
                      <p className="text-xs text-slate-400 font-mono">
                        {bJob.processed_rows.toLocaleString()} / {bJob.total_rows.toLocaleString()} emails processed
                      </p>
                    </div>
                  </div>
                  <div className="flex items-center space-x-3">
                    <Badge variant={(bJob.status as any) || "default"}>{bJob.status}</Badge>
                    <span className="font-mono font-bold text-indigo-400 text-sm">
                      {Math.round(bJob.progress_percentage || 0)}%
                    </span>
                    <Link href="/bulk">
                      <Button variant="ghost" size="sm" className="text-xs text-indigo-400 hover:text-indigo-300">
                        View Progress
                      </Button>
                    </Link>
                  </div>
                </div>

                <div className="w-full h-2 rounded-full bg-slate-800 overflow-hidden">
                  <div
                    className={`h-full rounded-full transition-all duration-300 ${
                      bJob.status === "completed"
                        ? "bg-emerald-500"
                        : bJob.status === "cancelled"
                        ? "bg-amber-500"
                        : "bg-gradient-to-r from-blue-500 to-indigo-500"
                    }`}
                    style={{ width: `${Math.max(2, bJob.progress_percentage || 0)}%` }}
                  />
                </div>

                <div className="flex flex-wrap items-center justify-between text-xs text-slate-400 font-mono pt-1">
                  <span className="text-emerald-400">Deliverable: {bJob.deliverable_count}</span>
                  <span className="text-amber-400">Risky: {bJob.risky_count}</span>
                  <span className="text-rose-400">Undeliverable: {bJob.undeliverable_count}</span>
                  <span className="text-slate-400">Unknown: {bJob.unknown_count}</span>
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
      )}

      {/* Recent Verification Activity */}
      <Card>
        <CardHeader className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
          <div>
            <CardTitle>Recent Verification Activity</CardTitle>
            <CardDescription>
              Live stream of individual mailbox verification events.
            </CardDescription>
          </div>

          <div className="flex items-center space-x-3">
            <div className="relative">
              <Search className="w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <input
                type="text"
                value={searchTerm}
                onChange={(e) => setSearchTerm(e.target.value)}
                placeholder="Filter by email or domain..."
                className="bg-slate-950/80 border border-slate-800 rounded-xl pl-9 pr-3 py-1.5 text-xs text-slate-200 placeholder-slate-500 focus:outline-none focus:ring-1 focus:ring-indigo-500 w-52 sm:w-64"
              />
            </div>
            <Link href="/history">
              <Button variant="outline" size="sm">
                <span>View Full History</span>
                <ArrowUpRight className="w-3.5 h-3.5 ml-1" />
              </Button>
            </Link>
          </div>
        </CardHeader>

        <CardContent className="p-0">
          {isLoading && (
            <div className="p-12 text-center text-slate-400 text-sm">
              <RefreshCw className="w-6 h-6 animate-spin mx-auto mb-2 text-indigo-400" />
              <span>Loading telemetry activity...</span>
            </div>
          )}

          {!isLoading && recentVerifications.length === 0 && (
            <EmptyState
              icon={Mail}
              title="No Verifications Yet"
              description="Verify your first single email address or upload a CSV to see live deliverability stats."
              actionLabel="Verify an Email"
              onAction={() => router.push("/verify")}
            />
          )}

          {!isLoading && filteredRecords.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="bg-slate-950/60 text-slate-400 text-xs uppercase font-mono tracking-wider border-b border-slate-800/80">
                  <tr>
                    <th className="py-3.5 px-6">Email Address</th>
                    <th className="py-3.5 px-6">Status</th>
                    <th className="py-3.5 px-6">Score</th>
                    <th className="py-3.5 px-6">Freshness</th>
                    <th className="py-3.5 px-6">Provider</th>
                    <th className="py-3.5 px-6">Latency</th>
                    <th className="py-3.5 px-6 text-right">Action</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/60 font-sans">
                  {filteredRecords.map((record, idx) => (
                    <tr
                      key={record.id || `${record.email}_${idx}`}
                      className="hover:bg-slate-900/80 transition group"
                    >
                      <td className="py-4 px-6 font-medium text-slate-200">
                        <div className="flex items-center space-x-2">
                          <span className="font-mono text-xs">{record.email}</span>
                          {record.is_cached && (
                            <span className="text-[10px] px-1.5 py-0.2 rounded font-mono font-bold bg-indigo-500/10 text-indigo-400 border border-indigo-500/20">
                              Cached
                            </span>
                          )}
                        </div>
                        {record.reason && (
                          <div className="text-[11px] text-slate-500 truncate max-w-xs mt-0.5">
                            {record.reason}
                          </div>
                        )}
                      </td>
                      <td className="py-4 px-6">
                        <Badge variant={record.status as any}>{record.status}</Badge>
                      </td>
                      <td className="py-4 px-6 font-mono font-bold">
                        <span
                          className={
                            record.score >= 80
                              ? "text-emerald-400"
                              : record.score >= 50
                              ? "text-amber-400"
                              : "text-rose-400"
                          }
                        >
                          {record.score}/100
                        </span>
                      </td>
                      <td className="py-4 px-6">
                        <span
                          className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-mono font-semibold border ${
                            record.freshness === "fresh" || !record.freshness
                              ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                              : record.freshness === "aging"
                              ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                              : "bg-rose-500/10 text-rose-400 border-rose-500/30"
                          }`}
                        >
                          {record.freshness || "fresh"} • {record.freshness_age_days ?? 0}d
                        </span>
                      </td>
                      <td className="py-4 px-6 text-slate-400 text-xs">
                        {record.provider || "Standard"}
                      </td>
                      <td className="py-4 px-6 text-slate-400 text-xs font-mono">
                        <div className="flex items-center space-x-1">
                          <Clock className="w-3 h-3 text-slate-500" />
                          <span>{Math.round((record.verification_duration || 0) * 1000)}ms</span>
                        </div>
                      </td>
                      <td className="py-4 px-6 text-right">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => setSelectedRecord(record)}
                          className="text-xs text-indigo-400 hover:text-indigo-300"
                        >
                          Inspect
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Diagnostics Inspect Modal */}
      {selectedRecord && (
        <Modal
          isOpen={Boolean(selectedRecord)}
          onClose={() => setSelectedRecord(null)}
          title="Verification Diagnostic Report"
          description={`Comprehensive deliverability telemetry for ${selectedRecord.email}`}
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
