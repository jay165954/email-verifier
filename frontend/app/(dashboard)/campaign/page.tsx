"use client";

import React, { useState } from "react";
import { 
  Send, 
  ShieldCheck, 
  AlertTriangle, 
  TrendingUp, 
  CheckCircle2, 
  HelpCircle, 
  Sparkles, 
  ArrowRight, 
  RotateCcw 
} from "lucide-react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";

export default function CampaignPreflightPage() {
  const [listName, setListName] = useState("Q4_SaaS_Outbound_Campaign");
  const [listSize, setListSize] = useState(5400);
  const [simulated, setSimulated] = useState(true);

  // Simulated Campaign Projections
  const expectedBounceRate = 1.2; // 1.2%
  const expectedInboxPlacement = 94.8; // 94.8%
  const roleAccountCount = 142;
  const catchAllCount = 280;
  const invalidCount = 65;

  return (
    <div className="max-w-5xl mx-auto space-y-8">
      <div>
        <h1 className="text-3xl font-extrabold tracking-tight text-slate-100">
          Campaign Pre-Flight Deliverability Simulator
        </h1>
        <p className="text-slate-400 mt-1">
          Simulate email campaign bounce risks, predict inbox placement rates, and safeguard domain reputation prior to sending.
        </p>
      </div>

      {/* Main Simulation Overview */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <Card className="lg:col-span-2 border-indigo-500/20">
          <CardHeader>
            <div className="flex items-center justify-between">
              <div>
                <CardTitle>Pre-Flight Simulation Score</CardTitle>
                <CardDescription>
                  Predicted deliverability confidence for &ldquo;{listName}&rdquo; ({listSize.toLocaleString()} recipients)
                </CardDescription>
              </div>
              <Badge variant="deliverable">Ready to Send</Badge>
            </div>
          </CardHeader>

          <CardContent className="space-y-6">
            {/* Health Meter */}
            <div className="p-6 rounded-2xl bg-slate-950 border border-slate-800 flex flex-col sm:flex-row items-center justify-between gap-6">
              <div className="flex items-center space-x-4">
                <div className="w-16 h-16 rounded-2xl bg-emerald-500/10 border border-emerald-500/20 flex items-center justify-center text-emerald-400 font-extrabold text-2xl font-mono">
                  96
                </div>
                <div>
                  <h4 className="font-bold text-slate-100 text-base">Excellent Campaign Health</h4>
                  <p className="text-xs text-slate-400 mt-0.5">
                    Minimal bounce risk detected. Well within ESP threshold (under 2% bounce).
                  </p>
                </div>
              </div>

              <div className="flex sm:flex-col items-center sm:items-end space-x-4 sm:space-x-0 sm:space-y-1 text-xs">
                <span className="text-slate-400">Predicted Bounce Rate:</span>
                <span className="text-lg font-bold font-mono text-emerald-400">{expectedBounceRate}%</span>
              </div>
            </div>

            {/* Core Forecast Metrics */}
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 text-xs">
              <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800">
                <span className="text-slate-400 block mb-1">Expected Inbox Placement</span>
                <span className="text-xl font-bold font-mono text-emerald-400">{expectedInboxPlacement}%</span>
                <p className="text-[10px] text-slate-500 mt-1">Based on domain MX reputation</p>
              </div>

              <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800">
                <span className="text-slate-400 block mb-1">Hard Bounces to Remove</span>
                <span className="text-xl font-bold font-mono text-rose-400">{invalidCount}</span>
                <p className="text-[10px] text-slate-500 mt-1">Confirmed non-existent inboxes</p>
              </div>

              <div className="p-4 rounded-xl bg-slate-950/60 border border-slate-800">
                <span className="text-slate-400 block mb-1">Catch-All / Unverified</span>
                <span className="text-xl font-bold font-mono text-amber-400">{catchAllCount}</span>
                <p className="text-[10px] text-slate-500 mt-1">Recommended to segment</p>
              </div>
            </div>
          </CardContent>
        </Card>

        {/* Action & Recommendations Card */}
        <Card className="flex flex-col justify-between">
          <CardHeader>
            <CardTitle className="text-base">Pre-Flight Checklist</CardTitle>
            <CardDescription>
              Recommendations to optimize sender score
            </CardDescription>
          </CardHeader>

          <CardContent className="space-y-3 text-xs">
            <div className="p-3 rounded-xl bg-slate-950/80 border border-slate-800 flex items-start space-x-2.5">
              <CheckCircle2 className="w-4 h-4 text-emerald-400 flex-shrink-0 mt-0.5" />
              <span className="text-slate-300">
                Zero spam-trap or disposable addresses in this audience.
              </span>
            </div>

            <div className="p-3 rounded-xl bg-slate-950/80 border border-slate-800 flex items-start space-x-2.5">
              <AlertTriangle className="w-4 h-4 text-amber-400 flex-shrink-0 mt-0.5" />
              <span className="text-slate-300">
                {roleAccountCount} role inboxes (`info@`, `sales@`) detected. Segment out for highest CTR.
              </span>
            </div>

            <div className="p-3 rounded-xl bg-slate-950/80 border border-slate-800 flex items-start space-x-2.5">
              <CheckCircle2 className="w-4 h-4 text-emerald-400 flex-shrink-0 mt-0.5" />
              <span className="text-slate-300">
                Google Workspace & Microsoft 365 recipient domains properly balanced.
              </span>
            </div>

            <div className="pt-4 border-t border-slate-800 space-y-2">
              <Button className="w-full">
                <span>Clean & Export Audience</span>
                <ArrowRight className="w-4 h-4 ml-2" />
              </Button>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
