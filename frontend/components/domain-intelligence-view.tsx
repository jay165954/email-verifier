"use client";

import React, { useState } from "react";
import {
  Globe2,
  ShieldCheck,
  ShieldAlert,
  AlertTriangle,
  CheckCircle2,
  XCircle,
  RefreshCw,
  Server,
  KeyRound,
  FileText,
  Clock,
  History,
  Info,
  Copy,
  Check,
  HelpCircle,
} from "lucide-react";
import { DomainIntelligenceReport, DomainChange } from "@/lib/types";
import { Card, CardHeader, CardTitle, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

interface DomainIntelligenceViewProps {
  report: DomainIntelligenceReport;
  onRefresh?: () => Promise<void>;
  isRefreshing?: boolean;
}

export function DomainIntelligenceView({
  report,
  onRefresh,
  isRefreshing = false,
}: DomainIntelligenceViewProps) {
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  const copyToClipboard = (text: string, key: string) => {
    navigator.clipboard.writeText(text);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey(null), 2000);
  };

  const health = report.health;
  const isHealthy = health.status === "healthy";
  const isDegraded = health.status === "degraded";
  const isFailing = health.status === "failing";

  return (
    <div className="space-y-6">
      {/* Top Header Card */}
      <Card className="border-slate-800 bg-slate-900/80 backdrop-blur">
        <CardContent className="p-6">
          <div className="flex flex-col md:flex-row md:items-center justify-between gap-4">
            <div className="flex items-start gap-4">
              <div
                className={`w-14 h-14 rounded-2xl flex items-center justify-center font-bold text-xl border ${
                  isHealthy
                    ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                    : isDegraded
                    ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                    : "bg-rose-500/10 text-rose-400 border-rose-500/30"
                }`}
              >
                {health.grade}
              </div>

              <div>
                <div className="flex items-center gap-2 flex-wrap">
                  <h2 className="text-2xl font-black font-mono tracking-tight text-slate-100">
                    {report.domain}
                  </h2>
                  <Badge
                    variant="outline"
                    className="bg-indigo-500/10 text-indigo-300 border-indigo-500/30 font-semibold text-xs"
                  >
                    {report.mail_provider}
                  </Badge>
                  <Badge
                    variant="outline"
                    className={`text-xs capitalize font-semibold ${
                      isHealthy
                        ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                        : isDegraded
                        ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                        : "bg-rose-500/10 text-rose-400 border-rose-500/30"
                    }`}
                  >
                    {health.status} ({health.score}/100)
                  </Badge>
                </div>

                <p className="text-xs text-slate-400 mt-1 max-w-2xl">
                  {health.summary}
                </p>
                <div className="flex items-center gap-3 text-[11px] text-slate-500 mt-2 font-mono">
                  <span>
                    Last checked:{" "}
                    {new Date(report.last_checked_at).toLocaleString()}
                  </span>
                  <span>&bull;</span>
                  <span>
                    DNS Latency: {report.dns.response_time_ms}ms
                  </span>
                </div>
              </div>
            </div>

            {onRefresh && (
              <div className="flex items-center gap-2 self-start md:self-auto">
                <Button
                  size="sm"
                  variant="outline"
                  onClick={onRefresh}
                  disabled={isRefreshing}
                  className="border-slate-700 bg-slate-800/80 hover:bg-slate-700 text-slate-200 text-xs gap-1.5"
                >
                  <RefreshCw
                    className={`w-3.5 h-3.5 ${
                      isRefreshing ? "animate-spin text-indigo-400" : ""
                    }`}
                  />
                  <span>{isRefreshing ? "Probing DNS..." : "Refresh Live Signals"}</span>
                </Button>
              </div>
            )}
          </div>

          {/* Health Score Breakdown Bar */}
          <div className="mt-6 pt-5 border-t border-slate-800/80">
            <div className="text-xs font-semibold text-slate-300 mb-2 flex items-center justify-between">
              <span>Security & Deliverability Health Breakdown</span>
              <span className="font-mono text-indigo-400 font-bold">
                {health.score}/100 Pts
              </span>
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-5 gap-3 text-xs">
              <div className="p-2.5 rounded-xl bg-slate-950/60 border border-slate-800">
                <div className="text-[10px] text-slate-500 uppercase font-semibold">
                  DNS Resolution
                </div>
                <div className="text-sm font-bold font-mono text-slate-200 mt-0.5">
                  {health.dns_score} / 25
                </div>
                <div className="w-full bg-slate-800 h-1.5 rounded-full mt-1.5 overflow-hidden">
                  <div
                    className="bg-emerald-500 h-full rounded-full"
                    style={{ width: `${(health.dns_score / 25) * 100}%` }}
                  />
                </div>
              </div>

              <div className="p-2.5 rounded-xl bg-slate-950/60 border border-slate-800">
                <div className="text-[10px] text-slate-500 uppercase font-semibold">
                  MX Configuration
                </div>
                <div className="text-sm font-bold font-mono text-slate-200 mt-0.5">
                  {health.mx_score} / 25
                </div>
                <div className="w-full bg-slate-800 h-1.5 rounded-full mt-1.5 overflow-hidden">
                  <div
                    className="bg-indigo-500 h-full rounded-full"
                    style={{ width: `${(health.mx_score / 25) * 100}%` }}
                  />
                </div>
              </div>

              <div className="p-2.5 rounded-xl bg-slate-950/60 border border-slate-800">
                <div className="text-[10px] text-slate-500 uppercase font-semibold">
                  SPF Policy
                </div>
                <div className="text-sm font-bold font-mono text-slate-200 mt-0.5">
                  {health.spf_score} / 20
                </div>
                <div className="w-full bg-slate-800 h-1.5 rounded-full mt-1.5 overflow-hidden">
                  <div
                    className="bg-sky-500 h-full rounded-full"
                    style={{ width: `${(health.spf_score / 20) * 100}%` }}
                  />
                </div>
              </div>

              <div className="p-2.5 rounded-xl bg-slate-950/60 border border-slate-800">
                <div className="text-[10px] text-slate-500 uppercase font-semibold">
                  DMARC Policy
                </div>
                <div className="text-sm font-bold font-mono text-slate-200 mt-0.5">
                  {health.dmarc_score} / 20
                </div>
                <div className="w-full bg-slate-800 h-1.5 rounded-full mt-1.5 overflow-hidden">
                  <div
                    className="bg-purple-500 h-full rounded-full"
                    style={{ width: `${(health.dmarc_score / 20) * 100}%` }}
                  />
                </div>
              </div>

              <div className="p-2.5 rounded-xl bg-slate-950/60 border border-slate-800">
                <div className="text-[10px] text-slate-500 uppercase font-semibold">
                  DKIM & Hygiene
                </div>
                <div className="text-sm font-bold font-mono text-slate-200 mt-0.5">
                  {health.security_score} / 10
                </div>
                <div className="w-full bg-slate-800 h-1.5 rounded-full mt-1.5 overflow-hidden">
                  <div
                    className="bg-amber-500 h-full rounded-full"
                    style={{ width: `${(health.security_score / 10) * 100}%` }}
                  />
                </div>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Issues & Recommendations */}
      {((health.issues && health.issues.length > 0) ||
        (health.recommendations && health.recommendations.length > 0)) && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {health.issues && health.issues.length > 0 && (
            <Card className="border-rose-500/20 bg-rose-500/5">
              <CardHeader className="pb-2">
                <CardTitle className="text-xs font-bold uppercase tracking-wider text-rose-400 flex items-center gap-1.5">
                  <AlertTriangle className="w-4 h-4 text-rose-400" />
                  <span>Detected Vulnerabilities & Risks</span>
                </CardTitle>
              </CardHeader>
              <CardContent className="pt-0">
                <ul className="space-y-1.5">
                  {health.issues.map((issue, idx) => (
                    <li
                      key={idx}
                      className="text-xs text-slate-300 flex items-start gap-2"
                    >
                      <span className="text-rose-400 font-bold">•</span>
                      <span>{issue}</span>
                    </li>
                  ))}
                </ul>
              </CardContent>
            </Card>
          )}

          {health.recommendations && health.recommendations.length > 0 && (
            <Card className="border-indigo-500/20 bg-indigo-500/5">
              <CardHeader className="pb-2">
                <CardTitle className="text-xs font-bold uppercase tracking-wider text-indigo-400 flex items-center gap-1.5">
                  <ShieldCheck className="w-4 h-4 text-indigo-400" />
                  <span>Deliverability Recommendations</span>
                </CardTitle>
              </CardHeader>
              <CardContent className="pt-0">
                <ul className="space-y-1.5">
                  {health.recommendations.map((rec, idx) => (
                    <li
                      key={idx}
                      className="text-xs text-slate-300 flex items-start gap-2"
                    >
                      <span className="text-indigo-400 font-bold">•</span>
                      <span>{rec}</span>
                    </li>
                  ))}
                </ul>
              </CardContent>
            </Card>
          )}
        </div>
      )}

      {/* Core Protocols Grid: MX, SPF, DMARC, DKIM */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
        {/* MX Status */}
        <Card className="border-slate-800 bg-slate-900/60">
          <CardHeader className="pb-3 border-b border-slate-800/80">
            <div className="flex items-center justify-between">
              <CardTitle className="text-sm font-bold text-slate-100 flex items-center gap-2">
                <Server className="w-4 h-4 text-indigo-400" />
                <span>Mail Exchanger (MX) Records</span>
              </CardTitle>
              <Badge
                variant="outline"
                className={`text-[11px] ${
                  report.mx.has_mx
                    ? report.mx.redundant
                      ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                      : "bg-amber-500/10 text-amber-400 border-amber-500/30"
                    : "bg-rose-500/10 text-rose-400 border-rose-500/30"
                }`}
              >
                {report.mx.has_mx
                  ? report.mx.redundant
                    ? "Redundant (Failover Active)"
                    : "Single Server (No Failover)"
                  : "No MX Configured"}
              </Badge>
            </div>
          </CardHeader>
          <CardContent className="pt-4 space-y-3">
            <div className="rounded-xl border border-slate-800 overflow-hidden">
              <table className="w-full text-xs text-left">
                <thead className="bg-slate-950 text-slate-400 font-semibold border-b border-slate-800">
                  <tr>
                    <th className="p-2.5">Priority</th>
                    <th className="p-2.5">Host</th>
                    <th className="p-2.5">Resolved IP</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/60 font-mono text-[11px]">
                  {report.mx.records.length > 0 ? (
                    report.mx.records.map((mx, idx) => (
                      <tr
                        key={idx}
                        className={
                          idx === 0
                            ? "bg-indigo-500/5 text-slate-200"
                            : "text-slate-300"
                        }
                      >
                        <td className="p-2.5 font-bold text-indigo-400">
                          {mx.pref}
                          {idx === 0 && (
                            <span className="ml-1 text-[9px] uppercase font-sans text-slate-500">
                              (Primary)
                            </span>
                          )}
                        </td>
                        <td className="p-2.5 truncate max-w-[180px]">
                          {mx.host}
                        </td>
                        <td className="p-2.5 text-slate-400">
                          {mx.ips && mx.ips.length > 0
                            ? mx.ips[0]
                            : "Resolving..."}
                        </td>
                      </tr>
                    ))
                  ) : (
                    <tr>
                      <td colSpan={3} className="p-4 text-center text-rose-400">
                        {report.mx.error || "No active MX records published."}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>

            <div className="flex items-center justify-between text-xs text-slate-400 pt-1">
              <span>Detected Mail Infrastructure:</span>
              <span className="font-semibold text-slate-200">
                {report.mx_provider}
              </span>
            </div>
          </CardContent>
        </Card>

        {/* SPF Status */}
        <Card className="border-slate-800 bg-slate-900/60">
          <CardHeader className="pb-3 border-b border-slate-800/80">
            <div className="flex items-center justify-between">
              <CardTitle className="text-sm font-bold text-slate-100 flex items-center gap-2">
                <FileText className="w-4 h-4 text-sky-400" />
                <span>Sender Policy Framework (SPF)</span>
              </CardTitle>
              <Badge
                variant="outline"
                className={`text-[11px] capitalize ${
                  report.spf.status === "enforced_hardfail"
                    ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                    : report.spf.status === "softfail"
                    ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                    : "bg-rose-500/10 text-rose-400 border-rose-500/30"
                }`}
              >
                {report.spf.status.replace("_", " ")}
              </Badge>
            </div>
          </CardHeader>
          <CardContent className="pt-4 space-y-3">
            {report.spf.present && report.spf.raw_record ? (
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[11px] font-semibold text-slate-400">
                    Raw TXT Record:
                  </span>
                  <button
                    onClick={() =>
                      copyToClipboard(report.spf.raw_record || "", "spf")
                    }
                    className="text-[11px] text-indigo-400 hover:text-indigo-300 flex items-center gap-1"
                  >
                    {copiedKey === "spf" ? (
                      <Check className="w-3 h-3 text-emerald-400" />
                    ) : (
                      <Copy className="w-3 h-3" />
                    )}
                    <span>{copiedKey === "spf" ? "Copied" : "Copy"}</span>
                  </button>
                </div>
                <div className="p-2.5 rounded-lg bg-slate-950 border border-slate-800 text-[11px] font-mono text-slate-300 break-all">
                  {report.spf.raw_record}
                </div>

                <div className="flex items-center justify-between text-xs text-slate-400 pt-1">
                  <span>Enforcement Mechanism:</span>
                  <span className="font-mono font-bold text-sky-400">
                    {report.spf.all_mechanism || "Neutral (?all)"}
                  </span>
                </div>
              </div>
            ) : (
              <div className="p-6 text-center text-xs text-rose-400 space-y-1">
                <XCircle className="w-6 h-6 mx-auto mb-2 text-rose-400" />
                <p className="font-bold">Missing SPF Record</p>
                <p className="text-[11px] text-slate-400">
                  Recipient mail servers cannot verify authorized outbound IP
                  ranges for this domain.
                </p>
              </div>
            )}
          </CardContent>
        </Card>

        {/* DMARC Status */}
        <Card className="border-slate-800 bg-slate-900/60">
          <CardHeader className="pb-3 border-b border-slate-800/80">
            <div className="flex items-center justify-between">
              <CardTitle className="text-sm font-bold text-slate-100 flex items-center gap-2">
                <ShieldCheck className="w-4 h-4 text-purple-400" />
                <span>DMARC Authentication</span>
              </CardTitle>
              <Badge
                variant="outline"
                className={`text-[11px] capitalize ${
                  report.dmarc.policy === "reject"
                    ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                    : report.dmarc.policy === "quarantine"
                    ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                    : "bg-rose-500/10 text-rose-400 border-rose-500/30"
                }`}
              >
                {report.dmarc.present
                  ? `p=${report.dmarc.policy} (${report.dmarc.percentage || 100}%)`
                  : "Missing DMARC"}
              </Badge>
            </div>
          </CardHeader>
          <CardContent className="pt-4 space-y-3">
            {report.dmarc.present && report.dmarc.raw_record ? (
              <div className="space-y-2">
                <div className="flex items-center justify-between">
                  <span className="text-[11px] font-semibold text-slate-400">
                    _dmarc.{report.domain} Record:
                  </span>
                  <button
                    onClick={() =>
                      copyToClipboard(report.dmarc.raw_record || "", "dmarc")
                    }
                    className="text-[11px] text-indigo-400 hover:text-indigo-300 flex items-center gap-1"
                  >
                    {copiedKey === "dmarc" ? (
                      <Check className="w-3 h-3 text-emerald-400" />
                    ) : (
                      <Copy className="w-3 h-3" />
                    )}
                    <span>{copiedKey === "dmarc" ? "Copied" : "Copy"}</span>
                  </button>
                </div>
                <div className="p-2.5 rounded-lg bg-slate-950 border border-slate-800 text-[11px] font-mono text-slate-300 break-all">
                  {report.dmarc.raw_record}
                </div>

                <div className="grid grid-cols-2 gap-2 text-xs pt-1">
                  <div className="p-2 rounded bg-slate-950/40 border border-slate-800/80">
                    <span className="text-[10px] text-slate-500 block">
                      Enforced Policy
                    </span>
                    <span className="font-mono font-bold text-purple-400">
                      p={report.dmarc.policy}
                    </span>
                  </div>
                  <div className="p-2 rounded bg-slate-950/40 border border-slate-800/80">
                    <span className="text-[10px] text-slate-500 block">
                      Aggregate Reports (rua)
                    </span>
                    <span className="text-slate-300 truncate block text-[11px]">
                      {report.dmarc.reporting_addresses &&
                      report.dmarc.reporting_addresses.length > 0
                        ? report.dmarc.reporting_addresses[0]
                        : "None specified"}
                    </span>
                  </div>
                </div>
              </div>
            ) : (
              <div className="p-6 text-center text-xs text-rose-400 space-y-1">
                <XCircle className="w-6 h-6 mx-auto mb-2 text-rose-400" />
                <p className="font-bold">Missing DMARC Policy</p>
                <p className="text-[11px] text-slate-400">
                  Domain has no policy published at _dmarc.{report.domain}.
                </p>
              </div>
            )}
          </CardContent>
        </Card>

        {/* DKIM Telemetry & Disclaimer */}
        <Card className="border-slate-800 bg-slate-900/60">
          <CardHeader className="pb-3 border-b border-slate-800/80">
            <div className="flex items-center justify-between">
              <CardTitle className="text-sm font-bold text-slate-100 flex items-center gap-2">
                <KeyRound className="w-4 h-4 text-amber-400" />
                <span>DKIM Verification Telemetry</span>
              </CardTitle>
              <Badge
                variant="outline"
                className={`text-[11px] capitalize ${
                  report.dkim.status === "discovered"
                    ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                    : "bg-slate-800 text-slate-400 border-slate-700"
                }`}
              >
                {report.dkim.status === "discovered"
                  ? `Selector: ${report.dkim.discovered_selector}`
                  : "Undiscovered"}
              </Badge>
            </div>
          </CardHeader>
          <CardContent className="pt-4 space-y-3">
            {report.dkim.status === "discovered" ? (
              <div className="space-y-2">
                <div className="p-2.5 rounded-lg bg-slate-950 border border-slate-800 text-[11px] font-mono text-slate-300 break-all">
                  <span className="text-slate-500 block text-[10px]">
                    Discovered Public Key ({report.dkim.key_type || "RSA"}):
                  </span>
                  {report.dkim.public_key_preview || report.dkim.raw_record}
                </div>
                <p className="text-[11px] text-emerald-400 font-semibold flex items-center gap-1.5">
                  <CheckCircle2 className="w-3.5 h-3.5" />
                  <span>{report.dkim.note}</span>
                </p>
              </div>
            ) : (
              <div className="space-y-2">
                <div className="p-3 rounded-xl bg-slate-950/60 border border-slate-800 text-xs space-y-1.5">
                  <div className="flex items-center gap-1.5 text-slate-300 font-semibold">
                    <Info className="w-3.5 h-3.5 text-indigo-400" />
                    <span>Public DNS Selector Probing</span>
                  </div>
                  <p className="text-[11px] text-slate-400 leading-relaxed">
                    {report.dkim.note}
                  </p>
                  <div className="text-[10px] text-slate-500 pt-1">
                    Probed selectors:{" "}
                    <span className="font-mono text-slate-400">
                      {report.dkim.probed_selectors.slice(0, 6).join(", ")}...
                    </span>
                  </div>
                </div>
              </div>
            )}
          </CardContent>
        </Card>
      </div>

      {/* Catch-All Likelihood & Verification History */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
        {/* Catch-All Assessment */}
        <Card className="border-slate-800 bg-slate-900/60">
          <CardHeader className="pb-3 border-b border-slate-800/80">
            <div className="flex items-center justify-between">
              <CardTitle className="text-sm font-bold text-slate-100 flex items-center gap-2">
                <Globe2 className="w-4 h-4 text-emerald-400" />
                <span>Catch-All Policy Likelihood</span>
              </CardTitle>
              <Badge
                variant="outline"
                className={`text-[11px] capitalize ${
                  report.catch_all.status === "verified_catch_all" ||
                  report.catch_all.status === "likely"
                    ? "bg-amber-500/10 text-amber-400 border-amber-500/30"
                    : report.catch_all.status === "unlikely" ||
                      report.catch_all.status === "verified_not_catch_all"
                    ? "bg-emerald-500/10 text-emerald-400 border-emerald-500/30"
                    : "bg-slate-800 text-slate-400 border-slate-700"
                }`}
              >
                {report.catch_all.status.replace(/_/g, " ")}
              </Badge>
            </div>
          </CardHeader>
          <CardContent className="pt-4 space-y-2">
            <p className="text-xs text-slate-300 leading-relaxed">
              {report.catch_all.reason}
            </p>
            <div className="text-[11px] text-slate-500 flex items-center gap-1.5 pt-1">
              <span>Confidence Level:</span>
              <span className="font-semibold text-slate-300 capitalize">
                {report.catch_all.confidence}
              </span>
            </div>
          </CardContent>
        </Card>

        {/* Verification History Rollup */}
        <Card className="border-slate-800 bg-slate-900/60">
          <CardHeader className="pb-3 border-b border-slate-800/80">
            <div className="flex items-center justify-between">
              <CardTitle className="text-sm font-bold text-slate-100 flex items-center gap-2">
                <History className="w-4 h-4 text-indigo-400" />
                <span>Domain Verification History</span>
              </CardTitle>
              <span className="text-xs font-mono font-bold text-slate-300">
                {report.history.total_verified.toLocaleString()} Total Emails
              </span>
            </div>
          </CardHeader>
          <CardContent className="pt-4">
            <div className="grid grid-cols-4 gap-2 text-center text-xs">
              <div className="p-2 rounded bg-emerald-500/10 border border-emerald-500/20 text-emerald-400">
                <div className="font-mono font-bold text-sm">
                  {report.history.deliverable_count}
                </div>
                <div className="text-[10px] text-slate-400">Deliverable</div>
              </div>
              <div className="p-2 rounded bg-rose-500/10 border border-rose-500/20 text-rose-400">
                <div className="font-mono font-bold text-sm">
                  {report.history.undeliverable_count}
                </div>
                <div className="text-[10px] text-slate-400">Bounced</div>
              </div>
              <div className="p-2 rounded bg-amber-500/10 border border-amber-500/20 text-amber-400">
                <div className="font-mono font-bold text-sm">
                  {report.history.risky_count}
                </div>
                <div className="text-[10px] text-slate-400">Risky</div>
              </div>
              <div className="p-2 rounded bg-slate-800/60 border border-slate-700/80 text-slate-300">
                <div className="font-mono font-bold text-sm">
                  {report.history.deliverability_rate.toFixed(0)}%
                </div>
                <div className="text-[10px] text-slate-400">Rate</div>
              </div>
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Historical Changes Timeline */}
      <Card className="border-slate-800 bg-slate-900/60">
        <CardHeader className="pb-3 border-b border-slate-800/80">
          <div className="flex items-center justify-between">
            <CardTitle className="text-sm font-bold text-slate-100 flex items-center gap-2">
              <Clock className="w-4 h-4 text-indigo-400" />
              <span>Historical DNS & Security Policy Changes</span>
            </CardTitle>
            <Badge
              variant="outline"
              className="text-[11px] bg-slate-950 text-slate-400 border-slate-800"
            >
              {report.recent_changes.length} Events Detected
            </Badge>
          </div>
        </CardHeader>
        <CardContent className="pt-4">
          {report.recent_changes && report.recent_changes.length > 0 ? (
            <div className="relative pl-6 space-y-4 before:absolute before:left-2 before:top-2 before:bottom-2 before:w-0.5 before:bg-slate-800">
              {report.recent_changes.map((chg) => (
                <div key={chg.id} className="relative">
                  <div className="absolute -left-6 top-1.5 w-2.5 h-2.5 rounded-full bg-indigo-500 border-2 border-slate-950" />
                  <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-1 text-xs">
                    <span className="font-semibold text-slate-200">
                      {chg.description}
                    </span>
                    <span className="text-[10px] font-mono text-slate-500 shrink-0">
                      {new Date(chg.detected_at).toLocaleDateString()}
                    </span>
                  </div>

                  <div className="flex items-center gap-2 mt-1 text-[11px] font-mono">
                    <span className="text-rose-400/90 bg-rose-500/10 px-1.5 py-0.5 rounded border border-rose-500/20">
                      - {chg.old_value || "(none)"}
                    </span>
                    <span className="text-slate-500">&rarr;</span>
                    <span className="text-emerald-400/90 bg-emerald-500/10 px-1.5 py-0.5 rounded border border-emerald-500/20">
                      + {chg.new_value}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <div className="py-6 text-center text-xs text-slate-500">
              No historical configuration drift detected for this domain.
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
