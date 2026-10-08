"use client";

import React, { useEffect, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import Link from "next/link";
import { ArrowLeft, RefreshCw, AlertCircle, ShieldAlert } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { VerificationDetailCard } from "@/components/verification-detail-card";
import { SingleVerificationResult } from "@/lib/types";
import { getVerificationById, reverifyRecord } from "@/lib/api";

export default function VerificationDetailPage() {
  const params = useParams();
  const router = useRouter();
  const id = params?.id as string;

  const [result, setResult] = useState<SingleVerificationResult | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const fetchRecord = React.useCallback(async () => {
    if (!id) return;
    setIsLoading(true);
    setError(null);

    try {
      const data = await getVerificationById(id);
      setResult(data);
    } catch (err: unknown) {
      const message =
        err instanceof Error
          ? err.message
          : "Failed to load verification audit record.";
      setError(message);
    } finally {
      setIsLoading(false);
    }
  }, [id]);

  useEffect(() => {
    fetchRecord();
  }, [fetchRecord]);

  const handleReverify = async () => {
    try {
      const updated = await reverifyRecord(id);
      setResult(updated);
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : "Failed to reverify record");
    }
  };

  return (
    <div className="max-w-4xl mx-auto space-y-6">
      {/* Top Navigation */}
      <div className="flex items-center justify-between">
        <Link
          href="/history"
          className="inline-flex items-center text-xs font-semibold text-slate-400 hover:text-slate-100 transition"
        >
          <ArrowLeft className="w-4 h-4 mr-1.5" />
          <span>Back to Verification History</span>
        </Link>

        <Button
          variant="ghost"
          size="sm"
          onClick={() => router.push("/verify")}
          className="text-xs text-indigo-400 hover:text-indigo-300"
        >
          Verify Another Mailbox
        </Button>
      </div>

      {/* Loading Skeleton */}
      {isLoading && (
        <Card className="border-slate-800 bg-slate-900/60 p-12 text-center space-y-3">
          <RefreshCw className="w-8 h-8 text-indigo-400 animate-spin mx-auto" />
          <p className="text-sm font-semibold text-slate-200">
            Fetching verification audit telemetry...
          </p>
          <p className="text-xs text-slate-400 font-mono">Record ID: {id}</p>
        </Card>
      )}

      {/* Error State */}
      {!isLoading && error && (
        <Card className="border-rose-500/30 bg-rose-500/5 p-8 text-center space-y-3">
          <div className="w-12 h-12 rounded-full bg-rose-500/10 text-rose-400 flex items-center justify-center mx-auto border border-rose-500/20">
            <ShieldAlert className="w-6 h-6" />
          </div>
          <h3 className="text-base font-bold text-slate-100">
            Verification Record Not Found
          </h3>
          <p className="text-xs text-slate-400 max-w-md mx-auto">{error}</p>
          <div className="flex items-center justify-center gap-2 pt-2">
            <Button size="sm" variant="outline" onClick={fetchRecord}>
              Retry Fetch
            </Button>
            <Button size="sm" onClick={() => router.push("/history")}>
              View History
            </Button>
          </div>
        </Card>
      )}

      {/* Verification Detail Card with Live Reverify */}
      {!isLoading && !error && result && (
        <VerificationDetailCard
          result={result}
          onReverify={handleReverify}
        />
      )}
    </div>
  );
}
