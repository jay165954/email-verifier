"use client";

import React, { useState, useEffect } from "react";
import { 
  Coins, 
  Sparkles, 
  CreditCard, 
  CheckCircle2, 
  ArrowRight, 
  Clock, 
  Receipt,
  Calculator,
  AlertTriangle,
  RefreshCw,
  ShieldCheck,
  Zap,
  Layers
} from "lucide-react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { 
  getCreditAccount, 
  getCreditPackages, 
  getCreditTransactions, 
  estimateBulkCredits, 
  purchaseCreditPackage 
} from "@/lib/api";
import type { 
  CreditAccount, 
  CreditTransaction, 
  CreditPackage, 
  BulkEstimateResponse 
} from "@/lib/types";

const DEFAULT_PACKAGES: CreditPackage[] = [
  {
    id: "starter_5k",
    name: "Starter Pack",
    credits: 5000,
    price_usd: 29,
    price_formatted: "$29",
    popular: false,
    features: [
      "5,000 Email Verifications",
      "Single & Bulk CSV upload",
      "Full Port 25 SMTP handshake",
      "Never expires",
    ],
  },
  {
    id: "growth_25k",
    name: "Growth Pack",
    credits: 25000,
    price_usd: 99,
    price_formatted: "$99",
    popular: true,
    features: [
      "25,000 Email Verifications",
      "Higher concurrency (16 workers)",
      "Domain intelligence API",
      "Dedicated webhook endpoints",
      "Priority queue processing",
    ],
  },
  {
    id: "scale_100k",
    name: "Scale Pack",
    credits: 100000,
    price_usd: 299,
    price_formatted: "$299",
    popular: false,
    features: [
      "100,000 Email Verifications",
      "Custom SMTP rate limits",
      "Dedicated account engineer",
      "Custom retention policy",
      "99.9% uptime SLA",
    ],
  },
];

export default function CreditsPage() {
  const [account, setAccount] = useState<CreditAccount | null>(null);
  const [packages, setPackages] = useState<CreditPackage[]>(DEFAULT_PACKAGES);
  const [transactions, setTransactions] = useState<CreditTransaction[]>([]);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [purchasingId, setPurchasingId] = useState<string | null>(null);
  const [purchaseNotice, setPurchaseNotice] = useState<string | null>(null);

  // Bulk calculator state
  const [calcInput, setCalcInput] = useState<string>("5000");
  const [calcEstimate, setCalcEstimate] = useState<BulkEstimateResponse | null>(null);
  const [isEstimating, setIsEstimating] = useState<boolean>(false);

  // Load account, catalog, and transactions
  const loadData = async () => {
    setIsLoading(true);
    try {
      const [acc, pkgsResp, txResp] = await Promise.allSettled([
        getCreditAccount(),
        getCreditPackages(),
        getCreditTransactions(20, 0),
      ]);

      if (acc.status === "fulfilled" && acc.value) {
        setAccount(acc.value);
      } else {
        // Fallback default
        setAccount({
          user_id: "demo",
          balance: 100,
          reserved: 0,
          available: 100,
          lifetime_purchased: 100,
          lifetime_consumed: 0,
          updated_at: new Date().toISOString(),
        });
      }

      if (pkgsResp.status === "fulfilled" && pkgsResp.value?.packages?.length > 0) {
        setPackages(pkgsResp.value.packages);
      }

      if (txResp.status === "fulfilled" && txResp.value?.transactions) {
        setTransactions(txResp.value.transactions);
      }
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    loadData();
  }, []);

  // Recalculate bulk estimate
  const handleEstimate = React.useCallback(async (countStr: string) => {
    setCalcInput(countStr);
    const count = parseInt(countStr, 10);
    if (isNaN(count) || count <= 0) {
      setCalcEstimate(null);
      return;
    }

    setIsEstimating(true);
    try {
      const est = await estimateBulkCredits(count);
      setCalcEstimate(est);
    } catch {
      // Local fallback calculation if server unreachable
      const curBal = account ? account.balance : 100;
      setCalcEstimate({
        email_count: count,
        required_credits: count,
        cost_per_email: 1,
        current_balance: curBal,
        reserved_balance: account?.reserved || 0,
        has_sufficient_credits: curBal >= count,
        shortfall: curBal >= count ? 0 : count - curBal,
      });
    } finally {
      setIsEstimating(false);
    }
  }, [account]);

  // Run initial estimate once account is loaded
  useEffect(() => {
    if (account) {
      handleEstimate(calcInput);
    }
  }, [account, calcInput, handleEstimate]);

  // Handle server-enforced package purchase
  const handlePurchase = async (pkg: CreditPackage) => {
    setPurchasingId(pkg.id);
    setPurchaseNotice(null);
    try {
      const resp = await purchaseCreditPackage(pkg.id);
      if (resp.success) {
        setPurchaseNotice(
          `Successfully purchased ${resp.package_name}! Added ${resp.credits_added.toLocaleString()} credits. New balance: ${resp.new_balance.toLocaleString()}.`
        );
        // Refresh live data
        await loadData();
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Purchase failed. Please try again.";
      alert(`Purchase failed: ${msg}`);
    } finally {
      setPurchasingId(null);
    }
  };

  const getTxTypeBadge = (type: string) => {
    switch (type) {
      case "signup_grant":
        return <Badge className="bg-emerald-500/10 text-emerald-400 border-emerald-500/20">Welcome Grant</Badge>;
      case "purchase":
        return <Badge className="bg-indigo-500/10 text-indigo-400 border-indigo-500/20">Package Purchase</Badge>;
      case "single_verification":
        return <Badge className="bg-blue-500/10 text-blue-400 border-blue-500/20">Single Verify</Badge>;
      case "bulk_verification_reserve":
        return <Badge className="bg-amber-500/10 text-amber-400 border-amber-500/20">Bulk Reserve</Badge>;
      case "bulk_verification_refund":
      case "refund":
        return <Badge className="bg-purple-500/10 text-purple-400 border-purple-500/20">Job Refund</Badge>;
      default:
        return <Badge className="bg-slate-500/10 text-slate-400 border-slate-500/20">{type}</Badge>;
    }
  };

  return (
    <div className="max-w-6xl mx-auto space-y-8 pb-12">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold tracking-tight text-slate-100 flex items-center gap-3">
            <span>Credits & Usage Billing</span>
            <Badge className="bg-indigo-500/10 text-indigo-400 border-indigo-500/20 text-xs">
              Live Ledger
            </Badge>
          </h1>
          <p className="text-slate-400 mt-1">
            Server-enforced double-entry ledger with atomic balance protection, zero negative balances, and automatic bulk refunds.
          </p>
        </div>

        <Button 
          variant="outline" 
          size="sm" 
          onClick={loadData} 
          disabled={isLoading}
          className="border-slate-800 hover:bg-slate-800 text-slate-300 w-fit"
        >
          <RefreshCw className={`w-4 h-4 mr-2 ${isLoading ? "animate-spin text-indigo-400" : ""}`} />
          <span>Sync Ledger</span>
        </Button>
      </div>

      {purchaseNotice && (
        <div className="p-4 rounded-2xl bg-emerald-500/10 border border-emerald-500/30 text-emerald-300 flex items-center justify-between text-sm animate-in fade-in slide-in-from-top-2">
          <div className="flex items-center gap-3">
            <CheckCircle2 className="w-5 h-5 text-emerald-400 flex-shrink-0" />
            <span>{purchaseNotice}</span>
          </div>
          <button 
            onClick={() => setPurchaseNotice(null)} 
            className="text-xs text-emerald-400/80 hover:text-emerald-300 underline ml-4"
          >
            Dismiss
          </button>
        </div>
      )}

      {/* Balance Summary Header Cards */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-5">
        <div className="p-6 rounded-3xl bg-gradient-to-br from-indigo-900/40 via-slate-900 to-indigo-950/40 border border-indigo-500/30 backdrop-blur-md relative overflow-hidden">
          <div className="flex items-center justify-between mb-2">
            <span className="text-xs font-semibold text-indigo-300 uppercase tracking-wider">
              Available Verification Balance
            </span>
            <Coins className="w-5 h-5 text-indigo-400" />
          </div>
          <div className="text-4xl font-extrabold text-white font-mono flex items-baseline space-x-2">
            <span>{account ? account.balance.toLocaleString() : "..."}</span>
            <span className="text-xs font-sans text-slate-400">credits</span>
          </div>
          <p className="text-xs text-slate-400 mt-2 flex items-center gap-1.5">
            <ShieldCheck className="w-3.5 h-3.5 text-emerald-400" />
            <span>1 credit = 1 full mailbox verification (0 for fresh cache)</span>
          </p>
        </div>

        <div className="p-6 rounded-3xl bg-slate-900/60 border border-slate-800 backdrop-blur-md">
          <div className="flex items-center justify-between mb-2">
            <span className="text-xs font-semibold text-amber-300 uppercase tracking-wider">
              Reserved for Active Jobs
            </span>
            <Clock className="w-5 h-5 text-amber-400" />
          </div>
          <div className="text-4xl font-extrabold text-white font-mono flex items-baseline space-x-2">
            <span>{account ? account.reserved.toLocaleString() : "0"}</span>
            <span className="text-xs font-sans text-slate-400">credits</span>
          </div>
          <p className="text-xs text-slate-400 mt-2">
            Atomically held during bulk verification; unverified emails automatically refunded.
          </p>
        </div>

        <div className="p-6 rounded-3xl bg-slate-900/60 border border-slate-800 backdrop-blur-md">
          <div className="flex items-center justify-between mb-2">
            <span className="text-xs font-semibold text-slate-300 uppercase tracking-wider">
              Lifetime Consumed
            </span>
            <Zap className="w-5 h-5 text-emerald-400" />
          </div>
          <div className="text-4xl font-extrabold text-white font-mono flex items-baseline space-x-2">
            <span>{account ? account.lifetime_consumed.toLocaleString() : "0"}</span>
            <span className="text-xs font-sans text-slate-400">emails</span>
          </div>
          <p className="text-xs text-slate-400 mt-2">
            Lifetime purchased: <span className="font-mono text-slate-300 font-semibold">{account ? account.lifetime_purchased.toLocaleString() : "0"}</span>
          </p>
        </div>
      </div>

      {/* Bulk Cost Calculator Tool */}
      <Card className="border-indigo-500/20 bg-slate-900/40 backdrop-blur-md">
        <CardHeader className="pb-4">
          <CardTitle className="text-lg flex items-center gap-2">
            <Calculator className="w-5 h-5 text-indigo-400" />
            <span>Pre-Flight Bulk Credit Calculator</span>
          </CardTitle>
          <CardDescription>
            Real-time backend cost calculation. Backend determines exact cost based on row count — never trusted from client payloads.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <div className="flex flex-col md:flex-row md:items-center gap-6">
            <div className="flex-1 space-y-2">
              <label className="text-xs text-slate-300 font-medium">
                Enter Estimated Email List Size:
              </label>
              <div className="flex items-center gap-3">
                <input
                  type="number"
                  min="1"
                  step="500"
                  value={calcInput}
                  onChange={(e) => handleEstimate(e.target.value)}
                  className="bg-slate-950 border border-slate-800 rounded-xl px-4 py-2.5 text-white font-mono text-base w-48 focus:outline-none focus:border-indigo-500"
                />
                <div className="flex gap-2">
                  {["1000", "5000", "25000"].map((preset) => (
                    <button
                      key={preset}
                      onClick={() => handleEstimate(preset)}
                      className="px-3 py-1.5 rounded-lg text-xs font-mono bg-slate-800/60 hover:bg-slate-800 text-slate-300 border border-slate-700/50 transition"
                    >
                      {parseInt(preset).toLocaleString()}
                    </button>
                  ))}
                </div>
              </div>
            </div>

            {calcEstimate && (
              <div className="p-4 rounded-2xl bg-slate-950/70 border border-slate-800 flex items-center gap-6">
                <div>
                  <span className="text-[11px] text-slate-400 uppercase tracking-wider block font-mono">
                    Required Credits
                  </span>
                  <div className="text-2xl font-bold font-mono text-white">
                    {calcEstimate.required_credits.toLocaleString()}
                  </div>
                  <span className="text-[11px] text-slate-400 font-mono">1 credit / email</span>
                </div>

                <div className="h-10 w-px bg-slate-800" />

                <div>
                  <span className="text-[11px] text-slate-400 uppercase tracking-wider block font-mono">
                    Balance Sufficiency
                  </span>
                  {calcEstimate.has_sufficient_credits ? (
                    <div className="flex items-center gap-1.5 text-emerald-400 font-semibold text-sm mt-0.5">
                      <CheckCircle2 className="w-4 h-4" />
                      <span>Sufficient Balance</span>
                    </div>
                  ) : (
                    <div className="flex items-center gap-1.5 text-rose-400 font-semibold text-sm mt-0.5">
                      <AlertTriangle className="w-4 h-4" />
                      <span>Need {calcEstimate.shortfall.toLocaleString()} more</span>
                    </div>
                  )}
                  <span className="text-[11px] text-slate-400 font-mono">
                    Current: {calcEstimate.current_balance.toLocaleString()}
                  </span>
                </div>
              </div>
            )}
          </div>
        </CardContent>
      </Card>

      {/* Pricing Packages */}
      <div>
        <div className="mb-4">
          <h2 className="text-xl font-bold text-white">Official Credit Packages</h2>
          <p className="text-xs text-slate-400 mt-0.5">
            Backend-authorized package IDs. Verified and credited via atomic database transactions.
          </p>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
          {packages.map((pkg) => (
            <Card
              key={pkg.id}
              className={`flex flex-col justify-between relative transition-all duration-200 ${
                pkg.popular
                  ? "border-indigo-500 shadow-xl shadow-indigo-500/10 bg-slate-900/90"
                  : "border-slate-800 bg-slate-900/40"
              }`}
            >
              {pkg.popular && (
                <div className="absolute -top-3 left-1/2 -translate-x-1/2 px-3 py-0.5 rounded-full bg-gradient-to-r from-indigo-500 to-purple-600 text-white font-semibold text-[10px] uppercase tracking-wider shadow-md">
                  Most Popular
                </div>
              )}

              <CardHeader>
                <CardTitle className="text-lg text-slate-100">{pkg.name}</CardTitle>
                <div className="mt-4 flex items-baseline space-x-1">
                  <span className="text-3xl font-extrabold text-white font-mono">{pkg.price_formatted}</span>
                  <span className="text-xs text-slate-400">one-time</span>
                </div>
                <p className="text-xs text-indigo-400 font-mono mt-1 font-semibold">
                  {pkg.credits.toLocaleString()} verification credits
                </p>
              </CardHeader>

              <CardContent className="space-y-4">
                <ul className="space-y-2.5 text-xs text-slate-300">
                  {pkg.features.map((feat) => (
                    <li key={feat} className="flex items-center space-x-2">
                      <CheckCircle2 className="w-4 h-4 text-emerald-400 flex-shrink-0" />
                      <span>{feat}</span>
                    </li>
                  ))}
                </ul>

                <div className="pt-4 border-t border-slate-800/80">
                  <Button
                    onClick={() => handlePurchase(pkg)}
                    disabled={purchasingId !== null}
                    variant={pkg.popular ? "primary" : "secondary"}
                    className="w-full relative"
                  >
                    {purchasingId === pkg.id ? (
                      <span className="flex items-center gap-2">
                        <RefreshCw className="w-4 h-4 animate-spin" />
                        <span>Processing...</span>
                      </span>
                    ) : (
                      <span className="flex items-center justify-center gap-1.5">
                        <span>Purchase Package</span>
                        <ArrowRight className="w-4 h-4" />
                      </span>
                    )}
                  </Button>
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      </div>

      {/* Transaction History Ledger */}
      <Card className="border-slate-800 bg-slate-900/50 backdrop-blur-md">
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="flex items-center space-x-2">
                <Receipt className="w-5 h-5 text-indigo-400" />
                <span>Credit Transaction Audit Ledger</span>
              </CardTitle>
              <CardDescription>
                Immutable double-entry audit trail tracking grants, purchases, verifications, and refunds.
              </CardDescription>
            </div>
            <span className="text-xs font-mono text-slate-400">
              {transactions.length} recorded events
            </span>
          </div>
        </CardHeader>

        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/80 text-slate-400 text-xs uppercase font-mono tracking-wider border-b border-slate-800">
                <tr>
                  <th className="py-3.5 px-6">Description</th>
                  <th className="py-3.5 px-6">Event Type</th>
                  <th className="py-3.5 px-6">Credits Change</th>
                  <th className="py-3.5 px-6">Balance After</th>
                  <th className="py-3.5 px-6 text-right">Timestamp</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60">
                {transactions.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="py-8 text-center text-slate-400 text-xs">
                      No transactions recorded yet.
                    </td>
                  </tr>
                ) : (
                  transactions.map((tx) => (
                    <tr key={tx.id} className="hover:bg-slate-900/80 transition">
                      <td className="py-4 px-6 text-slate-200 font-medium">
                        <div>{tx.description}</div>
                        {tx.reference_id && (
                          <span className="text-[11px] font-mono text-slate-400">
                            ref: {tx.reference_id}
                          </span>
                        )}
                      </td>
                      <td className="py-4 px-6">
                        {getTxTypeBadge(tx.type)}
                      </td>
                      <td className="py-4 px-6 font-mono font-bold">
                        <span className={tx.amount > 0 ? "text-emerald-400" : "text-rose-400"}>
                          {tx.amount > 0 ? `+${tx.amount.toLocaleString()}` : tx.amount.toLocaleString()}
                        </span>
                      </td>
                      <td className="py-4 px-6 font-mono text-xs text-slate-300">
                        {tx.balance_after.toLocaleString()}
                      </td>
                      <td className="py-4 px-6 text-xs text-slate-400 text-right font-mono">
                        {new Date(tx.created_at).toLocaleString()}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
