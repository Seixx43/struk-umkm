"use client";

import { use, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRequireAuth } from "@/components/AuthProvider";
import DeleteButton from "@/components/DeleteButton";
import StatusBadge from "@/components/StatusBadge";
import {
  errorMessage,
  fetchReceiptBlob,
  getTransaction,
  reviewTransaction,
} from "@/lib/api";
import { categoryLabel, formatDateId, formatRupiah } from "@/lib/format";
import type { Transaction } from "@/lib/types";

const SOURCE_LABELS: Record<string, string> = {
  ai: "Ekstraksi AI",
  contoh: "Mode contoh berlabel",
  manual: "Input manual",
};

function formatFileSize(bytes: number | undefined): string {
  if (!bytes || bytes <= 0) return "";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1).replace(".", ",")} MB`;
}

export default function TransactionDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const auth = useRequireAuth();
  const [tx, setTx] = useState<Transaction | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [receiptUrl, setReceiptUrl] = useState<string | null>(null);
  const [receiptLoading, setReceiptLoading] = useState(false);
  const [receiptError, setReceiptError] = useState("");

  const load = useCallback(async () => {
    setError("");
    try {
      setTx(await getTransaction(id));
    } catch (err) {
      setError(errorMessage(err));
    }
  }, [id]);

  useEffect(() => {
    if (!auth.loading && (auth.user || auth.sampleMode)) void load();
  }, [auth.loading, auth.user, auth.sampleMode, auth.workspaceVersion, load]);

  // Foto struk diambil sebagai blob (cookie + header workspace), lalu
  // ditampilkan lewat object URL yang dicabut saat komponen dilepas.
  const hasReceipt = Boolean(tx?.hasReceipt) && !auth.sampleMode;
  useEffect(() => {
    if (!hasReceipt) return;
    let cancelled = false;
    let objectUrl: string | null = null;
    setReceiptLoading(true);
    setReceiptError("");
    fetchReceiptBlob(id)
      .then((blob) => {
        if (cancelled) return;
        objectUrl = URL.createObjectURL(blob);
        setReceiptUrl(objectUrl);
      })
      .catch((err: unknown) => {
        if (!cancelled) setReceiptError(errorMessage(err));
      })
      .finally(() => {
        if (!cancelled) setReceiptLoading(false);
      });
    return () => {
      cancelled = true;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
      setReceiptUrl(null);
    };
  }, [hasReceipt, id, auth.workspaceVersion]);

  async function handleReview(approve: boolean) {
    setBusy(true);
    setError("");
    try {
      setTx(await reviewTransaction(id, approve));
    } catch (err) {
      setError(errorMessage(err));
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
  const receiptSize = formatFileSize(tx.receiptSize);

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

        {hasReceipt && (
          <div className="receipt-block">
            <h3>Foto struk</h3>
            {receiptLoading ? (
              <p className="empty">Memuat foto struk…</p>
            ) : receiptError ? (
              <p className="error-box" role="alert">{receiptError}</p>
            ) : receiptUrl ? (
              <>
                {/* Foto struk dari blob terautentikasi; bukan aset publik. */}
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  className="receipt-img"
                  src={receiptUrl}
                  alt={`Foto struk ${tx.merchant}`}
                />
                {receiptSize && <p className="tx-meta">Ukuran berkas {receiptSize}</p>}
              </>
            ) : null}
          </div>
        )}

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
