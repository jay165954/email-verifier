"use client";

import React, { useState, useEffect, Suspense } from "react";
import { useSearchParams } from "next/navigation";
import {
  Globe2,
  Search,
  ShieldCheck,
  ShieldAlert,
  CheckCircle2,
  XCircle,
  AlertTriangle,
  RefreshCw,
  ExternalLink,
  Plus,
  ArrowRight,
  Sparkles,
  X,
} from "lucide-react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { getDomains, getDomainReport, refreshDomain } from "@/lib/api";
import { DomainSummary, DomainIntelligenceReport } from "@/lib/types";
import { DomainIntelligenceView } from "@/components/domain-intelligence-view";

function DomainsContent() {
  const searchParams = useSearchParams();
  const initialLookup = searchParams.get("lookup") || "";

  const [domains, setDomains] = useState<DomainSummary[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [searchTerm, setSearchTerm] = useState("");
  const [probingDomain, setProbingDomain] = useState<string | null>(null);

  // Quick lookup input for any domain
  const [lookupDomain, setLookupDomain] = useState("");
  const [isLookingUp, setIsLookingUp] = useState(false);

  // Selected domain report modal
  const [selectedReport, setSelectedReport] = useState<DomainIntelligenceReport | null>(null);
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [isRefreshingModal, setIsRefreshingModal] = useState(false);

  const fetchDomains = async (query = "") => {
    setIsLoading(true);
    try {
      const data = await getDomains({ limit: 50, search: query });
      setDomains(data.domains || []);
    } catch (err) {
      console.error("Failed to load domains", err);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    const timer = setTimeout(() => {
      fetchDomains(searchTerm);
    }, 300);
    return () => clearTimeout(timer);
  }, [searchTerm]);

  const handleInspectDomain = async (domain: string) => {
    setProbingDomain(domain);
    try {
      const report = await getDomainReport(domain);
      setSelectedReport(report);
      setIsModalOpen(true);
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : "Failed to load domain intelligence");
    } finally {
      setProbingDomain(null);
    }
  };

  // If query parameter lookup exists on initial load, auto-probe
  useEffect(() => {
    if (initialLookup) {
      handleInspectDomain(initialLookup);
    }
  }, [initialLookup]);

  const handleQuickLookup = async (e: React.FormEvent) => {
    e.preventDefault();
    const clean = lookupDomain.trim().toLowerCase().replace(/^@/, "");
    if (!clean) return;

    setIsLookingUp(true);
    try {
      const report = await getDomainReport(clean);
      setSelectedReport(report);
      setIsModalOpen(true);
      setLookupDomain("");
      fetchDomains(searchTerm);
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : "Failed to analyze domain");
    } finally {
      setIsLookingUp(false);
    }
  };

  const handleRefreshModalReport = async () => {
    if (!selectedReport) return;
    setIsRefreshingModal(true);
    try {
      const updated = await refreshDomain(selectedReport.domain);
      setSelectedReport(updated);
      fetchDomains(searchTerm);
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : "Failed to refresh domain signals");
    } finally {
      setIsRefreshingModal(false);
    }
  };

  return (
    <div className="max-w-6xl mx-auto space-y-8">
      {/* Top Header */}
      <div className="flex flex-col md:flex-row md:items-center justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold tracking-tight text-slate-100 flex items-center gap-2.5">
            <Globe2 className="w-8 h-8 text-indigo-400" />
            <span>Domain Intelligence & Deliverability</span>
          </h1>
          <p className="text-slate-400 mt-1 text-sm">
            Analyze mail server configurations, MX prioritization, SPF/DMARC alignment, and catch-all policies.
          </p>
        </div>

        {/* Quick Lookup Bar */}
        <form onSubmit={handleQuickLookup} className="flex items-center gap-2 w-full md:w-auto">
          <div className="relative w-full md:w-64">
            <input
              type="text"
              value={lookupDomain}
              onChange={(e) => setLookupDomain(e.target.value)}
              placeholder="Analyze any domain (e.g. apple.com)..."
              className="bg-slate-950 border border-slate-800 rounded-xl px-3 py-2 text-xs text-slate-200 placeholder-slate-500 focus:outline-none focus:ring-1 focus:ring-indigo-500 w-full"
            />
          </div>
          <Button
            type="submit"
            size="sm"
            disabled={isLookingUp || !lookupDomain.trim()}
            className="text-xs bg-indigo-600 hover:bg-indigo-500 text-white shrink-0 h-9 gap-1.5"
          >
            {isLookingUp ? (
              <RefreshCw className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Sparkles className="w-3.5 h-3.5" />
            )}
            <span>Probe Domain</span>
          </Button>
        </form>
      </div>

      {/* Filter / Search Row */}
      <div className="flex items-center justify-between gap-4">
        <div className="relative w-full sm:w-80">
          <Search className="w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            type="text"
            value={searchTerm}
            onChange={(e) => setSearchTerm(e.target.value)}
            placeholder="Search tracked domains or mail providers..."
            className="bg-slate-950 border border-slate-800 rounded-xl pl-9 pr-4 py-2 text-xs text-slate-200 placeholder-slate-500 focus:outline-none focus:ring-1 focus:ring-indigo-500 w-full"
          />
        </div>

        <span className="text-xs font-mono text-slate-500">
          {domains.length} Domain Profiles Tracked
        </span>
      </div>

      {/* Loading Skeleton */}
      {isLoading && (
        <Card className="border-slate-800 bg-slate-900/60 p-12 text-center space-y-3">
          <RefreshCw className="w-8 h-8 text-indigo-400 animate-spin mx-auto" />
          <p className="text-sm font-semibold text-slate-200">
            Fetching domain intelligence telemetry...
          </p>
        </Card>
      )}

      {/* Domain Cards Grid */}
      {!isLoading && (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6">
          {domains.map((item) => (
            <Card
              key={item.domain}
              onClick={() => handleInspectDomain(item.domain)}
              className="hover:border-slate-700 hover:bg-slate-900/70 transition flex flex-col justify-between cursor-pointer group"
            >
              <CardHeader className="pb-3">
                <div className="flex items-start justify-between">
                  <div>
                    <h3 className="font-bold text-lg text-slate-100 font-mono group-hover:text-indigo-300 transition">
                      {item.domain}
                    </h3>
                    <p className="text-xs text-slate-400 mt-0.5">{item.mail_provider}</p>
                  </div>

                  <div className="text-right">
                    <span
                      className={`text-xl font-bold font-mono ${
                        item.health_score >= 80
                          ? "text-emerald-400"
                          : item.health_score >= 50
                          ? "text-amber-400"
                          : "text-rose-400"
                      }`}
                    >
                      {item.health_score}%
                    </span>
                    <span className="text-[10px] text-slate-500 block">Health Index</span>
                  </div>
                </div>
              </CardHeader>

              <CardContent className="space-y-4">
                {/* Protocol Badges */}
                <div className="grid grid-cols-2 gap-2 text-xs">
                  <div className="p-2.5 rounded-lg bg-slate-950/60 border border-slate-800/80 flex items-center justify-between">
                    <span className="text-slate-400 text-[11px]">MX Exchanger:</span>
                    {item.has_mx ? (
                      <span className="text-emerald-400 font-semibold flex items-center text-[11px]">
                        <CheckCircle2 className="w-3.5 h-3.5 mr-1" /> Active
                      </span>
                    ) : (
                      <span className="text-rose-400 font-semibold flex items-center text-[11px]">
                        <XCircle className="w-3.5 h-3.5 mr-1" /> Missing
                      </span>
                    )}
                  </div>

                  <div className="p-2.5 rounded-lg bg-slate-950/60 border border-slate-800/80 flex items-center justify-between">
                    <span className="text-slate-400 text-[11px]">SPF Record:</span>
                    {item.has_spf ? (
                      <span className="text-emerald-400 font-semibold flex items-center text-[11px]">
                        <CheckCircle2 className="w-3.5 h-3.5 mr-1" /> Valid
                      </span>
                    ) : (
                      <span className="text-rose-400 font-semibold flex items-center text-[11px]">
                        <XCircle className="w-3.5 h-3.5 mr-1" /> Missing
                      </span>
                    )}
                  </div>

                  <div className="p-2.5 rounded-lg bg-slate-950/60 border border-slate-800/80 flex items-center justify-between">
                    <span className="text-slate-400 text-[11px]">DMARC Policy:</span>
                    {item.has_dmarc ? (
                      <span className="text-emerald-400 font-semibold flex items-center text-[11px]">
                        <CheckCircle2 className="w-3.5 h-3.5 mr-1" /> Active
                      </span>
                    ) : (
                      <span className="text-rose-400 font-semibold flex items-center text-[11px]">
                        <XCircle className="w-3.5 h-3.5 mr-1" /> Missing
                      </span>
                    )}
                  </div>

                  <div className="p-2.5 rounded-lg bg-slate-950/60 border border-slate-800/80 flex items-center justify-between">
                    <span className="text-slate-400 text-[11px]">Catch-All:</span>
                    <span
                      className={`text-[11px] font-semibold ${
                        item.catch_all_likely ? "text-amber-400" : "text-slate-300"
                      }`}
                    >
                      {item.catch_all_likely ? "Likely" : "Unlikely"}
                    </span>
                  </div>
                </div>

                {/* Footer Action */}
                <div className="pt-2 flex items-center justify-between border-t border-slate-800/60 text-xs">
                  <span className="text-[11px] text-slate-500 font-mono">
                    {item.total_verified.toLocaleString()} verified
                  </span>

                  <span className="text-indigo-400 group-hover:text-indigo-300 font-semibold flex items-center gap-1 text-[11px]">
                    <span>View Telemetry</span>
                    <ArrowRight className="w-3.5 h-3.5" />
                  </span>
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      {/* Full Domain Detail Modal */}
      {isModalOpen && selectedReport && (
        <div className="fixed inset-0 z-50 bg-slate-950/80 backdrop-blur-sm flex items-center justify-center p-4 overflow-y-auto">
          <div className="relative w-full max-w-4xl bg-slate-900 border border-slate-800 rounded-2xl shadow-2xl overflow-hidden my-8 max-h-[90vh] flex flex-col">
            {/* Modal Header */}
            <div className="p-4 border-b border-slate-800 flex items-center justify-between bg-slate-950/60 shrink-0">
              <div className="flex items-center gap-2">
                <Globe2 className="w-5 h-5 text-indigo-400" />
                <h3 className="font-bold text-slate-100 font-mono text-base">
                  {selectedReport.domain} &bull; Intelligence Audit
                </h3>
              </div>

              <button
                onClick={() => setIsModalOpen(false)}
                className="text-slate-400 hover:text-slate-100 p-1 rounded-lg hover:bg-slate-800 transition"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            {/* Modal Body */}
            <div className="p-6 overflow-y-auto space-y-6">
              <DomainIntelligenceView
                report={selectedReport}
                onRefresh={handleRefreshModalReport}
                isRefreshing={isRefreshingModal}
              />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default function DomainsPage() {
  return (
    <Suspense
      fallback={
        <div className="max-w-6xl mx-auto p-12 text-center text-slate-400">
          Loading domain intelligence...
        </div>
      }
    >
      <DomainsContent />
    </Suspense>
  );
}
