import React from "react";
import { AlertCircle, RotateCcw } from "lucide-react";
import { Button } from "./button";

interface ErrorStateProps {
  title?: string;
  message: string;
  onRetry?: () => void;
}

export function ErrorState({
  title = "Something went wrong",
  message,
  onRetry,
}: ErrorStateProps) {
  return (
    <div className="p-6 rounded-2xl bg-rose-500/10 border border-rose-500/20 text-slate-100 flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
      <div className="flex items-start space-x-3">
        <div className="p-2 rounded-xl bg-rose-500/20 text-rose-400 flex-shrink-0 mt-0.5">
          <AlertCircle className="w-5 h-5" />
        </div>
        <div>
          <h4 className="font-semibold text-rose-300 text-sm">{title}</h4>
          <p className="text-xs text-rose-400/80 mt-0.5">{message}</p>
        </div>
      </div>
      {onRetry && (
        <Button variant="outline" size="sm" onClick={onRetry} className="border-rose-500/30 text-rose-300 hover:bg-rose-500/20">
          <RotateCcw className="w-3.5 h-3.5 mr-1.5" />
          <span>Retry</span>
        </Button>
      )}
    </div>
  );
}
