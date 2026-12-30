"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRequireAuth } from "@/components/AuthProvider";
import TransactionList from "@/components/TransactionList";
import {
  errorMessage,
  getBudgetSummary,
  getHealth,
  getStats,
  listTransactions,
  reviewTransaction,
} from "@/lib/api";
import { categoryLabel, currentMonth, formatMonthId, formatRupiah } from "@/lib/format";
import type { BudgetSummaryRow, Stats, Transaction } from "@/lib/types";

export default function DashboardPage() {
  const auth = useRequireAuth();
  const month = currentMonth();
  const [stats, setStats] = useState<Stats | null>(null);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [pending, setPending] = useState<Transaction[]>([]);
  const [budgets, setBudgets] = useState<BudgetSummaryRow[]>([]);
  const [mode, setMode] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [busyId, setBusyId] = useState("");

  const load = useCallback(async () => {
    setError("");
    try {
      const [statsResult, listResult, pendingResult, budgetResult, health] =
        await Promise.all([
          getStats(month),
          listTransactions({ month }),
          listTransactions({ month, status: "pending" }),
          getBudgetSummary(month),
          getHealth(),
        ]);
      setStats(statsResult);
      setTransactions(listResult.transactions);
      setPending(pendingResult.transactions);
      setBudgets(budgetResult.rows || []);
      setMode(health.mode);
    } catch (err) {
      setError(errorMessage(err));
    }
  }, [month]);

  useEffect(() => {
    if (!auth.loading && (auth.user || auth.sampleMode)) void load();
  }, [auth.loading, auth.user, auth.sampleMode, auth.workspaceVersion, load]);

  async function handleReview(tx: Transaction, approve: boolean) {
    setBusyId(tx.id);
    setError("");
    try {
      await reviewTransaction(tx.id, approve);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusyId("");
    }
  }

  if (auth.loading || (!auth.user && !auth.sampleMode)) {
    return (
      <section className="glass panel">
        <p className="empty">Memuat…</p>
      </section>
    );
  }

  const maxCategory = stats?.byCategory?.[0]?.total || 1;
  const budgetedRows = budgets.filter((row) => row.limitAmount > 0);

  return (
    <>
      <section className="hero">
        <h1>Struk menumpuk, catatan tetap rapi.</h1>
        <p>
          Foto struk belanja bahan baku, kemasan, atau transport — StrukKu membaca
          merchant, item, dan totalnya, lalu menyimpannya sebagai pengeluaran
          terkategori yang siap direkap akhir bulan.
          {auth.workspace && (
            <>
              {" "}
              Workspace aktif: <strong>{auth.workspace.name}</strong>.
            </>
          )}
        </p>
        <p style={{ marginTop: 18 }}>
          <Link href="/upload" className="btn btn-primary">
            Upload foto struk
          </Link>
        </p>
      </section>

      {auth.sampleMode && (
        <section className="glass panel" aria-live="polite" style={{ marginBottom: 20 }}>
          <h2>Mode data contoh — tanpa login</h2>
          <p className="sub">
            Yang tampil di bawah ini data contoh berlabel demo dan tidak
            tersimpan di mana pun. Masuk atau daftar untuk mencatat data
            bisnis Anda sendiri, atau masuk sebagai demo untuk mencoba
            workspace contoh yang tersimpan di server.
          </p>
        </section>
      )}

      {error ? (
        <section className="glass panel" aria-live="polite">
          <h2>Data belum dapat dimuat</h2>
          <p className="error-box">{error}</p>
        </section>
      ) : !stats ? (
        <section className="glass panel">
          <p className="empty">Memuat dashboard…</p>
        </section>
      ) : (
        <div className="dashboard-grid">
          <section className="glass panel" aria-labelledby="ringkasan-bulan">
            <p className="stat-label" id="ringkasan-bulan">
              Pengeluaran disetujui {formatMonthId(month)}
            </p>
            <p className="stat-total">{formatRupiah(stats.total)}</p>
            <div className="stat-row">
              <div>
                <div className="num">{stats.count}</div>
                <div className="cap">transaksi disetujui</div>
              </div>
              <div>
                <div className="num">{stats.pendingCount ?? pending.length}</div>
                <div className="cap">menunggu review</div>
              </div>
              <div>
                <div className="num">
                  {stats.count > 0 ? formatRupiah(Math.round(stats.total / stats.count)) : "Rp0"}
                </div>
                <div className="cap">rata-rata per struk</div>
              </div>
            </div>
            <p style={{ marginTop: 22 }}>
              <span className={`badge${mode === "ai" ? " is-ai" : ""}`}>
                <span className="dot" aria-hidden="true" />
                {mode === "ai"
                  ? "Ekstraksi AI aktif"
                  : mode === "demo"
                    ? "Mode data contoh — belum tersimpan"
                    : "Mode ekstraksi contoh berlabel"}
              </span>
            </p>
          </section>

          <section className="glass panel" aria-labelledby="per-kategori">
            <h2 id="per-kategori">Pengeluaran per kategori</h2>
            <p className="sub">
              Bulan {formatMonthId(month)}, hanya transaksi disetujui, diurutkan
              dari yang terbesar.
            </p>
            {stats.byCategory.length === 0 ? (
              <p className="empty">Belum ada pengeluaran disetujui bulan ini.</p>
            ) : (
              stats.byCategory.map((row) => (
                <div className="bar-row" key={row.category}>
                  <span className="name">{categoryLabel(row.category)}</span>
                  <span className="bar-track" aria-hidden="true">
                    <span
                      className="bar-fill"
                      style={{ display: "block", width: `${Math.max(4, (row.total / maxCategory) * 100)}%` }}
                    />
                  </span>
                  <span className="amount">{formatRupiah(row.total)}</span>
                </div>
              ))
            )}
          </section>

          <section className="glass panel" aria-labelledby="budget-bulan">
            <h2 id="budget-bulan">Budget bulan ini</h2>
            <p className="sub">
              Belanja disetujui terhadap batas per kategori.{" "}
              <Link href="/budgets">Kelola budget</Link>
            </p>
            {budgetedRows.length === 0 ? (
              <p className="empty">
                Belum ada budget bulan ini. Tetapkan batas per kategori supaya
                pengeluaran terkendali.
              </p>
            ) : (
              budgetedRows.map((row) => {
                const percent = Math.min(100, row.percentUsed || 0);
                const state =
                  row.percentUsed >= 100 ? "is-over" : row.percentUsed >= 80 ? "is-warn" : "";
                return (
                  <div className="budget-row" key={row.category}>
                    <div className="budget-head">
                      <span>{categoryLabel(row.category)}</span>
                      <span>
                        {formatRupiah(row.approvedSpend)} / {formatRupiah(row.limitAmount)}
                        {" · "}
                        {Math.round(row.percentUsed || 0)}%
                      </span>
                    </div>
                    <span className="bar-track" aria-hidden="true">
                      <span
                        className={`bar-fill ${state}`}
                        style={{ display: "block", width: `${Math.max(2, percent)}%` }}
                      />
                    </span>
                    {row.percentUsed >= 100 ? (
                      <p className="budget-note is-over">Budget kategori ini sudah terlampaui.</p>
                    ) : row.percentUsed >= 80 ? (
                      <p className="budget-note is-warn">Sudah memakai 80% budget atau lebih.</p>
                    ) : null}
                    {row.pendingSpend > 0 && (
                      <p className="budget-note">
                        Ditambah {formatRupiah(row.pendingSpend)} menunggu review.
                      </p>
                    )}
                  </div>
                );
              })
            )}
          </section>

          <section className="glass panel" aria-labelledby="antrean-review">
            <h2 id="antrean-review">Menunggu review</h2>
            <p className="sub">
              {auth.canReview && !auth.sampleMode
                ? "Transaksi dari staff masuk ke sini dulu sebelum dihitung di laporan."
                : "Transaksi pending belum dihitung di laporan sampai disetujui owner/admin."}
            </p>
            <TransactionList
              transactions={pending.slice(0, 6)}
              canReview={auth.canReview && !auth.sampleMode}
              onReview={handleReview}
              busyId={busyId}
            />
          </section>

          <section className="glass panel" aria-labelledby="terbaru" style={{ gridColumn: "1 / -1" }}>
            <h2 id="terbaru">Transaksi terbaru bulan ini</h2>
            <p className="sub">
              Klik transaksi untuk melihat rincian item.{" "}
              <Link href="/transactions">Lihat semua transaksi</Link>
            </p>
            <TransactionList transactions={transactions.slice(0, 6)} />
          </section>
        </div>
      )}
    </>
  );
}
