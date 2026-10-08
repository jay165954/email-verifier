import { type ClassValue, clsx } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function formatNumber(n: number): string {
  return new Intl.NumberFormat().format(n);
}

export function formatScore(score: number): {
  label: string;
  color: string;
} {
  if (score >= 80) return { label: "High Deliverability", color: "text-emerald-500" };
  if (score >= 50) return { label: "Moderate Risk", color: "text-amber-500" };
  if (score > 0) return { label: "Low Deliverability", color: "text-rose-500" };
  return { label: "Inconclusive / Unknown", color: "text-gray-500" };
}
