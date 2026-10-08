"use client";

import React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Sparkles, Activity, Plus } from "lucide-react";
import { Button } from "../ui/button";

export function Navbar() {
  const pathname = usePathname();

  const getPageTitle = (path: string) => {
    switch (path) {
      case "/dashboard":
        return "Executive Overview";
      case "/verify":
        return "Single Email Verification";
      case "/bulk":
        return "High-Throughput Bulk Cleaning";
      case "/history":
        return "Verification History & Logs";
      case "/domains":
        return "Domain Deliverability Intelligence";
      case "/campaign":
        return "Campaign Pre-Flight Simulator";
      case "/api":
        return "Developer API & Access Keys";
      case "/webhooks":
        return "Webhook Event Subscriptions";
      case "/credits":
        return "Credit Balance & Billing";
      case "/settings":
        return "Platform Settings";
      default:
        return "Dashboard";
    }
  };

  return (
    <header className="h-16 border-b border-slate-800/80 bg-slate-950/80 backdrop-blur-md sticky top-0 z-30 px-6 flex items-center justify-between">
      <div className="flex items-center space-x-4 pl-10 lg:pl-0">
        <div>
          <h1 className="text-base font-bold text-white tracking-tight">
            {getPageTitle(pathname)}
          </h1>
          <p className="text-[11px] text-slate-400">
            Email Verifier Pro &bull; Production SaaS Console
          </p>
        </div>
      </div>

      <div className="flex items-center space-x-3">
        {/* Mock Data Mode Badge */}
        <div className="hidden sm:flex items-center space-x-1.5 px-2.5 py-1 rounded-full bg-indigo-500/10 border border-indigo-500/20 text-indigo-400 text-xs font-mono">
          <Sparkles className="w-3.5 h-3.5" />
          <span>Interactive Prototype Mode</span>
        </div>

        {/* API Health */}
        <div className="hidden md:flex items-center space-x-1.5 px-2.5 py-1 rounded-full bg-emerald-500/10 border border-emerald-500/20 text-emerald-400 text-xs">
          <Activity className="w-3.5 h-3.5 animate-pulse" />
          <span>Go Engine: Ready</span>
        </div>

        {/* Quick Action */}
        <Link href="/verify">
          <Button size="sm" className="hidden sm:inline-flex">
            <Plus className="w-3.5 h-3.5 mr-1" />
            <span>Verify Email</span>
          </Button>
        </Link>
      </div>
    </header>
  );
}
