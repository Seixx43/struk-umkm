"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useRequireAuth } from "@/components/AuthProvider";
import {
  createBudget,
  deleteBudget,
  errorMessage,
  getBudgetSummary,
  listBudgets,
  updateBudget,
} from "@/lib/api";
import { CATEGORIES, categoryLabel, currentMonth, formatMonthId, formatRupiah } from "@/lib/format";
import type { Budget, BudgetSummary, Category } from "@/lib/types";

interface BudgetForm {
  category: Category;
  limitAmount: string;
}

export default function BudgetsPage() {
  const auth = useRequireAuth();
  const [period, setPeriod] = useState(currentMonth());
  const [summary, setSummary] = useState<BudgetSummary | null>(null);
  const [budgets, setBudgets] = useState<Budget[]>([]);
  const [form, setForm] = useState<BudgetForm>({ category: "bahan-baku", limitAmount: "" });
  const [editing, setEditing] = useState<Budget | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      const summaryResult = await getBudgetSummary(period);
      setSummary(summaryResult);
      if (!auth.sampleMode) {
        const budgetResult = await listBudgets(period);
        setBudgets(budgetResult.budgets);
      }
    } catch (err) {
      setError(errorMessage(err));
    }
  }, [period, auth.sampleMode]);

  useEffect(() => {
    if (!auth.loading && (auth.user || auth.sampleMode)) void load();
  }, [auth.loading, auth.user, auth.sampleMode, auth.workspaceVersion, load]);

  async function run(action: () => Promise<unknown>, successMessage: string) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await action();
      setNotice(successMessage);
      setEditing(null);
      setForm({ category: "bahan-baku", limitAmount: "" });
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const payload = {
      category: form.category,
      period,
      limitAmount: Number(form.limitAmount),
    };
    if (editing) {
      void run(() => updateBudget(editing.id, payload), "Budget diperbarui.");
    } else {
      void run(() => createBudget(payload), "Budget dibuat.");
    }
  }

  return (
    <>
      <section className="hero">
        <h1>Budget per kategori</h1>
        <p>
          Batas pengeluaran bulanan per kategori. Bar berubah kuning di 80%
          dan merah bila budget terlampaui; belanja pending ditampilkan
          terpisah.
        </p>
      </section>

      <section className="glass panel" aria-labelledby="ringkasan-budget">
        <div className="filter-bar">
          <label className="field">
            <span>Periode</span>
            <input
              type="month"
              value={period}
              onChange={(event) => setPeriod(event.target.value || currentMonth())}
            />
          </label>
        </div>
        <h2 id="ringkasan-budget">Ringkasan {formatMonthId(period)}</h2>
        {auth.sampleMode && (
          <p className="warn-box" role="status">
            Mode data contoh — angka budget di bawah ini contoh berlabel demo.
          </p>
        )}
        {error && (
          <p className="error-box" role="alert">{error}</p>
        )}
        {notice && (
          <p className="warn-box" role="status">{notice}</p>
        )}
        {!summary ? (
          <p className="empty">Memuat budget…</p>
        ) : summary.rows.length === 0 ? (
          <p className="empty">Belum ada budget atau pengeluaran pada periode ini.</p>
        ) : (
          summary.rows.map((row) => {
            const percent = Math.min(100, row.percentUsed || 0);
            const state =
              row.percentUsed >= 100 ? "is-over" : row.percentUsed >= 80 ? "is-warn" : "";
            const budget = budgets.find((item) => item.category === row.category);
            return (
              <div className="budget-row" key={row.category}>
                <div className="budget-head">
                  <span>{categoryLabel(row.category)}</span>
                  <span>
                    {formatRupiah(row.approvedSpend)}
                    {row.limitAmount > 0
                      ? ` / ${formatRupiah(row.limitAmount)} · ${Math.round(row.percentUsed || 0)}%`
                      : " · tanpa budget"}
                  </span>
                </div>
                {row.limitAmount > 0 && (
                  <span className="bar-track" aria-hidden="true">
                    <span
                      className={`bar-fill ${state}`}
                      style={{ display: "block", width: `${Math.max(2, percent)}%` }}
                    />
                  </span>
                )}
                {row.percentUsed >= 100 && (
                  <p className="budget-note is-over">Budget kategori ini sudah terlampaui.</p>
                )}
                {row.percentUsed >= 80 && row.percentUsed < 100 && (
                  <p className="budget-note is-warn">Sudah memakai 80% budget atau lebih.</p>
                )}
                {row.pendingSpend > 0 && (
                  <p className="budget-note">
                    Ditambah {formatRupiah(row.pendingSpend)} menunggu review.
                  </p>
                )}
                {auth.canReview && !auth.sampleMode && budget && (
                  <span className="review-actions">
                    <button
                      type="button"
                      className="btn btn-ghost btn-small"
                      disabled={busy}
                      onClick={() => {
                        setEditing(budget);
                        setForm({ category: budget.category, limitAmount: String(budget.limitAmount) });
                      }}
                    >
                      Ubah
                    </button>
                    <button
                      type="button"
                      className="btn btn-ghost btn-small"
                      disabled={busy}
                      onClick={() => void run(() => deleteBudget(budget.id), "Budget dihapus.")}
                    >
                      Hapus
                    </button>
                  </span>
                )}
              </div>
            );
          })
        )}
      </section>

      {auth.canReview && !auth.sampleMode && (
        <section className="glass panel" style={{ marginTop: 20 }} aria-labelledby="form-budget">
          <h2 id="form-budget">{editing ? "Ubah budget" : "Buat budget"}</h2>
          <p className="sub">Satu budget per kategori untuk periode {formatMonthId(period)}.</p>
          <form className="filter-bar" onSubmit={handleSubmit}>
            <label className="field">
              <span>Kategori</span>
              <select
                value={form.category}
                onChange={(event) =>
                  setForm({ ...form, category: event.target.value as Category })
                }
              >
                {CATEGORIES.map(([value, label]) => (
                  <option key={value} value={value}>{label}</option>
                ))}
              </select>
            </label>
            <label className="field">
              <span>Batas (Rp)</span>
              <input
                type="number"
                min="1"
                step="1"
                required
                value={form.limitAmount}
                onChange={(event) => setForm({ ...form, limitAmount: event.target.value })}
              />
            </label>
            <button type="submit" className="btn btn-primary" disabled={busy}>
              {editing ? "Simpan perubahan" : "Buat budget"}
            </button>
            {editing && (
              <button
                type="button"
                className="btn btn-ghost"
                disabled={busy}
                onClick={() => {
                  setEditing(null);
                  setForm({ category: "bahan-baku", limitAmount: "" });
                }}
              >
                Batal
              </button>
            )}
          </form>
        </section>
      )}
    </>
  );
}
