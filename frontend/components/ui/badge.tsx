import React from "react";
import { cn } from "@/lib/utils";

export interface BadgeProps extends React.HTMLAttributes<HTMLDivElement> {
  variant?:
    | "deliverable"
    | "undeliverable"
    | "risky"
    | "unknown"
    | "outline"
    | "default"
    | "queued"
    | "processing"
    | "completed"
    | "failed"
    | "cancelled";
}

export function Badge({
  className,
  variant = "default",
  children,
  ...props
}: BadgeProps) {
  const variantStyles = {
    deliverable:
      "bg-emerald-500/10 text-emerald-400 border-emerald-500/30 hover:bg-emerald-500/20",
    undeliverable:
      "bg-rose-500/10 text-rose-400 border-rose-500/30 hover:bg-rose-500/20",
    risky:
      "bg-amber-500/10 text-amber-400 border-amber-500/30 hover:bg-amber-500/20",
    unknown:
      "bg-slate-500/10 text-slate-400 border-slate-500/30 hover:bg-slate-500/20",
    outline:
      "border-slate-700 text-slate-300 bg-transparent hover:bg-slate-800/40",
    default:
      "bg-indigo-500/10 text-indigo-400 border-indigo-500/30 hover:bg-indigo-500/20",
    queued:
      "bg-blue-500/10 text-blue-400 border-blue-500/30 hover:bg-blue-500/20",
    processing:
      "bg-indigo-500/10 text-indigo-400 border-indigo-500/30 hover:bg-indigo-500/20",
    completed:
      "bg-emerald-500/10 text-emerald-400 border-emerald-500/30 hover:bg-emerald-500/20",
    failed:
      "bg-rose-500/10 text-rose-400 border-rose-500/30 hover:bg-rose-500/20",
    cancelled:
      "bg-amber-500/10 text-amber-400 border-amber-500/30 hover:bg-amber-500/20",
  };

  return (
    <div
      className={cn(
        "inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-semibold tracking-wide uppercase transition-colors focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2",
        variantStyles[variant],
        className
      )}
      {...props}
    >
      <span className="w-1.5 h-1.5 rounded-full mr-1.5 bg-current animate-pulse" />
      {children}
    </div>
  );
}
