"use client";

import React, { useState, useEffect } from "react";
import { 
  KeyRound, 
  Plus, 
  Copy, 
  Check, 
  Trash2, 
  ShieldAlert, 
  Code2, 
  CheckCircle2, 
  Clock,
  RotateCw,
  RefreshCw,
  Eye,
  EyeOff,
  AlertTriangle,
  ShieldCheck
} from "lucide-react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Modal } from "@/components/ui/modal";
import { 
  getApiKeys, 
  createApiKey, 
  revokeApiKey, 
  rotateApiKey 
} from "@/lib/api";
import type { 
  ApiKeyMetadata, 
  CreateKeyResponse, 
  RotateKeyResponse 
} from "@/lib/types";

const AVAILABLE_SCOPES = [
  { id: "verify:single", label: "Single Verification", desc: "Validate individual emails in real-time" },
  { id: "verify:bulk", label: "Bulk Verification", desc: "Upload and manage batch CSV verifications" },
  { id: "domains:read", label: "Domain Intelligence", desc: "Inspect MX, SPF, DMARC, and DKIM telemetry" },
];

export default function ApiKeysPage() {
  const [keys, setKeys] = useState<ApiKeyMetadata[]>([]);
  const [isLoading, setIsLoading] = useState<boolean>(true);

  // Create Key Modal
  const [isCreateModalOpen, setIsCreateModalOpen] = useState(false);
  const [newKeyName, setNewKeyName] = useState("");
  const [selectedScopes, setSelectedScopes] = useState<string[]>(["verify:single", "verify:bulk", "domains:read"]);
  const [expiresInDays, setExpiresInDays] = useState<number | undefined>(undefined);
  const [isSubmitting, setIsSubmitting] = useState(false);

  // Show Key Once Modal
  const [revealedKey, setRevealedKey] = useState<{ rawKey: string; name: string; isRotation?: boolean } | null>(null);
  const [copiedKey, setCopiedKey] = useState(false);

  // Action states
  const [actionInProgressId, setActionInProgressId] = useState<string | null>(null);
  const [selectedLanguage, setSelectedLanguage] = useState<"curl" | "javascript" | "python" | "go">("curl");

  // Load API keys
  const loadKeys = async () => {
    setIsLoading(true);
    try {
      const resp = await getApiKeys();
      if (resp && resp.keys) {
        setKeys(resp.keys);
      }
    } catch {
      // Fallback
      setKeys([]);
    } finally {
      setIsLoading(false);
    }
  };

  useEffect(() => {
    loadKeys();
  }, []);

  const handleCreateSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newKeyName.trim() || isSubmitting) return;

    setIsSubmitting(true);
    try {
      const resp: CreateKeyResponse = await createApiKey({
        name: newKeyName.trim(),
        scopes: selectedScopes,
        expires_in_days: expiresInDays,
      });

      if (resp.success) {
        setIsCreateModalOpen(false);
        setNewKeyName("");
        setSelectedScopes(["verify:single", "verify:bulk", "domains:read"]);
        setExpiresInDays(undefined);
        // Open the Show Key Once modal
        setRevealedKey({ rawKey: resp.raw_key, name: resp.key.name });
        await loadKeys();
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to create API key";
      alert(`Error: ${msg}`);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleRevoke = async (id: string, name: string) => {
    if (!confirm(`Are you sure you want to permanently revoke API key "${name}"? Any systems currently using it will be blocked.`)) {
      return;
    }

    setActionInProgressId(id);
    try {
      await revokeApiKey(id);
      await loadKeys();
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to revoke key";
      alert(`Error: ${msg}`);
    } finally {
      setActionInProgressId(null);
    }
  };

  const handleRotate = async (id: string, name: string) => {
    if (!confirm(`Rotate key "${name}"? The existing key will be immediately deactivated and a new key will be generated.`)) {
      return;
    }

    setActionInProgressId(id);
    try {
      const resp: RotateKeyResponse = await rotateApiKey(id);
      if (resp.success) {
        setRevealedKey({ rawKey: resp.raw_key, name: resp.new_key.name, isRotation: true });
        await loadKeys();
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to rotate key";
      alert(`Error: ${msg}`);
    } finally {
      setActionInProgressId(null);
    }
  };

  const copyToClipboard = (text: string) => {
    navigator.clipboard.writeText(text);
    setCopiedKey(true);
    setTimeout(() => setCopiedKey(false), 2000);
  };

  const activeKeyPrefix = keys.find((k) => !k.is_revoked)?.key_prefix || "vfy_live_9a8b...";

  const codeSnippets = {
    curl: `curl -X POST https://api.emailverifierpro.com/api/v1/verify \\
  -H "X-API-Key: ${activeKeyPrefix}" \\
  -H "Content-Type: application/json" \\
  -d '{"email": "alex@company.com"}'`,
    javascript: `const response = await fetch("https://api.emailverifierpro.com/api/v1/verify", {
  method: "POST",
  headers: {
    "X-API-Key": "${activeKeyPrefix}",
    "Content-Type": "application/json",
  },
  body: JSON.stringify({ email: "alex@company.com" }),
});
const data = await response.json();
console.log(data);`,
    python: `import requests

response = requests.post(
    "https://api.emailverifierpro.com/api/v1/verify",
    headers={
        "X-API-Key": "${activeKeyPrefix}",
        "Content-Type": "application/json"
    },
    json={"email": "alex@company.com"}
)
print(response.json())`,
    go: `package main

import (
    "bytes"
    "net/http"
)

func main() {
    body := []byte(\`{"email": "alex@company.com"}\`)
    req, _ := http.NewRequest("POST", "https://api.emailverifierpro.com/api/v1/verify", bytes.NewBuffer(body))
    req.Header.Set("X-API-Key", "${activeKeyPrefix}")
    req.Header.Set("Content-Type", "application/json")

    client := &http.Client{}
    resp, _ := client.Do(req)
    defer resp.Body.Close()
}`,
  };

  return (
    <div className="max-w-6xl mx-auto space-y-8 pb-12">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold tracking-tight text-slate-100 flex items-center gap-3">
            <span>API Keys & Authentication</span>
            <Badge className="bg-emerald-500/10 text-emerald-400 border-emerald-500/20 text-xs">
              SHA-256 Hashed
            </Badge>
          </h1>
          <p className="text-slate-400 mt-1">
            Generate and manage programmatic API keys for headless email verification. Raw keys are never stored in plain text.
          </p>
        </div>

        <div className="flex items-center gap-3">
          <Button
            variant="outline"
            size="sm"
            onClick={loadKeys}
            disabled={isLoading}
            className="border-slate-800 hover:bg-slate-800 text-slate-300"
          >
            <RefreshCw className={`w-4 h-4 mr-2 ${isLoading ? "animate-spin text-indigo-400" : ""}`} />
            <span>Refresh</span>
          </Button>

          <Button onClick={() => setIsCreateModalOpen(true)}>
            <Plus className="w-4 h-4 mr-2" />
            <span>Generate New Key</span>
          </Button>
        </div>
      </div>

      {/* Security Banner */}
      <div className="p-4 rounded-2xl bg-indigo-950/30 border border-indigo-500/20 backdrop-blur-md flex items-start gap-3">
        <ShieldCheck className="w-5 h-5 text-indigo-400 flex-shrink-0 mt-0.5" />
        <div className="text-xs text-slate-300 space-y-1">
          <p className="font-semibold text-slate-100">Zero-Knowledge Storage Policy</p>
          <p className="text-slate-400">
            For maximum security, Email Verifier Pro calculates a SHA-256 cryptographic digest of your key and permanently discards the raw token. API requests are verified against the hash.
          </p>
        </div>
      </div>

      {/* Keys Table Card */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="flex items-center space-x-2">
                <KeyRound className="w-5 h-5 text-indigo-400" />
                <span>Active API Keys</span>
              </CardTitle>
              <CardDescription>
                Keys authorized to verify emails, perform batch operations, and stream webhook events.
              </CardDescription>
            </div>
            <span className="text-xs font-mono text-slate-400">
              {keys.length} keys total
            </span>
          </div>
        </CardHeader>

        <CardContent className="p-0">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/60 text-slate-400 text-xs uppercase font-mono tracking-wider border-b border-slate-800/80">
                <tr>
                  <th className="py-3.5 px-6">Name / Identifier</th>
                  <th className="py-3.5 px-6">Key Prefix</th>
                  <th className="py-3.5 px-6">Scopes</th>
                  <th className="py-3.5 px-6">Expires</th>
                  <th className="py-3.5 px-6">Last Used</th>
                  <th className="py-3.5 px-6 text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800/60">
                {keys.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="py-12 text-center text-slate-400 text-sm">
                      No API keys generated yet. Click &quot;Generate New Key&quot; above to create one.
                    </td>
                  </tr>
                ) : (
                  keys.map((k) => (
                    <tr key={k.id} className="hover:bg-slate-900/40 transition">
                      <td className="py-4 px-6">
                        <div className="font-medium text-slate-200">{k.name}</div>
                        <div className="text-[11px] text-slate-500 font-mono">
                          Created {new Date(k.created_at).toLocaleDateString()}
                        </div>
                      </td>
                      <td className="py-4 px-6">
                        <div className="flex items-center space-x-2">
                          <code className="px-2 py-0.5 rounded bg-slate-950 border border-slate-800 font-mono text-xs text-indigo-300">
                            {k.key_prefix}...
                          </code>
                        </div>
                      </td>
                      <td className="py-4 px-6">
                        <div className="flex flex-wrap gap-1">
                          {k.scopes?.map((s) => (
                            <span
                              key={s}
                              className="px-2 py-0.5 rounded-full text-[10px] font-mono bg-slate-800/80 text-slate-300 border border-slate-700/50"
                            >
                              {s}
                            </span>
                          ))}
                        </div>
                      </td>
                      <td className="py-4 px-6 text-xs text-slate-400 font-mono">
                        {k.expires_at ? (
                          new Date(k.expires_at).toLocaleDateString()
                        ) : (
                          <span className="text-slate-500">Never</span>
                        )}
                      </td>
                      <td className="py-4 px-6 text-xs text-slate-400 font-mono">
                        {k.last_used_at ? (
                          new Date(k.last_used_at).toLocaleString()
                        ) : (
                          <span className="text-slate-500">Never</span>
                        )}
                      </td>
                      <td className="py-4 px-6 text-right">
                        {k.is_revoked ? (
                          <Badge variant="undeliverable" className="text-[10px]">
                            Revoked
                          </Badge>
                        ) : (
                          <div className="flex items-center justify-end space-x-2">
                            <Button
                              variant="outline"
                              size="sm"
                              disabled={actionInProgressId === k.id}
                              onClick={() => handleRotate(k.id, k.name)}
                              className="h-8 text-xs border-slate-700 hover:bg-slate-800 text-slate-300"
                            >
                              <RotateCw className="w-3.5 h-3.5 mr-1" />
                              <span>Rotate</span>
                            </Button>

                            <Button
                              variant="destructive"
                              size="sm"
                              disabled={actionInProgressId === k.id}
                              onClick={() => handleRevoke(k.id, k.name)}
                              className="h-8 text-xs"
                            >
                              <Trash2 className="w-3.5 h-3.5 mr-1" />
                              <span>Revoke</span>
                            </Button>
                          </div>
                        )}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>

      {/* Developer Quickstart Integration */}
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center space-x-2">
            <Code2 className="w-5 h-5 text-indigo-400" />
            <span>Developer Integration Quickstart</span>
          </CardTitle>
          <CardDescription>
            Pass your raw token in either the <code>X-API-Key</code> or <code>Authorization: Bearer</code> header.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex space-x-2 border-b border-slate-800 pb-3">
            {(["curl", "javascript", "python", "go"] as const).map((lang) => (
              <button
                key={lang}
                onClick={() => setSelectedLanguage(lang)}
                className={`px-3 py-1.5 rounded-lg text-xs font-semibold capitalize transition ${
                  selectedLanguage === lang
                    ? "bg-indigo-600 text-white"
                    : "text-slate-400 hover:text-slate-200 hover:bg-slate-800"
                }`}
              >
                {lang === "javascript" ? "Node.js" : lang}
              </button>
            ))}
          </div>

          <div className="relative">
            <pre className="p-4 rounded-2xl bg-slate-950 border border-slate-800 text-xs font-mono text-slate-300 overflow-x-auto leading-relaxed">
              {codeSnippets[selectedLanguage]}
            </pre>
            <Button
              size="sm"
              variant="outline"
              onClick={() => copyToClipboard(codeSnippets[selectedLanguage])}
              className="absolute top-3 right-3 text-xs bg-slate-900 border-slate-800 hover:bg-slate-800 text-slate-300"
            >
              {copiedKey ? (
                <>
                  <Check className="w-3.5 h-3.5 mr-1.5 text-emerald-400" />
                  <span>Copied</span>
                </>
              ) : (
                <>
                  <Copy className="w-3.5 h-3.5 mr-1.5" />
                  <span>Copy Snippet</span>
                </>
              )}
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* Modal 1: Create API Key */}
      <Modal
        isOpen={isCreateModalOpen}
        onClose={() => setIsCreateModalOpen(false)}
        title="Generate New API Key"
        description="Configure permissions and optional lifecycle constraints for your new token."
      >
        <form onSubmit={handleCreateSubmit} className="space-y-5">
          <div className="space-y-2">
            <label className="text-xs font-semibold text-slate-300">Key Name / Description</label>
            <input
              type="text"
              placeholder="e.g. Production Webhook Server, CI Pipeline"
              value={newKeyName}
              onChange={(e) => setNewKeyName(e.target.value)}
              className="w-full px-3.5 py-2.5 rounded-xl bg-slate-900 border border-slate-700 text-slate-100 placeholder:text-slate-500 text-sm focus:outline-none focus:border-indigo-500"
              required
            />
          </div>

          <div className="space-y-2">
            <label className="text-xs font-semibold text-slate-300">Scopes & Permissions</label>
            <div className="space-y-2 border border-slate-800 rounded-xl p-3 bg-slate-950/40">
              {AVAILABLE_SCOPES.map((scope) => (
                <label key={scope.id} className="flex items-start space-x-2.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={selectedScopes.includes(scope.id)}
                    onChange={(e) => {
                      if (e.target.checked) {
                        setSelectedScopes([...selectedScopes, scope.id]);
                      } else {
                        setSelectedScopes(selectedScopes.filter((s) => s !== scope.id));
                      }
                    }}
                    className="mt-0.5 rounded border-slate-700 text-indigo-600 focus:ring-0"
                  />
                  <div>
                    <div className="text-xs font-medium text-slate-200">{scope.label}</div>
                    <div className="text-[11px] text-slate-400">{scope.desc}</div>
                  </div>
                </label>
              ))}
            </div>
          </div>

          <div className="space-y-2">
            <label className="text-xs font-semibold text-slate-300">Expiration Period</label>
            <select
              value={expiresInDays || ""}
              onChange={(e) => setExpiresInDays(e.target.value ? parseInt(e.target.value, 10) : undefined)}
              className="w-full px-3.5 py-2.5 rounded-xl bg-slate-900 border border-slate-700 text-slate-100 text-sm focus:outline-none focus:border-indigo-500"
            >
              <option value="">Never Expires (Recommended for headless servers)</option>
              <option value="30">30 Days</option>
              <option value="90">90 Days</option>
              <option value="365">1 Year</option>
            </select>
          </div>

          <div className="pt-4 flex items-center justify-end space-x-3">
            <Button
              type="button"
              variant="outline"
              onClick={() => setIsCreateModalOpen(false)}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={isSubmitting || !newKeyName.trim()}>
              {isSubmitting ? "Generating..." : "Generate Key"}
            </Button>
          </div>
        </form>
      </Modal>

      {/* Modal 2: Show Raw Key Once (Crucial Security Requirement) */}
      <Modal
        isOpen={revealedKey !== null}
        onClose={() => setRevealedKey(null)}
        title={revealedKey?.isRotation ? "API Key Rotated Successfully" : "Your New API Key"}
        description="Copy your key now. For your security, this key will never be shown again."
      >
        {revealedKey && (
          <div className="space-y-5">
            <div className="p-4 rounded-xl bg-amber-500/10 border border-amber-500/20 text-amber-300 flex items-start gap-3">
              <AlertTriangle className="w-5 h-5 flex-shrink-0 mt-0.5 text-amber-400" />
              <div className="text-xs space-y-1">
                <span className="font-semibold block text-amber-200">Save this secret key securely</span>
                <span>
                  We store only a one-way cryptographic SHA-256 hash. If you lose this key, you will have to rotate or generate a new one.
                </span>
              </div>
            </div>

            <div className="space-y-2">
              <label className="text-xs font-semibold text-slate-400">Raw API Key for: {revealedKey.name}</label>
              <div className="relative">
                <input
                  type="text"
                  readOnly
                  value={revealedKey.rawKey}
                  className="w-full pr-24 pl-3.5 py-3 rounded-xl bg-slate-950 border border-indigo-500/50 font-mono text-xs text-indigo-300 select-all"
                />
                <Button
                  size="sm"
                  onClick={() => copyToClipboard(revealedKey.rawKey)}
                  className="absolute right-1.5 top-1.5 h-8 text-xs shadow-md"
                >
                  {copiedKey ? (
                    <>
                      <Check className="w-3.5 h-3.5 mr-1 text-emerald-400" />
                      <span>Copied!</span>
                    </>
                  ) : (
                    <>
                      <Copy className="w-3.5 h-3.5 mr-1" />
                      <span>Copy</span>
                    </>
                  )}
                </Button>
              </div>
            </div>

            <div className="pt-4 flex justify-end">
              <Button onClick={() => setRevealedKey(null)}>
                I Have Saved My Key
              </Button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
}
