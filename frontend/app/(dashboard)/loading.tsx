export default function DashboardLoading() {
  return (
    <div className="space-y-8 animate-pulse p-2">
      {/* Top Banner Skeleton */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div className="space-y-2">
          <div className="h-8 w-48 bg-slate-800/80 rounded-xl" />
          <div className="h-4 w-72 bg-slate-800/40 rounded-lg" />
        </div>
        <div className="h-10 w-36 bg-slate-800/60 rounded-xl" />
      </div>

      {/* Metric Cards Skeleton */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        {[1, 2, 3, 4].map((i) => (
          <div
            key={i}
            className="p-5 rounded-2xl bg-slate-900/60 border border-slate-800/80 space-y-3"
          >
            <div className="flex items-center justify-between">
              <div className="h-4 w-24 bg-slate-800 rounded" />
              <div className="w-9 h-9 rounded-xl bg-slate-800/80" />
            </div>
            <div className="h-8 w-20 bg-slate-800 rounded-lg" />
            <div className="h-3 w-32 bg-slate-800/50 rounded" />
          </div>
        ))}
      </div>

      {/* Main Content Area Skeleton */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        <div className="lg:col-span-2 rounded-2xl bg-slate-900/60 border border-slate-800/80 p-6 space-y-4">
          <div className="h-6 w-40 bg-slate-800 rounded" />
          <div className="h-64 bg-slate-950/40 rounded-xl border border-slate-800/40" />
        </div>
        <div className="rounded-2xl bg-slate-900/60 border border-slate-800/80 p-6 space-y-4">
          <div className="h-6 w-32 bg-slate-800 rounded" />
          <div className="space-y-3">
            {[1, 2, 3, 4].map((i) => (
              <div key={i} className="h-12 bg-slate-950/40 rounded-xl border border-slate-800/40" />
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
