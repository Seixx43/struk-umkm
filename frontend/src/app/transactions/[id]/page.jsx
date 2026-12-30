"use client";

import { use, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRequireAuth } from "@/components/AuthProvider";
import DeleteButton from "@/components/DeleteButton";
import StatusBadge from "@/components/StatusBadge";
import { getTransaction, reviewTransaction } from "@/lib/api";
import { categoryLabel, formatDateId, formatRupiah } from "@/lib/format";

const SOURCE_LABELS = {
  ai: "Ekstraksi AI",
  contoh: "Mode contoh berlabel",
  manual: "Input manual",
};

export default function TransactionDetailPage({ params }) {
  const { id } = use(params);
  const auth = useRequireAuth();
  const [tx, setTx] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      setTx(await getTransaction(id));
    } catch (err) {
      setError(err.message);
    }
  }, [id]);

  useEffect(() => {
    if (!auth.loading && (auth.user || auth.sampleMode)) load();
  }, [auth.loading, auth.user, auth.sampleMode, auth.workspaceVersion, load]);

  async function handleReview(approve) {
    setBusy(true);
    setError("");
    try {
      setTx(await reviewTransaction(id, approve));
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }

  if (error && !tx) {
    return (
      <section className="glass panel">
        <h1>Transaksi tidak dapat dimuat</h1>
        <p className="error-box" role="alert" style={{ marginTop: 16 }}>{error}</p>
        <p style={{ marginTop: 16 }}>
          <Link href="/transactions">← Kembali ke daftar transaksi</Link>
        </p>
      </section>
    );
  }
  if (!tx) {
    return (
      <section className="glass panel">
        <p className="empty">Memuat transaksi…</p>
      </section>
    );
  }

  const itemsTotal = tx.items.reduce((sum, item) => sum + item.qty * item.unitPrice, 0);

  return (
    <>
      <section className="hero">
        <p>
          <Link href="/transactions">← Kembali ke daftar transaksi</Link>
        </p>
        <h1>{tx.merchant}</h1>
        <p>
          {formatDateId(tx.date)} · {categoryLabel(tx.category)} · {tx.paymentMethod}{" "}
          <StatusBadge status={tx.status} />
        </p>
      </section>

      <section className="glass panel" aria-labelledby="rincian">
        <h2 id="rincian">Rincian item</h2>
        <table className="items-table">
          <thead>
            <tr>
              <th scope="col">Item</th>
              <th scope="col">Qty</th>
              <th scope="col">Harga satuan</th>
              <th scope="col">Subtotal</th>
            </tr>
          </thead>
          <tbody>
            {tx.items.map((item, index) => (
              <tr key={index}>
                <td>{item.name}</td>
                <td>{item.qty}</td>
                <td>{formatRupiah(item.unitPrice)}</td>
                <td className="subtotal-cell">{formatRupiah(item.qty * item.unitPrice)}</td>
              </tr>
            ))}
          </tbody>
        </table>

        <dl className="detail-rows">
          <dt>Subtotal item</dt>
          <dd>{formatRupiah(itemsTotal)}</dd>
          <dt>Pajak</dt>
          <dd>{formatRupiah(tx.tax)}</dd>
          <dt>Diskon</dt>
          <dd>{formatRupiah(tx.discount)}</dd>
          <dt>Total dibayar</dt>
          <dd style={{ fontSize: "1.2rem" }}>{formatRupiah(tx.total)}</dd>
          <dt>Status review</dt>
          <dd><StatusBadge status={tx.status} /></dd>
          <dt>Sumber data</dt>
          <dd>{SOURCE_LABELS[tx.source] || tx.source}</dd>
        </dl>

        {error && (
          <p className="error-box" role="alert">{error}</p>
        )}

        {auth.sampleMode ? (
          <p className="warn-box" role="status">
            Mode data contoh — transaksi contoh berlabel demo, belum bisa
            dihapus, diubah, atau direview.
          </p>
        ) : (
          <div className="detail-actions">
            {auth.canReview && tx.status === "pending" && (
              <>
                <button type="button" className="btn btn-primary" disabled={busy}
                  onClick={() => handleReview(true)}>
                  Setujui transaksi
                </button>
                <button type="button" className="btn btn-ghost" disabled={busy}
                  onClick={() => handleReview(false)}>
                  Tolak transaksi
                </button>
              </>
            )}
            <DeleteButton id={tx.id} merchant={tx.merchant} />
          </div>
        )}
      </section>
    </>
  );
}
