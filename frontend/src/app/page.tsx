import { MoneyAmount } from "@/components/ui/money-amount";

export default function HomePage() {
  return (
    <section className="mx-auto max-w-5xl space-y-6">
      <header className="space-y-1">
        <h1 className="text-2xl font-semibold tracking-tight text-slate-50">
          歡迎使用 Aurelia
        </h1>
        <p className="text-sm text-slate-400">
          個人智慧資產管理系統已完成 Phase 0 基礎架構建置。按下鍵盤 <kbd className="rounded bg-slate-800 px-1.5 py-0.5 text-xs text-amber-300">P</kbd> 可切換隱私模糊模式。
        </p>
      </header>

      <div className="grid gap-4 sm:grid-cols-3">
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
          <p className="text-xs text-slate-400">總淨資產 (Phase 2)</p>
          <p className="mt-2 text-2xl font-semibold text-amber-400">
            <MoneyAmount value="0.00" />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
          <p className="text-xs text-slate-400">本月花費 (Phase 1)</p>
          <p className="mt-2 text-2xl font-semibold text-slate-100">
            <MoneyAmount value="0.00" />
          </p>
        </div>
        <div className="rounded-xl border border-slate-800 bg-[#111827] p-5">
          <p className="text-xs text-slate-400">股票總市值 (Phase 2)</p>
          <p className="mt-2 text-2xl font-semibold text-emerald-400">
            <MoneyAmount value="0.00" />
          </p>
        </div>
      </div>
    </section>
  );
}
