import Link from "next/link";
import { categoryLabel, formatDateId, formatRupiah } from "@/lib/format";

export default function TransactionList({ transactions }) {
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
        <li key={tx.id}>
          <Link href={`/transactions/${tx.id}`} className="tx-item">
            <span>
              <span className="tx-merchant">{tx.merchant}</span>
              <span className="tx-meta" style={{ display: "block" }}>
                {formatDateId(tx.date)} · {categoryLabel(tx.category)} · {tx.paymentMethod}
              </span>
            </span>
            <span className="tx-amount">{formatRupiah(tx.total)}</span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
