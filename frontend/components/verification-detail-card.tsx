"use client";

import React, { useState } from "react";
import Link from "next/link";
import {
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
  Globe,
  Tag,
  Mail,
  Zap,
  Layers,
  FileSpreadsheet,
  RotateCcw,
  AlertOctagon,
  Calendar,
  ArrowRightLeft,
} from "lucide-react";
import { SingleVerificationResult, FreshnessState } from "@/lib/types";
import { Button } from "@/components/ui/button";
import { exportToCSV, reverifyRecord } from "@/lib/api";

interface VerificationDetailCardProps {
  result: SingleVerificationResult;
  onClose?: () => void;
  onReverify?: (record: SingleVerificationResult) => Promise<void> | void;
}

export function VerificationDetailCard({
  result: initialResult,
  onClose,
  onReverify,
}: VerificationDetailCardProps) {
  const [result, setResult] = useState<SingleVerificationResult>(initialResult);
  const [copied, setCopied] = useState(false);
  const [isReverifying, setIsReverifying] = useState(false);
  const [reverifyMessage, setReverifyMessage] = useState<string | null>(null);

  // Compute freshness details
  const getFreshness = () => {
    let state: FreshnessState = result.freshness || "fresh";
    let days = result.freshness_age_days;

    if (!result.freshness || days === undefined) {
      if (!result.verified_at) {
        return {
          state: "stale" as FreshnessState,
          days: 999,
          label: "Unknown Date (Stale)",
          warning: "Verification timestamp missing. Reverification required.",
        };
      }
      const ms = Date.now() - new Date(result.verified_at).getTime();
      days = Math.max(0, Math.floor(ms / (1000 * 60 * 60 * 24)));
      if (days <= 7) state = "fresh";
      else if (days <= 30) state = "aging";
      else state = "stale";
    }

    return {
      state,
      days: days ?? 0,
      label: result.freshness_label || `${state.toUpperCase()} • ${days}d old`,
      warning: result.staleness_warning,
      notice: result.accuracy_notice,
    };
  };

  const fresh = getFreshness();

  const handleCopyJSON = () => {
    navigator.clipboard.writeText(JSON.stringify(result, null, 2));
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const handleExportCSV = () => {
    exportToCSV(`verification_${result.email}_${Date.now()}.csv`, [
      {
        email: result.email,
        status: result.status,
        score: result.score,
        risk_level: result.risk_level,
        freshness: fresh.state,
        freshness_age_days: fresh.days,
        domain: result.domain,
        provider: result.provider,
        is_disposable: result.is_disposable,
        is_role: result.is_role,
        is_catch_all: result.is_catch_all,
        reason: result.reason,
        verified_at: result.verified_at,
        verification_duration_ms: Math.round(result.verification_duration * 1000),
      },
    ]);
  };

  const handleReverify = async () => {
    setIsReverifying(true);
    setReverifyMessage(null);
    try {
      if (onReverify) {
        await onReverify(result);
      } else if (result.id) {
        const updated = await reverifyRecord(result.id);
        setResult(updated);
        setReverifyMessage("Mailbox reverified! Fresh live telemetry updated.");
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to reverify mailbox";
      setReverifyMessage(`Reverification error: ${msg}`);
    } finally {
      setIsReverifying(false);
    }
  };

  const getStatusBadge = () => {
    switch (result.status) {
      case "deliverable":
        return (
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-400 font-bold text-sm">
            <CheckCircle2 className="w-4 h-4 text-emerald-400" />
            <span>Deliverable Mailbox</span>
          </div>
        );
      case "undeliverable":
        return (
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-400 font-bold text-sm">
            <XCircle className="w-4 h-4 text-rose-400" />
            <span>Undeliverable Mailbox</span>
          </div>
        );
      case "risky":
        return (
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-amber-400 font-bold text-sm">
            <AlertTriangle className="w-4 h-4 text-amber-400" />
            <span>Risky Recipient</span>
          </div>
        );
      case "unknown":
      default:
        return (
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-xl bg-slate-500/10 border border-slate-500/30 text-slate-300 font-bold text-sm">
            <HelpCircle className="w-4 h-4 text-slate-400" />
            <span>Unknown / Inconclusive</span>
          </div>
        );
    }
  };

  const getCheckStatusPill = (status: string) => {
    const s = (status || "").toLowerCase();
    if (s === "pass" || s === "passed") {
      return (
        <span className="inline-flex items-center gap-1 text-[11px] font-bold text-emerald-400 bg-emerald-500/10 px-2 py-0.5 rounded-md border border-emerald-500/20">
          <CheckCircle2 className="w-3 h-3" /> Pass
        </span>
      );
    }
    if (s === "fail" || s === "failed") {
      return (
        <span className="inline-flex items-center gap-1 text-[11px] font-bold text-rose-400 bg-rose-500/10 px-2 py-0.5 rounded-md border border-rose-500/20">
          <XCircle className="w-3 h-3" /> Fail
        </span>
      );
    }
    if (s === "warn" || s === "warning") {
      return (
        <span className="inline-flex items-center gap-1 text-[11px] font-bold text-amber-400 bg-amber-500/10 px-2 py-0.5 rounded-md border border-amber-500/20">
          <AlertTriangle className="w-3 h-3" /> Warning
        </span>
      );
    }
    return (
      <span className="inline-flex items-center gap-1 text-[11px] font-bold text-slate-400 bg-slate-800 px-2 py-0.5 rounded-md">
        Skipped
      </span>
    );
  };

  return (
    <div className="space-y-6">
      {/* Top Header Card */}
      <div className="p-6 rounded-2xl bg-slate-950/80 border border-slate-800/80 flex flex-col md:flex-row md:items-center justify-between gap-4">
        <div>
          <div className="flex items-center gap-2 flex-wrap">
            {getStatusBadge()}
            <span
              className={`px-3 py-1 rounded-xl text-xs font-bold font-mono uppercase tracking-wider border ${
                result.risk_level === "low"
                  ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                  : result.risk_level === "medium"
                  ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                  : "bg-rose-500/10 text-rose-400 border-rose-500/30"
              }`}
            >
              {result.risk_level} Risk
            </span>

            {/* Freshness Badge */}
            <span
              className={`px-3 py-1 rounded-xl text-xs font-bold font-mono uppercase tracking-wider border ${
                fresh.state === "fresh"
                  ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                  : fresh.state === "aging"
                  ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                  : "bg-rose-500/10 text-rose-400 border-rose-500/30"
              }`}
            >
              {fresh.state} ({fresh.days}d)
            </span>
          </div>

          <h3 className="text-xl sm:text-2xl font-mono font-bold text-slate-100 mt-2 break-all">
            {result.email}
          </h3>

          <p className="text-xs text-slate-400 mt-1 flex items-center gap-2 flex-wrap">
            <Clock className="w-3.5 h-3.5 text-slate-500" />
            <span>Verified: {result.verified_at ? new Date(result.verified_at).toLocaleString() : "Just now"}</span>
            <span>•</span>
            <span>Latency: {Math.round(result.verification_duration * 1000)} ms</span>
            {result.is_cached && (
              <>
                <span>•</span>
                <span className="text-indigo-400 font-mono font-semibold">
                  Cached (0 credits deducted)
                </span>
              </>
            )}
          </p>
        </div>

        {/* Big Deliverability Score Gauge & Reverify Action */}
        <div className="flex flex-col sm:flex-row items-start sm:items-center gap-4 self-start md:self-auto">
          <div className="flex items-center gap-4 bg-slate-900/80 p-4 rounded-xl border border-slate-800">
            <div className="text-right">
              <div className="text-[11px] text-slate-400 uppercase tracking-wider font-semibold">
                Quality Score
              </div>
              <div
                className={`text-3xl font-extrabold font-mono ${
                  result.score >= 80
                    ? "text-emerald-400"
                    : result.score >= 50
                    ? "text-amber-400"
                    : "text-rose-400"
                }`}
              >
                {result.score}
                <span className="text-xs text-slate-500 font-sans font-normal">/100</span>
              </div>
            </div>
            <div
              className={`w-12 h-12 rounded-xl flex items-center justify-center font-bold text-lg border ${
                result.score >= 80
                  ? "bg-emerald-500/10 border-emerald-500/30 text-emerald-400"
                  : result.score >= 50
                  ? "bg-amber-500/10 border-amber-500/30 text-amber-400"
                  : "bg-rose-500/10 border-rose-500/30 text-rose-400"
              }`}
            >
              <ShieldCheck className="w-6 h-6" />
            </div>
          </div>

          <Button
            onClick={handleReverify}
            disabled={isReverifying}
            className="bg-indigo-600 hover:bg-indigo-500 text-white font-semibold text-xs shadow-md shadow-indigo-600/30 h-10 px-4"
          >
            <RotateCcw className={`w-3.5 h-3.5 mr-1.5 ${isReverifying ? "animate-spin" : ""}`} />
            <span>{isReverifying ? "Reverifying..." : "Reverify Mailbox"}</span>
          </Button>
        </div>
      </div>

      {/* Reverification Feedback Banner */}
      {reverifyMessage && (
        <div className="p-3.5 rounded-xl bg-indigo-500/10 border border-indigo-500/30 text-indigo-300 text-xs flex items-center gap-2">
          <CheckCircle2 className="w-4 h-4 text-indigo-400 flex-shrink-0" />
          <span>{reverifyMessage}</span>
        </div>
      )}

      {/* Historical Change Detected Card (CRITICAL REQUIREMENT: Show Previous, Current, Detected at) */}
      {result.change_detection?.has_changed && (
        <div className="p-4 rounded-xl bg-indigo-500/10 border border-indigo-500/30 space-y-3">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2 font-bold text-indigo-200 text-sm">
              <ArrowRightLeft className="w-4 h-4 text-indigo-400" />
              <span>Historical Verification Change Detected</span>
            </div>
            <span className="text-[10px] font-semibold bg-indigo-500/20 text-indigo-300 border border-indigo-500/40 px-2 py-0.5 rounded-full">
              Status Transition
            </span>
          </div>

          {/* Standard Required Format verbatim */}
          <div className="p-3 rounded-lg bg-slate-950/80 border border-slate-800 text-xs font-mono space-y-1">
            <div className="text-slate-300">
              Previous verification: <strong className="text-amber-400 capitalize">{result.change_detection.previous_status || "Unknown"}</strong>
            </div>
            <div className="text-slate-300">
              Current verification: <strong className={result.status === "deliverable" ? "text-emerald-400 capitalize" : "text-rose-400 capitalize"}>{result.change_detection.current_status}</strong>
            </div>
            <div className="text-slate-400 text-[11px]">
              Detected at: {new Date(result.change_detection.current_verified_at || result.verified_at).toISOString()}
            </div>
          </div>

          {/* Factual Diagnostics (Never invent reasons) */}
          {result.change_detection.changes && result.change_detection.changes.length > 0 && (
            <div className="space-y-1.5 pt-1">
              <span className="text-[10px] font-semibold text-slate-400 uppercase tracking-wider block">
                Observed Telemetry Transitions (Grounded Facts)
              </span>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 text-xs">
                {result.change_detection.changes.map((chg, idx) => (
                  <div key={idx} className="p-2 rounded bg-slate-900/60 border border-slate-800 space-y-0.5">
                    <span className="text-[10px] text-slate-500 uppercase font-semibold block">
                      {chg.field_name.replace("_", " ")}
                    </span>
                    <div className="flex items-center gap-1.5 font-mono text-[11px]">
                      <span className="text-rose-400 line-through truncate max-w-[120px]">
                        {chg.previous_value || "(none)"}
                      </span>
                      <span className="text-slate-500">&rarr;</span>
                      <span className="text-emerald-400 font-semibold truncate max-w-[120px]">
                        {chg.current_value}
                      </span>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}

      {/* Staleness Warning Banner (CRITICAL REQUIREMENT: Do not imply old verification is still accurate) */}
      {fresh.state === "stale" && (
        <div className="p-4 rounded-xl bg-rose-500/10 border border-rose-500/30 text-rose-300 space-y-2">
          <div className="flex items-center gap-2 font-bold text-rose-200 text-sm">
            <AlertOctagon className="w-5 h-5 text-rose-400 flex-shrink-0" />
            <span>Stale Verification Warning ({fresh.days} Days Old)</span>
          </div>
          <p className="text-xs leading-relaxed text-rose-300">
            {fresh.warning || "This verification record exceeds the 30-day freshness window. Do not assume this historical result is still accurate. Mailboxes can be closed, abandoned, or repurposed by domain administrators."}
          </p>
          <div className="flex items-center justify-between pt-1">
            <span className="text-[11px] text-rose-400 font-mono italic">
              Verification freshness threshold: 30 days
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={isReverifying}
              onClick={handleReverify}
              className="text-xs border-rose-500/40 text-rose-200 hover:bg-rose-500/20 h-7"
            >
              <RotateCcw className="w-3 h-3 mr-1" />
              Reverify Now
            </Button>
          </div>
        </div>
      )}

      {/* Aging Advisory Banner */}
      {fresh.state === "aging" && (
        <div className="p-4 rounded-xl bg-amber-500/10 border border-amber-500/30 text-amber-300 space-y-1">
          <div className="flex items-center gap-2 font-bold text-amber-200 text-sm">
            <AlertTriangle className="w-4 h-4 text-amber-400 flex-shrink-0" />
            <span>Aging Verification Advisory ({fresh.days} Days Old)</span>
          </div>
          <p className="text-xs leading-relaxed text-amber-300">
            {fresh.warning || "Verification is between 8 and 30 days old. Deliverability status may have evolved since last checked. Reverification is recommended before large marketing campaigns."}
          </p>
        </div>
      )}

      {/* Zero-Credit Smart Cache Replay Notice */}
      {result.is_cached && (
        <div className="p-3.5 rounded-xl bg-emerald-500/10 border border-emerald-500/20 text-emerald-300 text-xs flex items-center justify-between">
          <div className="flex items-center gap-2">
            <CheckCircle2 className="w-4 h-4 text-emerald-400 flex-shrink-0" />
            <span>Served from Fresh Verification Cache — <strong>0 credits deducted</strong>.</span>
          </div>
          <span className="text-[11px] font-mono text-emerald-400">Within 7-day Fresh Window</span>
        </div>
      )}

      {/* Reason Card */}
      {result.reason && (
        <div className="p-4 rounded-xl bg-slate-900/50 border border-slate-800 text-sm">
          <div className="text-xs text-slate-400 font-semibold uppercase tracking-wider mb-1 flex items-center gap-1.5">
            <Zap className="w-3.5 h-3.5 text-indigo-400" />
            <span>Primary Verification Reason</span>
          </div>
          <p className="text-slate-200 font-medium">{result.reason}</p>
        </div>
      )}

      {/* 6 Attributes Grid */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
        {/* Domain */}
        <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800/80 space-y-1">
          <div className="flex items-center justify-between text-xs text-slate-400 font-semibold">
            <div className="flex items-center gap-1.5">
              <Globe className="w-3.5 h-3.5 text-indigo-400" />
              <span>Target Domain</span>
            </div>
            {result.domain && (
              <Link
                href={`/domains?lookup=${encodeURIComponent(result.domain)}`}
                className="text-[10px] text-indigo-400 hover:text-indigo-300 font-semibold"
              >
                Domain Health &rarr;
              </Link>
            )}
          </div>
          <div className="text-sm font-mono font-bold text-slate-200 truncate">
            {result.domain || "—"}
          </div>
        </div>

        {/* Provider */}
        <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800/80 space-y-1">
          <div className="flex items-center gap-1.5 text-xs text-slate-400 font-semibold">
            <Server className="w-3.5 h-3.5 text-indigo-400" />
            <span>Email Service Provider</span>
          </div>
          <div className="text-sm font-semibold text-slate-200 truncate">
            {result.provider || "Standard Provider"}
          </div>
        </div>

        {/* Disposable */}
        <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800/80 space-y-1">
          <div className="flex items-center gap-1.5 text-xs text-slate-400 font-semibold">
            <Tag className="w-3.5 h-3.5 text-indigo-400" />
            <span>Disposable Detection</span>
          </div>
          <div
            className={`text-sm font-bold ${
              result.is_disposable ? "text-rose-400" : "text-emerald-400"
            }`}
          >
            {result.is_disposable ? "Disposable Detected" : "Clean / Persistent"}
          </div>
        </div>

        {/* Role Account */}
        <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800/80 space-y-1">
          <div className="flex items-center gap-1.5 text-xs text-slate-400 font-semibold">
            <Mail className="w-3.5 h-3.5 text-indigo-400" />
            <span>Account Type</span>
          </div>
          <div
            className={`text-sm font-bold ${
              result.is_role ? "text-amber-400" : "text-emerald-400"
            }`}
          >
            {result.is_role ? "Role Account (info/support)" : "Personal Mailbox"}
          </div>
        </div>

        {/* Catch-all */}
        <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800/80 space-y-1">
          <div className="flex items-center gap-1.5 text-xs text-slate-400 font-semibold">
            <Layers className="w-3.5 h-3.5 text-indigo-400" />
            <span>Catch-All Domain</span>
          </div>
          <div
            className={`text-sm font-bold ${
              result.is_catch_all ? "text-purple-400" : "text-emerald-400"
            }`}
          >
            {result.is_catch_all ? "Catch-All Enabled" : "Strict Reject / Disabled"}
          </div>
        </div>

        {/* Verification Freshness Window */}
        <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800/80 space-y-1">
          <div className="flex items-center gap-1.5 text-xs text-slate-400 font-semibold">
            <Calendar className="w-3.5 h-3.5 text-indigo-400" />
            <span>Freshness Status</span>
          </div>
          <div
            className={`text-sm font-bold ${
              fresh.state === "fresh"
                ? "text-emerald-400"
                : fresh.state === "aging"
                ? "text-amber-400"
                : "text-rose-400"
            }`}
          >
            {fresh.state.toUpperCase()} ({fresh.days} days old)
          </div>
        </div>
      </div>

      {/* Diagnostic Pipeline Checks Breakdown */}
      {result.checks && result.checks.length > 0 && (
        <div className="space-y-3">
          <h4 className="text-sm font-bold text-slate-200 flex items-center gap-2">
            <ShieldCheck className="w-4 h-4 text-indigo-400" />
            <span>Diagnostic Verification Pipeline Checks ({result.checks.length})</span>
          </h4>

          <div className="rounded-xl border border-slate-800 overflow-hidden bg-slate-950/40">
            <table className="w-full text-left text-xs">
              <thead className="bg-slate-950 text-slate-400 font-mono uppercase text-[11px] border-b border-slate-800">
                <tr>
                  <th className="py-2.5 px-4">Check Stage</th>
                  <th className="py-2.5 px-4">Result</th>
                  <th className="py-2.5 px-4">Diagnostic Details</th>
                  <th className="py-2.5 px-4 text-right">Latency</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60">
                {result.checks.map((chk, idx) => (
                  <tr key={idx} className="hover:bg-slate-900/40">
                    <td className="py-3 px-4 font-semibold text-slate-200 uppercase tracking-wider text-[11px]">
                      {chk.name}
                    </td>
                    <td className="py-3 px-4">{getCheckStatusPill(chk.status)}</td>
                    <td className="py-3 px-4 text-slate-300">
                      {chk.description || chk.details || "Check completed successfully."}
                    </td>
                    <td className="py-3 px-4 text-right font-mono text-slate-400">
                      {chk.duration_ms ? `${chk.duration_ms.toFixed(1)}ms` : "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* Bottom Action Footer */}
      <div className="flex flex-col sm:flex-row items-center justify-between gap-3 pt-4 border-t border-slate-800">
        <div className="flex items-center gap-2 w-full sm:w-auto">
          <Button
            variant="outline"
            size="sm"
            onClick={handleCopyJSON}
            className="text-xs border-slate-700 bg-slate-900/80 text-slate-300 hover:text-white"
          >
            {copied ? (
              <>
                <Check className="w-3.5 h-3.5 mr-1 text-emerald-400" />
                Copied JSON
              </>
            ) : (
              <>
                <Copy className="w-3.5 h-3.5 mr-1 text-slate-400" />
                Copy JSON
              </>
            )}
          </Button>

          <Button
            variant="outline"
            size="sm"
            onClick={handleExportCSV}
            className="text-xs border-slate-700 bg-slate-900/80 text-slate-300 hover:text-white"
          >
            <FileSpreadsheet className="w-3.5 h-3.5 mr-1 text-emerald-400" />
            Export CSV
          </Button>
        </div>

        <div className="flex items-center gap-2 w-full sm:w-auto justify-end">
          <Button
            variant="outline"
            size="sm"
            disabled={isReverifying}
            onClick={handleReverify}
            className="text-xs border-indigo-500/30 text-indigo-300 hover:bg-indigo-950/40"
          >
            <RotateCcw className={`w-3.5 h-3.5 mr-1.5 ${isReverifying ? "animate-spin" : ""}`} />
            <span>{isReverifying ? "Reverifying..." : "Reverify"}</span>
          </Button>

          {onClose && (
            <Button size="sm" onClick={onClose} className="w-full sm:w-auto">
              Close Inspector
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
