"use client";

import React, { useState } from "react";
import Link from "next/link";
import { 
  ShieldCheck, 
  Mail, 
  ArrowRight, 
  CheckCircle2, 
  Lock, 
  Zap, 
  Server, 
  Coins, 
  Activity, 
  Layers, 
  Sparkles, 
  Globe2 
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";

export default function LandingPage() {
  const [quickEmail, setQuickEmail] = useState("");
  const [demoVerified, setDemoVerified] = useState(false);

  const handleDemo = (e: React.FormEvent) => {
    e.preventDefault();
    if (!quickEmail) return;
    setDemoVerified(true);
  };

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100 flex flex-col selection:bg-indigo-500 selection:text-white">
      {/* Navigation Bar */}
      <header className="border-b border-slate-800/80 bg-slate-950/70 backdrop-blur-md sticky top-0 z-50">
        <div className="max-w-7xl mx-auto px-6 h-16 flex items-center justify-between">
          <div className="flex items-center space-x-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-tr from-blue-600 to-indigo-600 border border-indigo-500/30 flex items-center justify-center text-white font-bold shadow-md shadow-indigo-500/20">
              <ShieldCheck className="w-6 h-6" />
            </div>
            <span className="font-bold text-xl tracking-tight text-white">
              Email Verifier <span className="text-indigo-400">Pro</span>
            </span>
          </div>

          <div className="flex items-center space-x-4">
            <Link href="/login" className="text-sm font-medium text-slate-300 hover:text-white transition">
              Sign In
            </Link>
            <Link href="/signup">
              <Button size="sm" className="shadow-lg shadow-indigo-600/20">
                <span>Start Free</span>
                <ArrowRight className="w-3.5 h-3.5 ml-1" />
              </Button>
            </Link>
          </div>
        </div>
      </header>

      {/* Hero Section */}
      <section className="relative overflow-hidden pt-20 pb-28 px-6">
        {/* Glow ambient background */}
        <div className="absolute top-1/4 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[350px] bg-gradient-to-tr from-blue-600/20 to-purple-600/20 blur-[120px] pointer-events-none rounded-full" />

        <div className="max-w-5xl mx-auto text-center relative z-10">
          <div className="inline-flex items-center space-x-2 px-3.5 py-1 rounded-full bg-indigo-500/10 border border-indigo-500/30 text-indigo-400 text-xs font-semibold mb-6">
            <Sparkles className="w-3.5 h-3.5" />
            <span>Distributed Go Engine &bull; Zero False Precision Architecture</span>
          </div>

          <h1 className="text-4xl sm:text-6xl font-extrabold tracking-tight text-white leading-tight">
            Stop Bounces. Protect Reputation. <br />
            <span className="bg-gradient-to-r from-blue-400 via-indigo-400 to-purple-400 bg-clip-text text-transparent">
              Deliver to the Primary Inbox.
            </span>
          </h1>

          <p className="mt-6 text-lg sm:text-xl text-slate-400 max-w-3xl mx-auto leading-relaxed">
            Enterprise email verification, controlled port 25 SMTP handshakes, 50,000+ burner domain blocklists, and automated S3 bulk stream processing.
          </p>

          {/* Interactive Demo Input Box */}
          <div className="mt-10 max-w-xl mx-auto">
            <form onSubmit={handleDemo} className="p-2 rounded-2xl bg-slate-900/80 border border-slate-700/80 shadow-2xl flex flex-col sm:flex-row gap-2">
              <input
                type="email"
                value={quickEmail}
                onChange={(e) => {
                  setQuickEmail(e.target.value);
                  setDemoVerified(false);
                }}
                placeholder="Enter an email to test (e.g. alex@company.com)..."
                className="bg-transparent flex-1 px-4 py-2.5 text-sm text-slate-100 placeholder-slate-500 focus:outline-none font-mono"
              />
              <Button type="submit">
                <span>Test Deliverability</span>
              </Button>
            </form>

            {demoVerified && (
              <div className="mt-4 p-4 rounded-xl bg-slate-900 border border-emerald-500/30 text-left text-xs flex items-center justify-between animate-in fade-in-50">
                <div className="flex items-center space-x-3">
                  <CheckCircle2 className="w-5 h-5 text-emerald-400" />
                  <div>
                    <span className="font-bold text-slate-200 block font-mono">{quickEmail}</span>
                    <span className="text-slate-400 text-[11px]">Mailbox verified on Google Workspace MX</span>
                  </div>
                </div>
                <div className="text-right">
                  <Badge variant="deliverable">Deliverable</Badge>
                  <span className="text-[10px] text-slate-500 block font-mono mt-0.5">Score: 98%</span>
                </div>
              </div>
            )}
          </div>

          <div className="mt-12 flex flex-wrap items-center justify-center gap-6 text-xs text-slate-400">
            <div className="flex items-center space-x-2">
              <CheckCircle2 className="w-4 h-4 text-emerald-400" />
              <span>100 Free Starter Credits</span>
            </div>
            <div className="flex items-center space-x-2">
              <CheckCircle2 className="w-4 h-4 text-emerald-400" />
              <span>No Credit Card Required</span>
            </div>
            <div className="flex items-center space-x-2">
              <CheckCircle2 className="w-4 h-4 text-emerald-400" />
              <span>Sub-Second API Response</span>
            </div>
          </div>
        </div>
      </section>

      {/* Feature Grid */}
      <section className="py-20 border-t border-slate-900 bg-slate-950/60 px-6">
        <div className="max-w-6xl mx-auto">
          <div className="text-center max-w-2xl mx-auto mb-16">
            <h2 className="text-3xl font-extrabold text-white tracking-tight">
              Built for High-Growth Go & TypeScript Stacks
            </h2>
            <p className="mt-3 text-sm text-slate-400">
              Modern distributed infrastructure engineered to safely verify millions of addresses without mail server throttling.
            </p>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-3 gap-8">
            <div className="p-8 rounded-3xl bg-slate-900/40 border border-slate-800 hover:border-indigo-500/40 transition">
              <div className="w-12 h-12 rounded-2xl bg-blue-500/10 border border-blue-500/20 text-blue-400 flex items-center justify-center mb-5">
                <Server className="w-6 h-6" />
              </div>
              <h3 className="font-bold text-lg text-slate-100">Controlled Port 25 Handshake</h3>
              <p className="mt-2 text-sm text-slate-400 leading-relaxed">
                Connects directly to target mail exchangers with strict per-domain concurrency throttles and randomized catch-all probing.
              </p>
            </div>

            <div className="p-8 rounded-3xl bg-slate-900/40 border border-slate-800 hover:border-indigo-500/40 transition">
              <div className="w-12 h-12 rounded-2xl bg-indigo-500/10 border border-indigo-500/20 text-indigo-400 flex items-center justify-center mb-5">
                <Layers className="w-6 h-6" />
              </div>
              <h3 className="font-bold text-lg text-slate-100">High-Throughput Bulk S3 Stream</h3>
              <p className="mt-2 text-sm text-slate-400 leading-relaxed">
                Upload CSVs up to 500,000 rows directly via presigned S3 URLs, processed in parallel by Redis stream worker daemons.
              </p>
            </div>

            <div className="p-8 rounded-3xl bg-slate-900/40 border border-slate-800 hover:border-indigo-500/40 transition">
              <div className="w-12 h-12 rounded-2xl bg-purple-500/10 border border-purple-500/20 text-purple-400 flex items-center justify-center mb-5">
                <Lock className="w-6 h-6" />
              </div>
              <h3 className="font-bold text-lg text-slate-100">Cryptographic SHA-256 API Keys</h3>
              <p className="mt-2 text-sm text-slate-400 leading-relaxed">
                Programmatic keys are hashed using one-way cryptographic SHA-256 with role-based rate limits and instant revocation.
              </p>
            </div>
          </div>
        </div>
      </section>

      {/* CTA Section */}
      <section className="py-20 px-6">
        <div className="max-w-4xl mx-auto p-12 rounded-3xl bg-gradient-to-r from-blue-900/30 via-indigo-900/40 to-purple-900/30 border border-indigo-500/30 text-center relative overflow-hidden">
          <h2 className="text-3xl font-extrabold text-white tracking-tight">
            Ready to Clean Your Subscriber List?
          </h2>
          <p className="mt-3 text-sm text-slate-300 max-w-xl mx-auto">
            Get started in seconds with our complete SaaS dashboard or connect via REST API.
          </p>
          <div className="mt-8 flex justify-center space-x-4">
            <Link href="/dashboard">
              <Button size="lg" className="shadow-xl shadow-indigo-600/30">
                <span>Open Dashboard Console</span>
                <ArrowRight className="w-4 h-4 ml-2" />
              </Button>
            </Link>
          </div>
        </div>
      </section>

      {/* Footer */}
      <footer className="border-t border-slate-900 py-8 px-6 text-center text-xs text-slate-500">
        Email Verifier Pro &bull; Production Next.js SaaS Architecture &bull; Clean Typography &bull; Blue / Purple Accent
      </footer>
    </div>
  );
}
