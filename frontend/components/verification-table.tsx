"use client";

import React, { useState, useMemo } from "react";
import {
  Search,
  Download,
  ArrowUpDown,
  ArrowUp,
  ArrowDown,
  CheckCircle2,
  XCircle,
  AlertTriangle,
  HelpCircle,
  ExternalLink,
  ChevronLeft,
  ChevronRight,
  Filter,
  FileSpreadsheet,
  FileCode,
  ShieldAlert,
  Clock,
  RefreshCw,
  RotateCcw,
  Zap,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, CardContent } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { SingleVerificationResult, VerificationStatus, RiskLevel, FreshnessState } from "@/lib/types";
import { exportToCSV, exportToJSON } from "@/lib/api";

interface VerificationTableProps {
  records: SingleVerificationResult[];
  isLoading?: boolean;
  error?: string | null;
  onRetry?: () => void;
  onInspect?: (record: SingleVerificationResult) => void;
  onReverify?: (record: SingleVerificationResult) => Promise<void> | void;
  title?: string;
  description?: string;
  showExport?: boolean;
}

type SortField = "email" | "status" | "score" | "verified_at" | "domain" | "freshness";
type SortOrder = "asc" | "desc";

export function VerificationTable({
  records,
  isLoading = false,
  error = null,
  onRetry,
  onInspect,
  onReverify,
  title,
  description,
  showExport = true,
}: VerificationTableProps) {
  const [searchTerm, setSearchTerm] = useState("");
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [riskFilter, setRiskFilter] = useState<string>("all");
  const [freshnessFilter, setFreshnessFilter] = useState<string>("all");
  const [sortField, setSortField] = useState<SortField>("verified_at");
  const [sortOrder, setSortOrder] = useState<SortOrder>("desc");
  const [currentPage, setCurrentPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [reverifyingId, setReverifyingId] = useState<string | null>(null);

  // Compute or read freshness metrics
  const getRecordFreshness = (record: SingleVerificationResult): {
    state: FreshnessState;
    ageDays: number;
    label: string;
    warning?: string;
  } => {
    let state = record.freshness;
    let ageDays = record.freshness_age_days;

    if (!state || ageDays === undefined) {
      if (!record.verified_at) {
        return {
          state: "stale",
          ageDays: 999,
          label: "Unknown (Stale)",
          warning: "Verification timestamp missing. Reverification is required.",
        };
      }
      const ms = Date.now() - new Date(record.verified_at).getTime();
      ageDays = Math.max(0, Math.floor(ms / (1000 * 60 * 60 * 24)));
      if (ageDays <= 7) state = "fresh";
      else if (ageDays <= 30) state = "aging";
      else state = "stale";
    }

    let warning = record.staleness_warning;
    if (!warning) {
      if (state === "aging") {
        warning = `Verification is ${ageDays} days old. Mailbox states degrade over time.`;
      } else if (state === "stale") {
        warning = `Verification is ${ageDays} days old. Do not imply this result is still accurate without reverifying.`;
      }
    }

    return {
      state: state || "fresh",
      ageDays: ageDays ?? 0,
      label: record.freshness_label || `${state?.toUpperCase()} • ${ageDays}d`,
      warning,
    };
  };

  // Freshness Badge Helper
  const getFreshnessBadge = (record: SingleVerificationResult) => {
    const fresh = getRecordFreshness(record);

    switch (fresh.state) {
      case "fresh":
        return (
          <span
            className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-semibold bg-emerald-500/10 text-emerald-400 border border-emerald-500/30 font-mono"
            title={`Verified within 0-7 days (${fresh.ageDays}d old). Deliverability status is currently accurate.`}
          >
            <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse" />
            Fresh • {fresh.ageDays}d
          </span>
        );
      case "aging":
        return (
          <span
            className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-semibold bg-amber-500/10 text-amber-400 border border-amber-500/30 font-mono"
            title={`Verified 8-30 days ago (${fresh.ageDays}d old). Mailbox status may have evolved.`}
          >
            <span className="w-1.5 h-1.5 rounded-full bg-amber-400" />
            Aging • {fresh.ageDays}d
          </span>
        );
      case "stale":
      default:
        return (
          <span
            className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-semibold bg-rose-500/10 text-rose-400 border border-rose-500/30 font-mono"
            title="Verified 31+ days ago. Warning: Do not imply this old verification is still accurate. Reverification recommended."
          >
            <AlertTriangle className="w-3 h-3 text-rose-400" />
            Stale • {fresh.ageDays}d
          </span>
        );
    }
  };

  // Status icon and color helper
  const getStatusBadge = (status: VerificationStatus) => {
    switch (status) {
      case "deliverable":
        return (
          <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-emerald-500/10 text-emerald-400 border border-emerald-500/30">
            <CheckCircle2 className="w-3.5 h-3.5" />
            Deliverable
          </span>
        );
      case "undeliverable":
        return (
          <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-rose-500/10 text-rose-400 border border-rose-500/30">
            <XCircle className="w-3.5 h-3.5" />
            Undeliverable
          </span>
        );
      case "risky":
        return (
          <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-amber-500/10 text-amber-400 border border-amber-500/30">
            <AlertTriangle className="w-3.5 h-3.5" />
            Risky
          </span>
        );
      case "unknown":
      default:
        return (
          <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-slate-500/10 text-slate-400 border border-slate-500/30">
            <HelpCircle className="w-3.5 h-3.5" />
            Unknown
          </span>
        );
    }
  };

  // Score color badge
  const getScoreBadge = (score: number) => {
    let color = "text-rose-400 bg-rose-500/10 border-rose-500/30";
    if (score >= 80) {
      color = "text-emerald-400 bg-emerald-500/10 border-emerald-500/30";
    } else if (score >= 50) {
      color = "text-amber-400 bg-amber-500/10 border-amber-500/30";
    }
    return (
      <span className={`inline-block px-2 py-0.5 rounded text-xs font-mono font-bold border ${color}`}>
        {score}/100
      </span>
    );
  };

  // Handle reverification button click
  const handleReverifyClick = async (e: React.MouseEvent, record: SingleVerificationResult) => {
    e.stopPropagation();
    if (!onReverify) return;
    setReverifyingId(record.id || record.email);
    try {
      await onReverify(record);
    } finally {
      setReverifyingId(null);
    }
  };

  // Handle column sorting toggle
  const handleSort = (field: SortField) => {
    if (sortField === field) {
      setSortOrder(sortOrder === "asc" ? "desc" : "asc");
    } else {
      setSortField(field);
      setSortOrder("desc");
    }
  };

  // Filter and Sort Pipeline
  const filteredAndSorted = useMemo(() => {
    let list = [...records];

    // 1. Status Filter
    if (statusFilter !== "all") {
      list = list.filter((r) => r.status.toLowerCase() === statusFilter.toLowerCase());
    }

    // 2. Risk Filter
    if (riskFilter !== "all") {
      list = list.filter((r) => r.risk_level?.toLowerCase() === riskFilter.toLowerCase());
    }

    // 3. Freshness Filter (Fresh 0-7d, Aging 8-30d, Stale 31+d)
    if (freshnessFilter !== "all") {
      list = list.filter((r) => {
        const fresh = getRecordFreshness(r);
        return fresh.state === freshnessFilter;
      });
    }

    // 4. Search Term
    if (searchTerm.trim()) {
      const q = searchTerm.toLowerCase().trim();
      list = list.filter(
        (r) =>
          r.email.toLowerCase().includes(q) ||
          r.domain?.toLowerCase().includes(q) ||
          r.provider?.toLowerCase().includes(q) ||
          r.reason?.toLowerCase().includes(q)
      );
    }

    // 5. Sorting
    list.sort((a, b) => {
      let valA: string | number = "";
      let valB: string | number = "";

      switch (sortField) {
        case "email":
          valA = a.email.toLowerCase();
          valB = b.email.toLowerCase();
          break;
        case "status":
          valA = a.status.toLowerCase();
          valB = b.status.toLowerCase();
          break;
        case "score":
          valA = a.score;
          valB = b.score;
          break;
        case "freshness":
          valA = getRecordFreshness(a).ageDays;
          valB = getRecordFreshness(b).ageDays;
          break;
        case "domain":
          valA = a.domain?.toLowerCase() || "";
          valB = b.domain?.toLowerCase() || "";
          break;
        case "verified_at":
        default:
          valA = new Date(a.verified_at || 0).getTime();
          valB = new Date(b.verified_at || 0).getTime();
          break;
      }

      if (valA < valB) return sortOrder === "asc" ? -1 : 1;
      if (valA > valB) return sortOrder === "asc" ? 1 : -1;
      return 0;
    });

    return list;
  }, [records, statusFilter, riskFilter, freshnessFilter, searchTerm, sortField, sortOrder]);

  // Pagination calculation
  const totalItems = filteredAndSorted.length;
  const totalPages = Math.max(1, Math.ceil(totalItems / pageSize));
  const currentPageClamped = Math.min(Math.max(1, currentPage), totalPages);
  const paginatedRecords = useMemo(() => {
    const start = (currentPageClamped - 1) * pageSize;
    return filteredAndSorted.slice(start, start + pageSize);
  }, [filteredAndSorted, currentPageClamped, pageSize]);

  // Export handlers
  const handleExportCSV = () => {
    const rows = filteredAndSorted.map((r) => {
      const fresh = getRecordFreshness(r);
      return {
        email: r.email,
        status: r.status,
        score: r.score,
        risk_level: r.risk_level,
        freshness: fresh.state,
        freshness_age_days: fresh.ageDays,
        staleness_warning: fresh.warning || "",
        domain: r.domain,
        provider: r.provider,
        is_disposable: r.is_disposable,
        is_role: r.is_role,
        is_catch_all: r.is_catch_all,
        reason: r.reason,
        verified_at: r.verified_at,
        verification_duration_ms: Math.round(r.verification_duration * 1000),
      };
    });
    exportToCSV(`verification_results_${Date.now()}.csv`, rows);
  };

  const handleExportJSON = () => {
    exportToJSON(`verification_results_${Date.now()}.json`, filteredAndSorted);
  };

  return (
    <Card className="border-slate-800/80 bg-slate-900/60 backdrop-blur-md shadow-2xl">
      <CardHeader className="p-6 border-b border-slate-800/60 space-y-4">
        {/* Title and Top Actions */}
        <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
          <div>
            <h2 className="text-xl font-bold tracking-tight text-slate-100 flex items-center gap-2">
              {title || "Verification Results"}
              <span className="text-xs px-2.5 py-0.5 rounded-full bg-slate-800 text-slate-400 font-mono">
                {totalItems} records
              </span>
            </h2>
            {description && (
              <p className="text-sm text-slate-400 mt-0.5">{description}</p>
            )}
          </div>

          {/* Export Actions */}
          {showExport && totalItems > 0 && (
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                onClick={handleExportCSV}
                className="text-xs border-slate-700 bg-slate-950/60 text-slate-300 hover:text-white"
              >
                <FileSpreadsheet className="w-3.5 h-3.5 mr-1.5 text-emerald-400" />
                Export CSV
              </Button>
              <Button
                variant="outline"
                size="sm"
                onClick={handleExportJSON}
                className="text-xs border-slate-700 bg-slate-950/60 text-slate-300 hover:text-white"
              >
                <FileCode className="w-3.5 h-3.5 mr-1.5 text-indigo-400" />
                Export JSON
              </Button>
            </div>
          )}
        </div>

        {/* Filter & Search Bar */}
        <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-4">
          {/* Status Tabs */}
          <div className="flex items-center gap-1 p-1 rounded-xl bg-slate-950 border border-slate-800/80 overflow-x-auto">
            {["all", "deliverable", "undeliverable", "risky", "unknown"].map((tab) => (
              <button
                key={tab}
                onClick={() => {
                  setStatusFilter(tab);
                  setCurrentPage(1);
                }}
                className={`px-3 py-1.5 rounded-lg text-xs font-semibold uppercase tracking-wider transition ${
                  statusFilter === tab
                    ? "bg-indigo-600 text-white shadow-md shadow-indigo-600/30"
                    : "text-slate-400 hover:text-slate-200"
                }`}
              >
                {tab}
              </button>
            ))}
          </div>

          {/* Search, Risk & Freshness Filters */}
          <div className="flex flex-col sm:flex-row items-center gap-2.5">
            {/* Freshness Window Selector */}
            <select
              value={freshnessFilter}
              onChange={(e) => {
                setFreshnessFilter(e.target.value);
                setCurrentPage(1);
              }}
              className="bg-slate-950 border border-slate-800 rounded-xl px-3 py-2 text-xs text-slate-300 focus:outline-none focus:ring-1 focus:ring-indigo-500 w-full sm:w-auto font-mono"
            >
              <option value="all">All Freshness</option>
              <option value="fresh">Fresh (0-7 days)</option>
              <option value="aging">Aging (8-30 days)</option>
              <option value="stale">Stale (31+ days)</option>
            </select>

            {/* Risk Level Selector */}
            <select
              value={riskFilter}
              onChange={(e) => {
                setRiskFilter(e.target.value);
                setCurrentPage(1);
              }}
              className="bg-slate-950 border border-slate-800 rounded-xl px-3 py-2 text-xs text-slate-300 focus:outline-none focus:ring-1 focus:ring-indigo-500 w-full sm:w-auto"
            >
              <option value="all">All Risk Levels</option>
              <option value="low">Low Risk</option>
              <option value="medium">Medium Risk</option>
              <option value="high">High Risk</option>
              <option value="unknown">Unknown Risk</option>
            </select>

            {/* Search Input */}
            <div className="relative w-full sm:w-60">
              <Search className="w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
              <input
                type="text"
                value={searchTerm}
                onChange={(e) => {
                  setSearchTerm(e.target.value);
                  setCurrentPage(1);
                }}
                placeholder="Search email, domain..."
                className="bg-slate-950 border border-slate-800 rounded-xl pl-9 pr-3.5 py-2 text-xs text-slate-200 placeholder-slate-500 focus:outline-none focus:ring-1 focus:ring-indigo-500 w-full"
              />
            </div>
          </div>
        </div>
      </CardHeader>

      <CardContent className="p-0">
        {/* Loading State */}
        {isLoading && (
          <div className="p-12 text-center space-y-3">
            <RefreshCw className="w-8 h-8 text-indigo-400 animate-spin mx-auto" />
            <p className="text-sm text-slate-400">Loading verification records...</p>
          </div>
        )}

        {/* Error State */}
        {!isLoading && error && (
          <div className="p-8 text-center space-y-3">
            <div className="w-12 h-12 rounded-full bg-rose-500/10 text-rose-400 flex items-center justify-center mx-auto border border-rose-500/20">
              <ShieldAlert className="w-6 h-6" />
            </div>
            <p className="text-sm font-semibold text-rose-400">{error}</p>
            {onRetry && (
              <Button size="sm" variant="outline" onClick={onRetry} className="mt-2">
                Retry Connection
              </Button>
            )}
          </div>
        )}

        {/* Empty State */}
        {!isLoading && !error && filteredAndSorted.length === 0 && (
          <EmptyState
            icon={Search}
            title={records.length === 0 ? "No Verifications Found" : "No Matching Results"}
            description={
              records.length === 0
                ? "Perform your first single or bulk verification to build your deliverability audit history."
                : "No email records match your active search and filter criteria."
            }
          />
        )}

        {/* Results Table */}
        {!isLoading && !error && paginatedRecords.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/70 text-slate-400 text-xs uppercase font-mono tracking-wider border-b border-slate-800/80">
                <tr>
                  <th
                    onClick={() => handleSort("email")}
                    className="py-3.5 px-6 cursor-pointer hover:text-slate-200 transition select-none"
                  >
                    <div className="flex items-center gap-1.5">
                      <span>Email Address</span>
                      {sortField === "email" ? (
                        sortOrder === "asc" ? <ArrowUp className="w-3.5 h-3.5 text-indigo-400" /> : <ArrowDown className="w-3.5 h-3.5 text-indigo-400" />
                      ) : (
                        <ArrowUpDown className="w-3.5 h-3.5 text-slate-600" />
                      )}
                    </div>
                  </th>
                  <th
                    onClick={() => handleSort("status")}
                    className="py-3.5 px-6 cursor-pointer hover:text-slate-200 transition select-none"
                  >
                    <div className="flex items-center gap-1.5">
                      <span>Status</span>
                      {sortField === "status" ? (
                        sortOrder === "asc" ? <ArrowUp className="w-3.5 h-3.5 text-indigo-400" /> : <ArrowDown className="w-3.5 h-3.5 text-indigo-400" />
                      ) : (
                        <ArrowUpDown className="w-3.5 h-3.5 text-slate-600" />
                      )}
                    </div>
                  </th>
                  <th
                    onClick={() => handleSort("score")}
                    className="py-3.5 px-6 cursor-pointer hover:text-slate-200 transition select-none"
                  >
                    <div className="flex items-center gap-1.5">
                      <span>Score</span>
                      {sortField === "score" ? (
                        sortOrder === "asc" ? <ArrowUp className="w-3.5 h-3.5 text-indigo-400" /> : <ArrowDown className="w-3.5 h-3.5 text-indigo-400" />
                      ) : (
                        <ArrowUpDown className="w-3.5 h-3.5 text-slate-600" />
                      )}
                    </div>
                  </th>
                  <th
                    onClick={() => handleSort("freshness")}
                    className="py-3.5 px-6 cursor-pointer hover:text-slate-200 transition select-none"
                  >
                    <div className="flex items-center gap-1.5">
                      <span>Freshness</span>
                      {sortField === "freshness" ? (
                        sortOrder === "asc" ? <ArrowUp className="w-3.5 h-3.5 text-indigo-400" /> : <ArrowDown className="w-3.5 h-3.5 text-indigo-400" />
                      ) : (
                        <ArrowUpDown className="w-3.5 h-3.5 text-slate-600" />
                      )}
                    </div>
                  </th>
                  <th className="py-3.5 px-6">Domain & Provider</th>
                  <th className="py-3.5 px-6">Risk Signals</th>
                  <th className="py-3.5 px-6 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60 font-sans">
                {paginatedRecords.map((record, index) => {
                  const fresh = getRecordFreshness(record);
                  return (
                    <tr
                      key={record.id || `${record.email}_${index}`}
                      className="hover:bg-slate-800/40 transition group cursor-pointer"
                      onClick={() => onInspect?.(record)}
                    >
                      {/* Email */}
                      <td className="py-4 px-6">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span className="font-mono text-xs font-semibold text-slate-100 group-hover:text-indigo-300 transition">
                            {record.email}
                          </span>
                          {record.change_detection?.has_changed && (
                            <span
                              className="text-[10px] px-1.5 py-0.2 rounded font-mono font-bold bg-amber-500/10 text-amber-400 border border-amber-500/20"
                              title={`Transition: ${record.change_detection.previous_status} → ${record.change_detection.current_status}`}
                            >
                              Shift
                            </span>
                          )}
                          {record.is_cached && (
                            <span
                              className="text-[10px] px-1.5 py-0.2 rounded font-mono font-bold bg-indigo-500/10 text-indigo-400 border border-indigo-500/20"
                              title="Returned from fresh cache (0 credits deducted)"
                            >
                              Cached
                            </span>
                          )}
                        </div>
                        {record.reason && (
                          <p className="text-[11px] text-slate-500 truncate max-w-xs mt-0.5">
                            {record.reason}
                          </p>
                        )}
                      </td>

                      {/* Status Badge */}
                      <td className="py-4 px-6">{getStatusBadge(record.status)}</td>

                      {/* Score */}
                      <td className="py-4 px-6">{getScoreBadge(record.score)}</td>

                      {/* Freshness Badge with Age */}
                      <td className="py-4 px-6">
                        <div className="flex flex-col gap-0.5">
                          {getFreshnessBadge(record)}
                          {fresh.state === "stale" && (
                            <span className="text-[10px] text-rose-400/80 font-mono">
                              Reverify advised
                            </span>
                          )}
                        </div>
                      </td>

                      {/* Domain & Provider */}
                      <td className="py-4 px-6">
                        <div className="text-xs text-slate-300 font-mono font-medium">
                          {record.domain || "—"}
                        </div>
                        <div className="text-[11px] text-slate-500">
                          {record.provider || "Standard Provider"}
                        </div>
                      </td>

                      {/* Risk Signals */}
                      <td className="py-4 px-6">
                        <div className="flex items-center gap-1 flex-wrap">
                          {record.is_disposable && (
                            <span className="px-1.5 py-0.5 rounded text-[10px] font-bold uppercase bg-rose-500/20 text-rose-300 border border-rose-500/30">
                              Disposable
                            </span>
                          )}
                          {record.is_role && (
                            <span className="px-1.5 py-0.5 rounded text-[10px] font-bold uppercase bg-amber-500/20 text-amber-300 border border-amber-500/30">
                              Role
                            </span>
                          )}
                          {record.is_catch_all && (
                            <span className="px-1.5 py-0.5 rounded text-[10px] font-bold uppercase bg-purple-500/20 text-purple-300 border border-purple-500/30">
                              Catch-all
                            </span>
                          )}
                          {!record.is_disposable && !record.is_role && !record.is_catch_all && (
                            <span className="text-xs text-slate-500">Clean</span>
                          )}
                        </div>
                      </td>

                      {/* Actions: Reverify + Inspect */}
                      <td className="py-4 px-6 text-right" onClick={(e) => e.stopPropagation()}>
                        <div className="flex items-center justify-end gap-1.5">
                          {onReverify && (
                            <Button
                              variant="outline"
                              size="sm"
                              disabled={reverifyingId === (record.id || record.email)}
                              onClick={(e) => handleReverifyClick(e, record)}
                              className={`text-[11px] h-7 px-2.5 border-slate-700 hover:text-white ${
                                fresh.state === "stale"
                                  ? "border-rose-500/30 text-rose-300 bg-rose-500/10 hover:bg-rose-500/20"
                                  : "text-slate-300 bg-slate-900/60"
                              }`}
                              title={
                                fresh.state === "stale"
                                  ? "Reverify stale email address (1 credit)"
                                  : "Force fresh reverification (1 credit)"
                              }
                            >
                              <RotateCcw
                                className={`w-3 h-3 mr-1 ${
                                  reverifyingId === (record.id || record.email)
                                    ? "animate-spin text-indigo-400"
                                    : ""
                                }`}
                              />
                              <span>Reverify</span>
                            </Button>
                          )}

                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => onInspect?.(record)}
                            className="text-xs text-indigo-400 hover:text-indigo-300 hover:bg-indigo-950/40 h-7 px-2"
                          >
                            Inspect
                            <ExternalLink className="w-3.5 h-3.5 ml-1" />
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        {/* Pagination Bar */}
        {!isLoading && !error && totalItems > 0 && (
          <div className="p-4 border-t border-slate-800/60 flex flex-col sm:flex-row items-center justify-between gap-3 text-xs text-slate-400">
            {/* Page Size & Record Range */}
            <div className="flex items-center gap-2">
              <span>Showing</span>
              <select
                value={pageSize}
                onChange={(e) => {
                  setPageSize(Number(e.target.value));
                  setCurrentPage(1);
                }}
                className="bg-slate-950 border border-slate-800 rounded-lg px-2 py-1 text-slate-300 focus:outline-none"
              >
                <option value={10}>10</option>
                <option value={25}>25</option>
                <option value={50}>50</option>
              </select>
              <span>of {totalItems} records</span>
            </div>

            {/* Page Buttons */}
            <div className="flex items-center gap-2">
              <Button
                variant="outline"
                size="sm"
                disabled={currentPageClamped <= 1}
                onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
                className="h-8 w-8 p-0"
              >
                <ChevronLeft className="w-4 h-4" />
              </Button>

              <span className="font-mono text-slate-300 px-2">
                Page {currentPageClamped} of {totalPages}
              </span>

              <Button
                variant="outline"
                size="sm"
                disabled={currentPageClamped >= totalPages}
                onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
                className="h-8 w-8 p-0"
              >
                <ChevronRight className="w-4 h-4" />
              </Button>
            </div>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
