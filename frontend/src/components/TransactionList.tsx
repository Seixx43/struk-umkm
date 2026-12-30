"use client";

import Link from "next/link";
import StatusBadge from "@/components/StatusBadge";
import { categoryLabel, formatDateId, formatRupiah } from "@/lib/format";
import type { Transaction } from "@/lib/types";

interface TransactionListProps {
  transactions: Transaction[];
  canReview?: boolean;
  onReview?: (tx: Transaction, approve: boolean) => void;
  busyId?: string;
}

/**
 * Daftar transaksi. Bila canReview dan onReview diberikan, transaksi
 * pending menampilkan tombol Setujui/Tolak langsung di daftar
 * (antrean approval).
 */
export default function TransactionList({
  transactions,
  canReview = false,
  onReview,
  busyId = "",
}: TransactionListProps) {
  if (!transactions || transactions.length === 0) {
    return (
      <p className="empty">
        Belum ada transaksi pada filter ini. Upload foto struk pertama Anda untuk
        mulai mencatat pengeluaran.
      </p>
    );
  }
  return (
    <ul className="tx-list">
      {transactions.map((tx) => (
        <li key={tx.id} className="tx-row">
          <Link href={`/transactions/${tx.id}`} className="tx-item">
            <span>
              <span className="tx-merchant">{tx.merchant}</span>{" "}
              <StatusBadge status={tx.status} />
              <span className="tx-meta" style={{ display: "block" }}>
                {formatDateId(tx.date)} · {categoryLabel(tx.category)} · {tx.paymentMethod}
              </span>
            </span>
            <span className="tx-amount">{formatRupiah(tx.total)}</span>
          </Link>
          {canReview && onReview && tx.status === "pending" && (
            <span className="review-actions">
              <button
                type="button"
                className="btn btn-primary btn-small"
                disabled={busyId === tx.id}
                onClick={() => onReview(tx, true)}
              >
                Setujui
              </button>
              <button
                type="button"
                className="btn btn-ghost btn-small"
                disabled={busyId === tx.id}
                onClick={() => onReview(tx, false)}
              >
                Tolak
              </button>
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}
