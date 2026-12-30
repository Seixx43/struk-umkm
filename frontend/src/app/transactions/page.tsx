"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useRequireAuth } from "@/components/AuthProvider";
import TransactionList from "@/components/TransactionList";
import {
  downloadCsv,
  downloadMonthlyPdf,
  errorMessage,
  listTransactions,
  reviewTransaction,
} from "@/lib/api";
import { CATEGORIES, currentMonth, formatMonthId, formatRupiah } from "@/lib/format";
import type { Transaction, TransactionFilters } from "@/lib/types";

type FilterState = Required<TransactionFilters>;

export default function TransactionsPage() {
  const auth = useRequireAuth();
  const [filter, setFilter] = useState<FilterState>({ month: "", category: "", q: "", status: "" });
  const [applied, setApplied] = useState<FilterState>(filter);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [error, setError] = useState("");
  const [busyId, setBusyId] = useState("");
  const [csvBusy, setCsvBusy] = useState(false);
  const [pdfBusy, setPdfBusy] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      const result = await listTransactions(applied);
      setTransactions(result.transactions);
    } catch (err) {
      setError(errorMessage(err));
    }
  }, [applied]);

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

  async function handleCsv() {
    setCsvBusy(true);
    setError("");
    try {
      await downloadCsv(applied);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setCsvBusy(false);
    }
  }

  // Laporan PDF mengikuti bulan pada filter yang sedang diterapkan;
  // tanpa filter bulan, pakai bulan berjalan.
  const pdfMonth = applied.month || currentMonth();

  async function handlePdf() {
    setPdfBusy(true);
    setError("");
    try {
      await downloadMonthlyPdf(pdfMonth);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setPdfBusy(false);
    }
  }

  const total = transactions.reduce((sum, tx) => sum + tx.total, 0);

  return (
    <>
      <section className="hero">
        <h1>Semua transaksi</h1>
        <p>
          Filter per bulan, kategori, status review, atau nama merchant, lalu
          ekspor CSV untuk pembukuan (CSV hanya berisi transaksi disetujui)
          atau unduh laporan PDF bulanan.
        </p>
      </section>

      <section className="glass panel" aria-labelledby="daftar-transaksi">
        <h2 id="daftar-transaksi" className="sr-only">Daftar transaksi</h2>
        <form
          className="filter-bar"
          onSubmit={(event: FormEvent<HTMLFormElement>) => {
            event.preventDefault();
            setApplied(filter);
          }}
        >
          <label className="field">
            <span>Bulan</span>
            <input type="month" value={filter.month}
              onChange={(event) => setFilter({ ...filter, month: event.target.value })} />
          </label>
          <label className="field">
            <span>Kategori</span>
            <select value={filter.category}
              onChange={(event) => setFilter({ ...filter, category: event.target.value })}>
              <option value="">Semua kategori</option>
              {CATEGORIES.map(([value, label]) => (
                <option key={value} value={value}>{label}</option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>Status</span>
            <select value={filter.status}
              onChange={(event) => setFilter({ ...filter, status: event.target.value })}>
              <option value="">Semua status</option>
              <option value="pending">Menunggu review</option>
              <option value="approved">Disetujui</option>
              <option value="rejected">Ditolak</option>
            </select>
          </label>
          <label className="field">
            <span>Merchant</span>
            <input type="text" placeholder="cth. Sinar Jaya" value={filter.q}
              onChange={(event) => setFilter({ ...filter, q: event.target.value })} />
          </label>
          <button type="submit" className="btn btn-primary">Terapkan filter</button>
          {auth.sampleMode ? (
            <>
              <span className="btn btn-ghost" aria-disabled="true" title="Butuh akun">
                Ekspor CSV (butuh akun)
              </span>
              <span className="btn btn-ghost" aria-disabled="true" title="Butuh akun">
                Unduh PDF (butuh akun)
              </span>
            </>
          ) : (
            <>
              <button type="button" className="btn btn-ghost" disabled={csvBusy} onClick={handleCsv}>
                {csvBusy ? "Menyiapkan…" : "Ekspor CSV"}
              </button>
              <button
                type="button"
                className="btn btn-ghost"
                disabled={pdfBusy}
                onClick={handlePdf}
                title={`Laporan PDF ${formatMonthId(pdfMonth)}`}
              >
                {pdfBusy ? "Menyiapkan…" : "Unduh PDF"}
              </button>
            </>
          )}
        </form>

        {auth.sampleMode && (
          <p className="warn-box" role="status" style={{ marginBottom: 18 }}>
            Mode data contoh — daftar di bawah ini contoh berlabel demo dan
            tidak tersimpan di database.
          </p>
        )}

        {error ? (
          <p className="error-box" role="alert">{error}</p>
        ) : (
          <>
            <p className="sub" aria-live="polite">
              {transactions.length} transaksi · total {formatRupiah(total)}
            </p>
            <TransactionList
              transactions={transactions}
              canReview={auth.canReview && !auth.sampleMode}
              onReview={handleReview}
              busyId={busyId}
            />
          </>
        )}
      </section>
    </>
  );
}
