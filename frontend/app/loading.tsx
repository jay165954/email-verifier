export default function Loading() {
  return (
    <div className="min-h-[60vh] flex flex-col items-center justify-center p-6 space-y-4">
      <div className="relative flex items-center justify-center">
        <div className="w-12 h-12 rounded-full border-2 border-blue-500/20 border-t-blue-500 animate-spin" />
        <div className="absolute w-6 h-6 rounded-full bg-blue-500/10 animate-pulse" />
      </div>
      <p className="text-xs font-medium text-slate-400 tracking-wider uppercase animate-pulse">
        Loading VerifyPro...
      </p>
    </div>
  );
}
