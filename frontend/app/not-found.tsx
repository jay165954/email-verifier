import Link from "next/link";
import { ShieldAlert, ArrowLeft, Home } from "lucide-react";

export default function NotFound() {
  return (
    <div className="min-h-screen bg-slate-950 flex flex-col items-center justify-center p-4 text-center">
      <div className="relative mb-6">
        <div className="absolute -inset-4 bg-indigo-500/20 rounded-full blur-xl" />
        <div className="relative w-20 h-20 rounded-2xl bg-slate-900 border border-slate-800 flex items-center justify-center text-indigo-400">
          <ShieldAlert className="w-10 h-10" />
        </div>
      </div>

      <h1 className="text-4xl sm:text-5xl font-extrabold text-white tracking-tight mb-2">
        404 <span className="text-indigo-400">— Page Not Found</span>
      </h1>
      <p className="text-slate-400 max-w-md mb-8 text-base sm:text-lg">
        The resource or route you requested does not exist or has been moved to another location.
      </p>

      <div className="flex flex-col sm:flex-row items-center gap-3">
        <Link
          href="/dashboard"
          className="w-full sm:w-auto inline-flex items-center justify-center gap-2 px-6 py-3 rounded-xl bg-indigo-600 hover:bg-indigo-500 text-white font-semibold transition-all shadow-lg shadow-indigo-600/20"
        >
          <Home className="w-4 h-4" />
          Return to Dashboard
        </Link>
        <Link
          href="/"
          className="w-full sm:w-auto inline-flex items-center justify-center gap-2 px-6 py-3 rounded-xl bg-slate-900 hover:bg-slate-800 text-slate-300 font-semibold border border-slate-800 transition-all"
        >
          <ArrowLeft className="w-4 h-4" />
          Home Page
        </Link>
      </div>
    </div>
  );
}
