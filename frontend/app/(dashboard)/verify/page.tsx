"use client";

import React, { useState, useEffect } from "react";
import Link from "next/link";
import {
  Mail,
  Search,
  CheckCircle2,
  XCircle,
  AlertTriangle,
  HelpCircle,
  Server,
  ShieldCheck,
  ShieldAlert,
  Clock,
  Copy,
  Check,
  RotateCcw,
  Loader2,
  ArrowRight,
  ExternalLink,
  Coins,
  History,
  Zap,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { VerificationDetailCard } from "@/components/verification-detail-card";
import { VerificationTable } from "@/components/verification-table";
import { SingleVerificationResult } from "@/lib/types";
import { verifyEmail, getVerifications, APIError } from "@/lib/api";

const PIPELINE_STAGES = [
  "Normalizing recipient mailbox & syntax analysis...",
  "Querying authoritative DNS & MX records...",
  "Establishing controlled RFC 5321 SMTP handshake...",
  "Evaluating randomized catch-all behavior...",
  "Computing deterministic multi-signal risk index...",
];

export default function SingleVerifyPage() {
  const [emailInput, setEmailInput] = useState("");
  const [forceReverify, setForceReverify] = useState(false);
  const [loading, setLoading] = useState(false);
  const [loadingStage, setLoadingStage] = useState(0);
  const [result, setResult] = useState<SingleVerificationResult | null>(null);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [recentVerifications, setRecentVerifications] = useState<SingleVerificationResult[]>([]);
  const [isLoadingHistory, setIsLoadingHistory] = useState(false);

  // Fetch recent single verification history from real API
  const fetchRecentHistory = async () => {
    setIsLoadingHistory(true);
    try {
      const data = await getVerifications({ limit: 5 });
      setRecentVerifications(data.verifications || []);
    } catch {
      // Soft fail for recent history preview
    } finally {
      setIsLoadingHistory(false);
    }
  };

  useEffect(() => {
    fetchRecentHistory();
  }, []);

  // Multi-stage progress indicator animation during verification
  useEffect(() => {
    if (!loading) {
      setLoadingStage(0);
      return;
    }

    const interval = setInterval(() => {
      setLoadingStage((prev) => (prev < PIPELINE_STAGES.length - 1 ? prev + 1 : prev));
    }, 450);

    return () => clearInterval(interval);
  }, [loading]);

  const sampleEmails = [
    "alex.morgan@acmeenterprise.com",
    "burner.temp@mailinator.com",
    "support@solardistributions.co.uk",
    "billing@financegroup.io",
  ];

  const handleVerify = async (e: React.FormEvent) => {
    e.preventDefault();
    const cleanEmail = emailInput.trim().toLowerCase();
    if (!cleanEmail) return;

    setLoading(true);
    setErrorMessage(null);
    setResult(null);

    try {
      const response = await verifyEmail(cleanEmail, undefined, forceReverify);
      setResult(response);
      // Refresh recent list
      fetchRecentHistory();
    } catch (err: unknown) {
      if (err instanceof APIError) {
        setErrorMessage(err.message);
      } else if (err instanceof Error) {
        setErrorMessage(err.message);
      } else {
        setErrorMessage("An unexpected verification error occurred. Please try again.");
      }
    } finally {
      setLoading(false);
    }
  };

  const handleReverifyRecord = async (rec: SingleVerificationResult) => {
    setLoading(true);
    setErrorMessage(null);
    setEmailInput(rec.email);
    try {
      const response = await verifyEmail(rec.email, undefined, true);
      setResult(response);
      fetchRecentHistory();
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to reverify mailbox";
      setErrorMessage(msg);
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="max-w-5xl mx-auto space-y-8">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold tracking-tight text-slate-100 flex items-center gap-2.5">
            <Mail className="w-8 h-8 text-indigo-400" />
            <span>Single Email Verification</span>
          </h1>
          <p className="text-slate-400 mt-1 text-sm">
            Execute real-time RFC 5321 deliverability testing with controlled SMTP and deterministic risk scoring.
          </p>
        </div>

        <Link href="/history">
          <Button variant="outline" size="sm" className="text-xs">
            <History className="w-4 h-4 mr-1.5 text-indigo-400" />
            <span>View Full Audit History</span>
          </Button>
        </Link>
      </div>

      {/* Verification Input Card */}
      <Card className="border-indigo-500/30 bg-slate-900/80 backdrop-blur-md shadow-xl shadow-indigo-500/5">
        <CardContent className="p-6">
          <form onSubmit={handleVerify} className="space-y-4">
            <div className="flex flex-col sm:flex-row gap-3">
              <div className="relative flex-1">
                <div className="absolute inset-y-0 left-0 pl-3.5 flex items-center pointer-events-none text-slate-500">
                  <Mail className="h-5 w-5" />
                </div>
                <input
                  type="email"
                  required
                  value={emailInput}
                  onChange={(e) => {
                    setEmailInput(e.target.value);
                    if (errorMessage) setErrorMessage(null);
                  }}
                  placeholder="Enter email address (e.g. sarah.connor@acme.com)..."
                  className="bg-slate-950 border border-slate-700/80 block w-full pl-11 pr-4 py-3 rounded-xl text-slate-100 placeholder-slate-500 focus:outline-none focus:ring-2 focus:ring-indigo-500 text-sm font-mono transition"
                />
              </div>

              <Button
                type="submit"
                disabled={loading || !emailInput.trim()}
                className="px-6 py-3 h-auto bg-indigo-600 hover:bg-indigo-500 text-white font-semibold shadow-lg shadow-indigo-600/30"
              >
                {loading ? (
                  <>
                    <Loader2 className="w-4 h-4 mr-2 animate-spin" />
                    <span>Verifying...</span>
                  </>
                ) : (
                  <>
                    <Search className="w-4 h-4 mr-2" />
                    <span>Verify Mailbox</span>
                  </>
                )}
              </Button>
            </div>

            {/* Smart Cache & Force Reverification Control */}
            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2 pt-1 border-t border-slate-800/60 text-xs">
              {/* Quick Sample Clickers */}
              <div className="flex items-center gap-2 text-slate-400 flex-wrap">
                <span className="font-semibold text-slate-500">Try Sample:</span>
                {sampleEmails.map((sample) => (
                  <button
                    key={sample}
                    type="button"
                    onClick={() => setEmailInput(sample)}
                    className="text-slate-400 hover:text-indigo-400 transition bg-slate-950/80 px-2 py-0.5 rounded-md border border-slate-800 font-mono text-[11px]"
                  >
                    {sample}
                  </button>
                ))}
              </div>

              {/* Force Reverification Checkbox */}
              <label className="flex items-center gap-2 cursor-pointer select-none text-slate-400 hover:text-slate-200 transition">
                <input
                  type="checkbox"
                  checked={forceReverify}
                  onChange={(e) => setForceReverify(e.target.checked)}
                  className="w-4 h-4 rounded border-slate-700 bg-slate-950 text-indigo-600 focus:ring-indigo-500 rounded"
                />
                <span className="font-medium text-[11px]">
                  Force fresh reverification (bypasses 7-day cache, costs 1 credit)
                </span>
              </label>
            </div>
          </form>

          {/* Loading Animation Stages */}
          {loading && (
            <div className="mt-6 p-4 rounded-xl bg-slate-950/60 border border-indigo-500/20 space-y-3 animate-in fade-in-0">
              <div className="flex items-center justify-between text-xs text-indigo-400 font-semibold">
                <span className="flex items-center gap-2">
                  <Loader2 className="w-4 h-4 animate-spin" />
                  <span>Pipeline Execution Active</span>
                </span>
                <span className="font-mono">
                  Stage {loadingStage + 1} of {PIPELINE_STAGES.length}
                </span>
              </div>
              <div className="w-full bg-slate-800 h-1.5 rounded-full overflow-hidden">
                <div
                  className="bg-indigo-500 h-full rounded-full transition-all duration-300"
                  style={{ width: `${((loadingStage + 1) / PIPELINE_STAGES.length) * 100}%` }}
                />
              </div>
              <p className="text-xs text-slate-300 font-mono italic">
                {PIPELINE_STAGES[loadingStage]}
              </p>
            </div>
          )}

          {/* Error Banner */}
          {errorMessage && (
            <div className="mt-4 p-4 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 flex items-start gap-3">
              <ShieldAlert className="w-5 h-5 text-rose-400 flex-shrink-0 mt-0.5" />
              <div className="text-xs space-y-1">
                <div className="font-bold text-rose-200">Verification Request Failed</div>
                <div>{errorMessage}</div>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Real Verification Outcome Result */}
      {result && (
        <div className="space-y-4 animate-in fade-in-0 slide-in-from-bottom-2 duration-300">
          <div className="flex items-center justify-between">
            <h2 className="text-lg font-bold text-slate-100 flex items-center gap-2">
              <CheckCircle2 className="w-5 h-5 text-emerald-400" />
              <span>Diagnostic Verification Result</span>
            </h2>

            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setResult(null);
                setEmailInput("");
              }}
              className="text-xs"
            >
              <RotateCcw className="w-3.5 h-3.5 mr-1 text-slate-400" />
              Verify Another
            </Button>
          </div>

          <VerificationDetailCard
            result={result}
            onReverify={handleReverifyRecord}
          />
        </div>
      )}

      {/* Recent Verifications Audit Table */}
      {!loading && (
        <div className="pt-4">
          <VerificationTable
            records={recentVerifications}
            isLoading={isLoadingHistory}
            onReverify={handleReverifyRecord}
            title="Recent Single Verifications"
            description="Your latest mailbox deliverability inspections with live freshness tracking."
            showExport={true}
          />
        </div>
      )}
    </div>
  );
}
