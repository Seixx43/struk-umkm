import Link from "next/link";
import { notFound } from "next/navigation";
import DeleteButton from "@/components/DeleteButton";
import { getTransaction } from "@/lib/api";
import { categoryLabel, formatDateId, formatRupiah } from "@/lib/format";

export const dynamic = "force-dynamic";

const SOURCE_LABELS = {
  ai: "Ekstraksi AI (Gemini)",
  contoh: "Mode contoh",
  manual: "Input manual",
};

export default async function TransactionDetailPage({ params }) {
  const { id } = await params;
  let tx;
  try {
    tx = await getTransaction(id);
  } catch (err) {
    if (/tidak ditemukan/i.test(err.message)) notFound();
    return (
      <section className="glass panel">
        <h1>Transaksi tidak dapat dimuat</h1>
        <p className="error-box" role="alert" style={{ marginTop: 16 }}>
          {err.message}
        </p>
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
          {formatDateId(tx.date)} · {categoryLabel(tx.category)} · {tx.paymentMethod}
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
          <dt>Sumber data</dt>
          <dd>{SOURCE_LABELS[tx.source] || tx.source}</dd>
        </dl>

        {tx.demo ? (
          <p className="warn-box" role="status">
            Mode demo — transaksi contoh, backend belum terhubung jadi belum
            bisa dihapus atau diubah.
          </p>
        ) : (
          <DeleteButton id={tx.id} merchant={tx.merchant} />
        )}
      </section>
    </>
  );
}
