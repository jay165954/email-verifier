"use client";

import React, { useState } from "react";
import type {
  PreFlightReport,
  PreFlightWarning,
  PreFlightAction,
  PreFlightGrade,
  PreFlightWarningLevel,
} from "@/lib/types";

// ─── Helpers ─────────────────────────────────────────────────────────────────

function gradeConfig(grade: PreFlightGrade) {
  const map = {
    excellent: {
      label: "Excellent",
      color: "#10b981",
      bg: "rgba(16,185,129,0.12)",
      border: "rgba(16,185,129,0.35)",
      ring: "#10b981",
    },
    good: {
      label: "Good",
      color: "#3b82f6",
      bg: "rgba(59,130,246,0.12)",
      border: "rgba(59,130,246,0.35)",
      ring: "#3b82f6",
    },
    fair: {
      label: "Fair",
      color: "#f59e0b",
      bg: "rgba(245,158,11,0.12)",
      border: "rgba(245,158,11,0.35)",
      ring: "#f59e0b",
    },
    poor: {
      label: "Poor",
      color: "#f97316",
      bg: "rgba(249,115,22,0.12)",
      border: "rgba(249,115,22,0.35)",
      ring: "#f97316",
    },
    critical: {
      label: "Critical",
      color: "#ef4444",
      bg: "rgba(239,68,68,0.12)",
      border: "rgba(239,68,68,0.35)",
      ring: "#ef4444",
    },
  } as const;
  return map[grade] ?? map.critical;
}

function warningLevelConfig(level: PreFlightWarningLevel) {
  const map = {
    info: { icon: "ℹ️", color: "#60a5fa", bg: "rgba(96,165,250,0.10)" },
    caution: { icon: "⚠️", color: "#fbbf24", bg: "rgba(251,191,36,0.10)" },
    warning: { icon: "🔶", color: "#f97316", bg: "rgba(249,115,22,0.10)" },
    critical: { icon: "🚨", color: "#ef4444", bg: "rgba(239,68,68,0.10)" },
  } as const;
  return map[level] ?? map.caution;
}

function actionCategoryConfig(cat: string) {
  const map: Record<string, { icon: string; color: string; label: string }> = {
    remove: { icon: "🗑️", color: "#ef4444", label: "Remove" },
    review: { icon: "🔍", color: "#f59e0b", label: "Review" },
    reverify: { icon: "🔄", color: "#3b82f6", label: "Re-verify" },
  };
  return map[cat] ?? { icon: "📋", color: "#94a3b8", label: cat };
}

function fmtPct(p: number) {
  return `${p.toFixed(1)}%`;
}

function ScoreRing({ score, color }: { score: number; color: string }) {
  const radius = 54;
  const circ = 2 * Math.PI * radius;
  const dash = (score / 100) * circ;
  return (
    <svg width={128} height={128} viewBox="0 0 128 128">
      <circle cx={64} cy={64} r={radius} fill="none" stroke="rgba(255,255,255,0.07)" strokeWidth={10} />
      <circle
        cx={64} cy={64} r={radius} fill="none"
        stroke={color} strokeWidth={10}
        strokeDasharray={`${dash} ${circ}`}
        strokeLinecap="round"
        transform="rotate(-90 64 64)"
        style={{ transition: "stroke-dasharray 1s ease" }}
      />
      <text x={64} y={60} textAnchor="middle" fill="white" fontSize={26} fontWeight={700} fontFamily="inherit">{score}</text>
      <text x={64} y={76} textAnchor="middle" fill="rgba(255,255,255,0.5)" fontSize={11} fontFamily="inherit">/100</text>
    </svg>
  );
}

function SignalBar({
  label, count, total, color, icon,
}: { label: string; count: number; total: number; color: string; icon: string }) {
  const pct = total > 0 ? (count / total) * 100 : 0;
  return (
    <div style={{ marginBottom: 10 }}>
      <div style={{ display: "flex", justifyContent: "space-between", marginBottom: 4, fontSize: 13 }}>
        <span style={{ color: "rgba(255,255,255,0.75)" }}>
          {icon} {label}
        </span>
        <span style={{ color: "white", fontWeight: 600 }}>
          {count.toLocaleString()} <span style={{ color: "rgba(255,255,255,0.4)", fontWeight: 400 }}>({fmtPct(pct)})</span>
        </span>
      </div>
      <div style={{ height: 6, borderRadius: 3, background: "rgba(255,255,255,0.06)", overflow: "hidden" }}>
        <div
          style={{
            height: "100%",
            width: `${Math.min(pct, 100)}%`,
            background: color,
            borderRadius: 3,
            transition: "width 0.8s ease",
          }}
        />
      </div>
    </div>
  );
}

// ─── Main Component ───────────────────────────────────────────────────────────

interface PreFlightReportViewProps {
  report: PreFlightReport;
  onClose?: () => void;
}

export function PreFlightReportView({ report, onClose }: PreFlightReportViewProps) {
  const [tab, setTab] = useState<"overview" | "warnings" | "actions" | "disclaimers">("overview");
  const gc = gradeConfig(report.grade);
  const s = report.signals;

  const tabs: { key: typeof tab; label: string; count?: number }[] = [
    { key: "overview", label: "Overview" },
    { key: "warnings", label: "Warnings", count: report.warnings.length },
    { key: "actions", label: "Actions", count: report.recommended_actions.length },
    { key: "disclaimers", label: "Disclaimers" },
  ];

  return (
    <div style={{
      background: "linear-gradient(135deg, #0f172a 0%, #1e1b4b 50%, #0f172a 100%)",
      borderRadius: 20,
      border: "1px solid rgba(255,255,255,0.10)",
      boxShadow: "0 25px 80px rgba(0,0,0,0.6)",
      color: "white",
      fontFamily: "'Inter', system-ui, sans-serif",
      overflow: "hidden",
      maxWidth: 860,
      width: "100%",
    }}>
      {/* Header */}
      <div style={{
        padding: "24px 28px 20px",
        borderBottom: "1px solid rgba(255,255,255,0.08)",
        display: "flex",
        alignItems: "center",
        justifyContent: "space-between",
        background: "rgba(255,255,255,0.02)",
      }}>
        <div>
          <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 4 }}>
            <span style={{ fontSize: 20 }}>🚀</span>
            <h2 style={{ margin: 0, fontSize: 18, fontWeight: 700, letterSpacing: "-0.3px" }}>
              Campaign Pre-Flight Report
            </h2>
          </div>
          <p style={{ margin: 0, fontSize: 12, color: "rgba(255,255,255,0.45)" }}>
            {report.file_name} · Generated {new Date(report.generated_at).toLocaleString()}
          </p>
        </div>
        {onClose && (
          <button
            onClick={onClose}
            style={{
              background: "rgba(255,255,255,0.07)",
              border: "1px solid rgba(255,255,255,0.12)",
              color: "rgba(255,255,255,0.6)",
              borderRadius: 8,
              padding: "6px 14px",
              cursor: "pointer",
              fontSize: 13,
            }}
          >
            ✕ Close
          </button>
        )}
      </div>

      {/* Grade Banner */}
      <div style={{
        padding: "20px 28px",
        background: gc.bg,
        borderBottom: `1px solid ${gc.border}`,
        display: "flex",
        alignItems: "center",
        gap: 24,
      }}>
        <ScoreRing score={report.readiness_score} color={gc.color} />
        <div style={{ flex: 1 }}>
          <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 8 }}>
            <span style={{
              background: gc.bg,
              border: `1px solid ${gc.border}`,
              color: gc.color,
              borderRadius: 20,
              padding: "3px 14px",
              fontSize: 12,
              fontWeight: 700,
              textTransform: "uppercase",
              letterSpacing: "0.5px",
            }}>
              {gc.label}
            </span>
            <span style={{ color: "rgba(255,255,255,0.4)", fontSize: 13 }}>
              Readiness Score: <strong style={{ color: gc.color }}>{report.readiness_score}/100</strong>
            </span>
          </div>
          <p style={{ margin: 0, fontSize: 14, color: "rgba(255,255,255,0.80)", lineHeight: 1.5 }}>
            {report.summary}
          </p>
        </div>
      </div>

      {/* Tabs */}
      <div style={{
        display: "flex",
        borderBottom: "1px solid rgba(255,255,255,0.08)",
        padding: "0 28px",
        gap: 0,
      }}>
        {tabs.map(t => (
          <button
            key={t.key}
            onClick={() => setTab(t.key)}
            style={{
              background: "none",
              border: "none",
              borderBottom: tab === t.key ? `2px solid #818cf8` : "2px solid transparent",
              color: tab === t.key ? "white" : "rgba(255,255,255,0.45)",
              padding: "12px 16px",
              fontSize: 13,
              fontWeight: tab === t.key ? 600 : 400,
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              gap: 6,
              transition: "color 0.2s",
            }}
          >
            {t.label}
            {t.count !== undefined && t.count > 0 && (
              <span style={{
                background: tab === t.key ? "#818cf8" : "rgba(255,255,255,0.15)",
                color: "white",
                borderRadius: 10,
                padding: "1px 7px",
                fontSize: 11,
                fontWeight: 700,
              }}>
                {t.count}
              </span>
            )}
          </button>
        ))}
      </div>

      {/* Tab Content */}
      <div style={{ padding: "24px 28px", minHeight: 280 }}>
        {/* ── Overview ── */}
        {tab === "overview" && (
          <div>
            <div style={{
              display: "grid",
              gridTemplateColumns: "repeat(auto-fill, minmax(200px, 1fr))",
              gap: 12,
              marginBottom: 28,
            }}>
              {[
                { label: "Total Addresses", value: s.total.toLocaleString(), icon: "📧", color: "#94a3b8" },
                { label: "Deliverable", value: `${s.deliverable.count.toLocaleString()} (${fmtPct(s.deliverable.percentage)})`, icon: "✅", color: "#10b981" },
                { label: "Undeliverable", value: `${s.undeliverable.count.toLocaleString()} (${fmtPct(s.undeliverable.percentage)})`, icon: "❌", color: "#ef4444" },
                { label: "Risky", value: `${s.risky.count.toLocaleString()} (${fmtPct(s.risky.percentage)})`, icon: "⚠️", color: "#f97316" },
                { label: "Unknown", value: `${s.unknown.count.toLocaleString()} (${fmtPct(s.unknown.percentage)})`, icon: "❓", color: "#94a3b8" },
                { label: "Disposable", value: `${s.disposable.count.toLocaleString()} (${fmtPct(s.disposable.percentage)})`, icon: "🗑️", color: "#fb923c" },
                { label: "Role Accounts", value: `${s.role.count.toLocaleString()} (${fmtPct(s.role.percentage)})`, icon: "👤", color: "#a78bfa" },
                { label: "Catch-All", value: `${s.catch_all.count.toLocaleString()} (${fmtPct(s.catch_all.percentage)})`, icon: "🌐", color: "#60a5fa" },
                { label: "Stale Results", value: `${s.stale.count.toLocaleString()} (${fmtPct(s.stale.percentage)})`, icon: "⏰", color: "#fbbf24" },
              ].map(card => (
                <div key={card.label} style={{
                  background: "rgba(255,255,255,0.04)",
                  border: "1px solid rgba(255,255,255,0.08)",
                  borderRadius: 12,
                  padding: "14px 16px",
                }}>
                  <div style={{ fontSize: 18, marginBottom: 6 }}>{card.icon}</div>
                  <div style={{ fontSize: 13, color: "rgba(255,255,255,0.45)", marginBottom: 4 }}>{card.label}</div>
                  <div style={{ fontSize: 15, fontWeight: 700, color: card.color }}>{card.value}</div>
                </div>
              ))}
            </div>

            {/* Signal bars */}
            <div style={{
              background: "rgba(255,255,255,0.03)",
              border: "1px solid rgba(255,255,255,0.07)",
              borderRadius: 14,
              padding: "20px 22px",
            }}>
              <h4 style={{ margin: "0 0 16px", fontSize: 13, color: "rgba(255,255,255,0.5)", textTransform: "uppercase", letterSpacing: "0.5px" }}>
                Quality Signal Distribution
              </h4>
              <SignalBar label="Deliverable" count={s.deliverable.count} total={s.total} color="#10b981" icon="✅" />
              <SignalBar label="Undeliverable" count={s.undeliverable.count} total={s.total} color="#ef4444" icon="❌" />
              <SignalBar label="Risky" count={s.risky.count} total={s.total} color="#f97316" icon="⚠️" />
              <SignalBar label="Unknown" count={s.unknown.count} total={s.total} color="#94a3b8" icon="❓" />
              <SignalBar label="Disposable" count={s.disposable.count} total={s.total} color="#fb923c" icon="🗑️" />
              <SignalBar label="Catch-All" count={s.catch_all.count} total={s.total} color="#60a5fa" icon="🌐" />
              <SignalBar label="Stale" count={s.stale.count} total={s.total} color="#fbbf24" icon="⏰" />
            </div>
          </div>
        )}

        {/* ── Warnings ── */}
        {tab === "warnings" && (
          <div>
            {report.warnings.length === 0 ? (
              <div style={{ textAlign: "center", padding: "40px 0", color: "rgba(255,255,255,0.4)" }}>
                <div style={{ fontSize: 36, marginBottom: 12 }}>✅</div>
                <p style={{ margin: 0 }}>No warnings detected. Your list looks clean!</p>
              </div>
            ) : (
              <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
                {report.warnings.map((w, i) => {
                  const wc = warningLevelConfig(w.level);
                  return (
                    <div key={i} style={{
                      background: wc.bg,
                      border: `1px solid ${wc.color}33`,
                      borderRadius: 12,
                      padding: "16px 18px",
                    }}>
                      <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 6 }}>
                        <span style={{ fontSize: 16 }}>{wc.icon}</span>
                        <span style={{ fontWeight: 700, fontSize: 14, color: wc.color }}>{w.title}</span>
                        <span style={{
                          marginLeft: "auto",
                          background: `${wc.color}22`,
                          color: wc.color,
                          borderRadius: 8,
                          padding: "2px 9px",
                          fontSize: 10,
                          fontWeight: 700,
                          textTransform: "uppercase",
                          letterSpacing: "0.5px",
                        }}>{w.level}</span>
                      </div>
                      <p style={{ margin: "0 0 8px", fontSize: 13, color: "rgba(255,255,255,0.70)", lineHeight: 1.5 }}>
                        {w.description}
                      </p>
                      {w.suggestion && (
                        <p style={{ margin: 0, fontSize: 12, color: "rgba(255,255,255,0.50)", fontStyle: "italic" }}>
                          💡 {w.suggestion}
                        </p>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}

        {/* ── Actions ── */}
        {tab === "actions" && (
          <div>
            {report.recommended_actions.length === 0 ? (
              <div style={{ textAlign: "center", padding: "40px 0", color: "rgba(255,255,255,0.4)" }}>
                <div style={{ fontSize: 36, marginBottom: 12 }}>🎯</div>
                <p style={{ margin: 0 }}>No specific actions required. Your list is campaign-ready!</p>
              </div>
            ) : (
              <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
                {report.recommended_actions.map((a, i) => {
                  const ac = actionCategoryConfig(a.category);
                  return (
                    <div key={i} style={{
                      background: "rgba(255,255,255,0.04)",
                      border: "1px solid rgba(255,255,255,0.08)",
                      borderRadius: 12,
                      padding: "14px 18px",
                      display: "flex",
                      gap: 14,
                      alignItems: "flex-start",
                    }}>
                      <div style={{
                        background: `${ac.color}18`,
                        border: `1px solid ${ac.color}33`,
                        borderRadius: 8,
                        padding: "8px 10px",
                        fontSize: 18,
                        flexShrink: 0,
                        minWidth: 42,
                        textAlign: "center",
                      }}>
                        {ac.icon}
                      </div>
                      <div style={{ flex: 1 }}>
                        <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 4 }}>
                          <span style={{
                            background: `${ac.color}22`,
                            color: ac.color,
                            borderRadius: 6,
                            padding: "1px 8px",
                            fontSize: 11,
                            fontWeight: 700,
                            textTransform: "uppercase",
                          }}>{ac.label}</span>
                          <span style={{ fontWeight: 600, fontSize: 14 }}>{a.title}</span>
                          <span style={{ marginLeft: "auto", color: "rgba(255,255,255,0.35)", fontSize: 12 }}>
                            {a.affected_count.toLocaleString()} affected
                          </span>
                        </div>
                        <p style={{ margin: 0, fontSize: 13, color: "rgba(255,255,255,0.60)", lineHeight: 1.5 }}>
                          {a.description}
                        </p>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}

        {/* ── Disclaimers ── */}
        {tab === "disclaimers" && (
          <div>
            <div style={{
              background: "rgba(239,68,68,0.07)",
              border: "1px solid rgba(239,68,68,0.25)",
              borderRadius: 12,
              padding: "14px 18px",
              marginBottom: 18,
              display: "flex",
              gap: 10,
              alignItems: "flex-start",
            }}>
              <span style={{ fontSize: 18 }}>⚠️</span>
              <p style={{ margin: 0, fontSize: 13, color: "rgba(255,255,255,0.70)", lineHeight: 1.5 }}>
                <strong style={{ color: "#fca5a5" }}>Important:</strong> This report is a technical quality analysis only.
                It does <strong>NOT</strong> guarantee inbox placement or zero bounces. Please read all disclaimers below.
              </p>
            </div>
            <ol style={{ margin: 0, padding: "0 0 0 20px", display: "flex", flexDirection: "column", gap: 12 }}>
              {report.disclaimers.map((d, i) => (
                <li key={i} style={{
                  fontSize: 13,
                  color: "rgba(255,255,255,0.60)",
                  lineHeight: 1.6,
                  paddingLeft: 4,
                }}>
                  {d}
                </li>
              ))}
            </ol>
          </div>
        )}
      </div>

      {/* Footer */}
      <div style={{
        padding: "12px 28px",
        borderTop: "1px solid rgba(255,255,255,0.07)",
        display: "flex",
        justifyContent: "space-between",
        alignItems: "center",
        background: "rgba(0,0,0,0.2)",
      }}>
        <span style={{ fontSize: 11, color: "rgba(255,255,255,0.30)" }}>
          ⚠️ Technical verification ≠ inbox delivery guarantee
        </span>
        <span style={{ fontSize: 11, color: "rgba(255,255,255,0.25)" }}>
          Email Verifier Pro · Pre-Flight v1
        </span>
      </div>
    </div>
  );
}

// ─── Modal Wrapper ────────────────────────────────────────────────────────────

interface PreFlightModalProps {
  report: PreFlightReport | null;
  open: boolean;
  onClose: () => void;
}

export function PreFlightModal({ report, open, onClose }: PreFlightModalProps) {
  if (!open || !report) return null;

  return (
    <div
      onClick={onClose}
      style={{
        position: "fixed",
        inset: 0,
        background: "rgba(0,0,0,0.75)",
        backdropFilter: "blur(6px)",
        zIndex: 1000,
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        padding: 20,
        overflowY: "auto",
      }}
    >
      <div onClick={e => e.stopPropagation()} style={{ width: "100%", maxWidth: 860 }}>
        <PreFlightReportView report={report} onClose={onClose} />
      </div>
    </div>
  );
}
