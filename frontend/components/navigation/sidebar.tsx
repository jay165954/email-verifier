"use client";

import React, { useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { 
  ShieldCheck, 
  LayoutDashboard, 
  Mail, 
  FileSpreadsheet, 
  History, 
  Globe2, 
  Send, 
  KeyRound, 
  Webhook, 
  Coins, 
  Settings, 
  Menu, 
  X, 
  Sparkles 
} from "lucide-react";
import { MOCK_METRICS } from "@/lib/mock-data";

export function Sidebar() {
  const pathname = usePathname();
  const [mobileOpen, setMobileOpen] = useState(false);

  const navItems = [
    { name: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
    { name: "Single Verify", href: "/verify", icon: Mail },
    { name: "Bulk Verification", href: "/bulk", icon: FileSpreadsheet },
    { name: "Verification History", href: "/history", icon: History },
    { name: "Domain Intelligence", href: "/domains", icon: Globe2 },
    { name: "Campaign Pre-Flight", href: "/campaign", icon: Send },
    { name: "API Keys", href: "/api", icon: KeyRound },
    { name: "Webhooks", href: "/webhooks", icon: Webhook },
    { name: "Credits & Billing", href: "/credits", icon: Coins },
    { name: "Settings", href: "/settings", icon: Settings },
  ];

  return (
    <>
      {/* Mobile Menu Button */}
      <button
        onClick={() => setMobileOpen(!mobileOpen)}
        className="lg:hidden fixed top-3 left-4 z-50 p-2 rounded-xl bg-slate-900 border border-slate-800 text-slate-300 hover:text-white"
        aria-label="Toggle Navigation"
      >
        {mobileOpen ? <X className="w-5 h-5" /> : <Menu className="w-5 h-5" />}
      </button>

      {/* Backdrop for mobile */}
      {mobileOpen && (
        <div
          className="lg:hidden fixed inset-0 z-40 bg-slate-950/80 backdrop-blur-sm"
          onClick={() => setMobileOpen(false)}
        />
      )}

      {/* Sidebar Container */}
      <aside
        className={`fixed lg:sticky top-0 left-0 z-40 h-screen w-64 border-r border-slate-800/80 bg-slate-950/95 backdrop-blur-md flex flex-col justify-between p-4 transition-transform duration-300 ease-in-out lg:translate-x-0 ${
          mobileOpen ? "translate-x-0" : "-translate-x-full"
        }`}
      >
        <div>
          {/* Logo Brand */}
          <Link
            href="/dashboard"
            onClick={() => setMobileOpen(false)}
            className="flex items-center space-x-2.5 px-3 py-3 mb-5"
          >
            <div className="w-10 h-10 rounded-xl bg-gradient-to-tr from-blue-600 to-indigo-600 border border-indigo-400/30 flex items-center justify-center text-white font-bold shadow-md shadow-indigo-500/20">
              <ShieldCheck className="w-6 h-6" />
            </div>
            <div>
              <div className="font-bold text-base tracking-tight text-white flex items-center space-x-1.5">
                <span>Email Verifier</span>
                <span className="text-xs px-1.5 py-0.2 rounded bg-indigo-500/20 text-indigo-400 border border-indigo-500/30 font-mono">PRO</span>
              </div>
              <p className="text-[11px] text-slate-400">Enterprise Intelligence</p>
            </div>
          </Link>

          {/* Credits Summary Card */}
          <div className="mx-2 mb-5 p-3.5 rounded-2xl bg-gradient-to-br from-slate-900 to-slate-900/60 border border-indigo-900/40 relative overflow-hidden">
            <div className="flex items-center justify-between">
              <span className="text-[11px] font-semibold text-slate-400 uppercase tracking-wider">
                Credits Balance
              </span>
              <Sparkles className="w-4 h-4 text-indigo-400" />
            </div>
            <div className="mt-2 flex items-baseline justify-between">
              <span className="text-xl font-extrabold text-white font-mono">
                {MOCK_METRICS.credits_remaining.toLocaleString()}
              </span>
              <Link
                href="/credits"
                onClick={() => setMobileOpen(false)}
                className="text-xs text-indigo-400 hover:text-indigo-300 font-semibold"
              >
                Top up &rarr;
              </Link>
            </div>
            {/* Usage Progress */}
            <div className="w-full bg-slate-800 h-1.5 rounded-full mt-2.5 overflow-hidden">
              <div
                className="bg-gradient-to-r from-blue-500 to-indigo-500 h-full rounded-full"
                style={{ width: `${(MOCK_METRICS.credits_remaining / MOCK_METRICS.credits_total) * 100}%` }}
              />
            </div>
          </div>

          {/* Navigation Links */}
          <nav className="space-y-1">
            {navItems.map((item) => {
              const Icon = item.icon;
              const isActive = pathname === item.href;
              return (
                <Link
                  key={item.name}
                  href={item.href}
                  onClick={() => setMobileOpen(false)}
                  className={`flex items-center space-x-3 px-3.5 py-2.5 rounded-xl text-sm font-medium transition ${
                    isActive
                      ? "bg-gradient-to-r from-blue-600/20 to-indigo-600/20 text-white border border-indigo-500/30 shadow-sm"
                      : "text-slate-400 hover:text-slate-200 hover:bg-slate-900/60"
                  }`}
                >
                  <Icon
                    className={`w-4 h-4 flex-shrink-0 ${
                      isActive ? "text-indigo-400" : "text-slate-500"
                    }`}
                  />
                  <span>{item.name}</span>
                </Link>
              );
            })}
          </nav>
        </div>

        {/* Footer Account Status */}
        <div className="border-t border-slate-800/80 pt-3 px-2">
          <div className="flex items-center space-x-3 p-2 rounded-xl bg-slate-900/40 border border-slate-800/60">
            <div className="w-8 h-8 rounded-full bg-gradient-to-tr from-indigo-500 to-purple-600 text-white flex items-center justify-center font-bold text-xs">
              JD
            </div>
            <div className="flex-1 min-w-0">
              <p className="text-xs font-semibold text-slate-200 truncate">Jane Doe</p>
              <p className="text-[11px] text-slate-500 truncate">jane@acme.com</p>
            </div>
          </div>
        </div>
      </aside>
    </>
  );
}
