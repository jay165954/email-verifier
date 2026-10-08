"use client";

import React, { useState } from "react";
import { 
  User, 
  Building, 
  Mail, 
  ShieldCheck, 
  Moon, 
  Sun, 
  Bell, 
  Trash2, 
  AlertTriangle, 
  Save 
} from "lucide-react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";

export default function SettingsPage() {
  const [fullName, setFullName] = useState("Jane Doe");
  const [company, setCompany] = useState("Acme Corporation");
  const [retentionDays, setRetentionDays] = useState("30");
  const [notifyOnComplete, setNotifyOnComplete] = useState(true);
  const [saved, setSaved] = useState(false);

  const handleSave = (e: React.FormEvent) => {
    e.preventDefault();
    setSaved(true);
    setTimeout(() => setSaved(false), 2000);
  };

  return (
    <div className="max-w-4xl mx-auto space-y-8">
      <div>
        <h1 className="text-3xl font-extrabold tracking-tight text-slate-100">
          Account & Platform Settings
        </h1>
        <p className="text-slate-400 mt-1">
          Configure personal credentials, retention policies, and security alerts.
        </p>
      </div>

      <form onSubmit={handleSave} className="space-y-6">
        {/* Profile Card */}
        <Card>
          <CardHeader>
            <CardTitle>Organization & Profile</CardTitle>
            <CardDescription>
              Basic identity details attached to API requests and team logs.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <div>
                <label className="block text-xs font-semibold text-slate-300 uppercase">
                  Full Name
                </label>
                <input
                  type="text"
                  value={fullName}
                  onChange={(e) => setFullName(e.target.value)}
                  className="mt-1 bg-slate-950 border border-slate-700 block w-full px-3 py-2 rounded-xl text-slate-100 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
                />
              </div>

              <div>
                <label className="block text-xs font-semibold text-slate-300 uppercase">
                  Company Name
                </label>
                <input
                  type="text"
                  value={company}
                  onChange={(e) => setCompany(e.target.value)}
                  className="mt-1 bg-slate-950 border border-slate-700 block w-full px-3 py-2 rounded-xl text-slate-100 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
                />
              </div>
            </div>

            <div>
              <label className="block text-xs font-semibold text-slate-300 uppercase">
                Work Email (Read Only)
              </label>
              <input
                type="email"
                disabled
                value="jane@acme.com"
                className="mt-1 bg-slate-950/40 border border-slate-800 block w-full px-3 py-2 rounded-xl text-slate-400 text-sm cursor-not-allowed font-mono"
              />
            </div>
          </CardContent>
        </Card>

        {/* Data Retention & Privacy Card */}
        <Card>
          <CardHeader>
            <CardTitle>Data Retention & Privacy Controls</CardTitle>
            <CardDescription>
              GDPR-compliant automatic scrubbing of uploaded files and verified records.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div>
              <label className="block text-xs font-semibold text-slate-300 uppercase">
                Auto-Purge Verified Lists from S3
              </label>
              <select
                value={retentionDays}
                onChange={(e) => setRetentionDays(e.target.value)}
                className="mt-1 bg-slate-950 border border-slate-700 block w-full px-3 py-2 rounded-xl text-slate-100 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-500"
              >
                <option value="7">Purge after 7 days (Strict privacy)</option>
                <option value="14">Purge after 14 days</option>
                <option value="30">Purge after 30 days (Recommended)</option>
                <option value="90">Purge after 90 days</option>
              </select>
            </div>

            <div className="flex items-center justify-between p-4 rounded-xl bg-slate-950 border border-slate-800">
              <div className="flex items-center space-x-3">
                <Bell className="w-5 h-5 text-indigo-400" />
                <div>
                  <h4 className="text-sm font-semibold text-slate-200">Email Notifications</h4>
                  <p className="text-xs text-slate-400">Receive alert when bulk jobs finish processing.</p>
                </div>
              </div>
              <input
                type="checkbox"
                checked={notifyOnComplete}
                onChange={(e) => setNotifyOnComplete(e.target.checked)}
                className="w-4 h-4 rounded text-indigo-600 focus:ring-indigo-500 border-slate-700 bg-slate-900"
              />
            </div>
          </CardContent>
        </Card>

        {/* Save Bar */}
        <div className="flex justify-end space-x-3">
          <Button type="submit">
            <Save className="w-4 h-4 mr-2" />
            <span>{saved ? "Saved Changes!" : "Save Settings"}</span>
          </Button>
        </div>

        {/* Danger Zone Card */}
        <Card className="border-rose-500/20 bg-rose-950/10">
          <CardHeader>
            <CardTitle className="text-rose-400 flex items-center space-x-2">
              <AlertTriangle className="w-5 h-5" />
              <span>Danger Zone</span>
            </CardTitle>
            <CardDescription className="text-rose-400/70">
              Irreversible actions affecting your historical data.
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <div className="flex items-center justify-between">
              <div>
                <h4 className="text-sm font-semibold text-slate-200">Purge All Historical Records</h4>
                <p className="text-xs text-slate-400">Permanently delete all verification results and S3 CSV exports.</p>
              </div>
              <Button
                type="button"
                variant="destructive"
                size="sm"
                onClick={() => confirm("Are you sure you want to purge all records?")}
              >
                Purge All Records
              </Button>
            </div>
          </CardContent>
        </Card>
      </form>
    </div>
  );
}
