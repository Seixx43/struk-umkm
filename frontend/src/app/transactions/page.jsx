import TransactionList from "@/components/TransactionList";
import { csvExportUrl, listTransactions } from "@/lib/api";
import { CATEGORIES, formatRupiah } from "@/lib/format";

export const dynamic = "force-dynamic";
export const metadata = { title: "Transaksi — StrukKu" };

export default async function TransactionsPage({ searchParams }) {
  const params = await searchParams;
  const filter = {
    month: params.month || "",
    category: params.category || "",
    q: params.q || "",
  };

  let transactions = [];
  let error = null;
  try {
    const result = await listTransactions(filter);
    transactions = result.transactions;
  } catch (err) {
    error = err.message;
  }
  const total = transactions.reduce((sum, tx) => sum + tx.total, 0);

  return (
    <>
      <section className="hero">
        <h1>Semua transaksi</h1>
        <p>Filter per bulan, kategori, atau nama merchant, lalu ekspor ke CSV untuk pembukuan.</p>
      </section>

      <section className="glass panel" aria-labelledby="daftar-transaksi">
        <h2 id="daftar-transaksi" className="sr-only">
          Daftar transaksi
        </h2>
        <form className="filter-bar" method="get">
          <label className="field">
            <span>Bulan</span>
            <input type="month" name="month" defaultValue={filter.month} />
          </label>
          <label className="field">
            <span>Kategori</span>
            <select name="category" defaultValue={filter.category}>
              <option value="">Semua kategori</option>
              {CATEGORIES.map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>Merchant</span>
            <input type="text" name="q" placeholder="cth. Sinar Jaya" defaultValue={filter.q} />
          </label>
          <button type="submit" className="btn btn-primary">
            Terapkan filter
          </button>
          <a className="btn btn-ghost" href={csvExportUrl(filter)}>
            Ekspor CSV
          </a>
        </form>

        {error ? (
          <p className="error-box" role="alert">
            Backend belum terhubung: {error}
          </p>
        ) : (
          <>
            <p className="sub" aria-live="polite">
              {transactions.length} transaksi · total {formatRupiah(total)}
            </p>
            <TransactionList transactions={transactions} />
          </>
        )}
      </section>
    </>
  );
}
