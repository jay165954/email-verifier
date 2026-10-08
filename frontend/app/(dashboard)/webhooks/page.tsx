"use client";

import React, { useState } from "react";
import { 
  Webhook, 
  Plus, 
  Send, 
  CheckCircle2, 
  XCircle, 
  Clock, 
  ShieldCheck, 
  Trash2, 
  ExternalLink 
} from "lucide-react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Modal } from "@/components/ui/modal";
import { MOCK_WEBHOOKS, WebhookMock } from "@/lib/mock-data";

export default function WebhooksPage() {
  const [webhooks, setWebhooks] = useState<WebhookMock[]>(MOCK_WEBHOOKS);
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [url, setUrl] = useState("");

  const handleCreateWebhook = (e: React.FormEvent) => {
    e.preventDefault();
    if (!url.trim()) return;

    const newWhk: WebhookMock = {
      id: `whk_${Date.now()}`,
      url: url.trim(),
      events: ["job.completed", "job.failed"],
      is_active: true,
      created_at: "Just now",
      success_rate: 100.0,
      last_delivery_status: 200,
    };

    setWebhooks([...webhooks, newWhk]);
    setUrl("");
    setIsModalOpen(false);
  };

  const handleSendTestPing = (targetUrl: string) => {
    alert(`Test event dispatched to ${targetUrl}. Returned HTTP 200 OK.`);
  };

  return (
    <div className="max-w-6xl mx-auto space-y-8">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold tracking-tight text-slate-100">
            Webhook Event Subscriptions
          </h1>
          <p className="text-slate-400 mt-1">
            Receive real-time HTTP POST notifications when high-volume bulk verification jobs complete or fail.
          </p>
        </div>

        <Button onClick={() => setIsModalOpen(true)}>
          <Plus className="w-4 h-4 mr-2" />
          <span>Add Webhook Endpoint</span>
        </Button>
      </div>

      {/* HMAC Signing Security Card */}
      <div className="p-4 rounded-2xl bg-purple-950/30 border border-purple-500/20 text-xs text-purple-300 flex items-start space-x-3">
        <ShieldCheck className="w-5 h-5 flex-shrink-0 text-purple-400 mt-0.5" />
        <p className="leading-relaxed">
          <strong>HMAC SHA-256 Signatures:</strong> Every webhook delivery contains an `X-Verifier-Signature` header computed using your endpoint signing secret. Always verify the signature to prevent replay attacks.
        </p>
      </div>

      {/* Webhooks Table */}
      <Card>
        <CardHeader>
          <CardTitle>Configured Webhooks</CardTitle>
          <CardDescription>
            Active endpoints receiving verification lifecycle event payloads.
          </CardDescription>
        </CardHeader>

        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/60 text-slate-400 text-xs uppercase font-mono tracking-wider border-b border-slate-800/80">
                <tr>
                  <th className="py-3.5 px-6">Endpoint URL</th>
                  <th className="py-3.5 px-6">Events Subscribed</th>
                  <th className="py-3.5 px-6">Success Rate</th>
                  <th className="py-3.5 px-6">Last Response</th>
                  <th className="py-3.5 px-6 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60">
                {webhooks.map((w) => (
                  <tr key={w.id} className="hover:bg-slate-900/60 transition">
                    <td className="py-4 px-6 font-mono text-xs text-indigo-400 max-w-xs truncate">
                      {w.url}
                    </td>
                    <td className="py-4 px-6">
                      <div className="flex flex-wrap gap-1">
                        {w.events.map((ev) => (
                          <span
                            key={ev}
                            className="px-2 py-0.5 rounded-md bg-slate-800 border border-slate-700 text-[10px] font-mono text-slate-300"
                          >
                            {ev}
                          </span>
                        ))}
                      </div>
                    </td>
                    <td className="py-4 px-6 font-mono text-xs text-emerald-400 font-bold">
                      {w.success_rate}%
                    </td>
                    <td className="py-4 px-6">
                      <span className="inline-flex items-center px-2 py-0.5 rounded text-xs font-mono font-bold bg-emerald-500/10 text-emerald-400 border border-emerald-500/20">
                        HTTP {w.last_delivery_status}
                      </span>
                    </td>
                    <td className="py-4 px-6 text-right space-x-2">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => handleSendTestPing(w.url)}
                        className="text-xs text-slate-300 hover:text-white"
                      >
                        <Send className="w-3.5 h-3.5 mr-1" />
                        <span>Test Ping</span>
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setWebhooks(webhooks.filter((item) => item.id !== w.id))}
                        className="text-xs text-rose-400 hover:text-rose-300"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      {/* Create Modal */}
      <Modal
        isOpen={isModalOpen}
        onClose={() => setIsModalOpen(false)}
        title="Add Webhook Endpoint"
        description="Configure an HTTPS listener URL to receive batch completion payloads."
      >
        <form onSubmit={handleCreateWebhook} className="space-y-4">
          <div>
            <label className="block text-xs font-semibold text-slate-300 uppercase">
              Payload Destination URL
            </label>
            <input
              type="url"
              required
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://api.yourdomain.com/webhooks/verifier"
              className="mt-1 bg-slate-950 border border-slate-700 block w-full px-3 py-2 rounded-xl text-slate-100 placeholder-slate-500 focus:outline-none focus:ring-2 focus:ring-indigo-500 text-sm font-mono"
            />
          </div>

          <div className="pt-2 flex justify-end space-x-3">
            <Button
              type="button"
              variant="ghost"
              onClick={() => setIsModalOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit">Subscribe</Button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
