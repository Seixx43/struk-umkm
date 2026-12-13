import Link from "next/link";
import TransactionList from "@/components/TransactionList";
import { getHealth, getStats, listTransactions } from "@/lib/api";
import { categoryLabel, currentMonth, formatMonthId, formatRupiah } from "@/lib/format";

export const dynamic = "force-dynamic";

export default async function DashboardPage() {
  const month = currentMonth();
  let stats = null;
  let transactions = [];
  let mode = null;
  let demo = false;
  let error = null;
  try {
    const [statsResult, listResult, health] = await Promise.all([
      getStats(month),
      listTransactions({ month }),
      getHealth(),
    ]);
    stats = statsResult;
    transactions = listResult.transactions;
    mode = health.mode;
    demo = Boolean(health.demo);
  } catch (err) {
    error = err.message;
  }

  const maxCategory = stats?.byCategory?.[0]?.total || 1;

  return (
    <>
      <section className="hero">
        <h1>Struk menumpuk, catatan tetap rapi.</h1>
        <p>
          Foto struk belanja bahan baku, kemasan, atau transport — StrukKu membaca
          merchant, item, dan totalnya, lalu menyimpannya sebagai pengeluaran
          terkategori yang siap direkap akhir bulan.
        </p>
        <p style={{ marginTop: 18 }}>
          <Link href="/upload" className="btn btn-primary">
            Upload foto struk
          </Link>
        </p>
      </section>

      {demo && (
        <section className="glass panel" aria-live="polite" style={{ marginBottom: 20 }}>
          <h2>Mode demo — backend belum terhubung</h2>
          <p className="sub">
            Yang tampil di bawah ini data contoh supaya tampilannya bisa dinilai
            tanpa Docker. Upload tetap bisa dicoba, tapi menyimpan data butuh
            backend: jalankan <code>docker compose up --build</code> dari folder
            proyek, lalu muat ulang halaman ini.
          </p>
        </section>
      )}

      {error ? (
        <section className="glass panel" aria-live="polite">
          <h2>Backend belum terhubung</h2>
          <p className="sub">
            Dashboard mengambil data dari API Go. Pastikan backend berjalan
            (lihat README), lalu muat ulang halaman ini.
          </p>
          <p className="error-box">{error}</p>
        </section>
      ) : (
        <div className="dashboard-grid">
          <section className="glass panel" aria-labelledby="ringkasan-bulan">
            <p className="stat-label" id="ringkasan-bulan">
              Pengeluaran {formatMonthId(month)}
            </p>
            <p className="stat-total">{formatRupiah(stats.total)}</p>
            <div className="stat-row">
              <div>
                <div className="num">{stats.count}</div>
                <div className="cap">transaksi tercatat</div>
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
                  ? "Ekstraksi AI aktif (Gemini)"
                  : mode === "demo"
                    ? "Mode demo frontend — data contoh, belum tersimpan"
                    : "Mode contoh — isi GEMINI_API_KEY untuk ekstraksi AI asli"}
              </span>
            </p>
          </section>

          <section className="glass panel" aria-labelledby="per-kategori">
            <h2 id="per-kategori">Pengeluaran per kategori</h2>
            <p className="sub">Bulan {formatMonthId(month)}, diurutkan dari yang terbesar.</p>
            {stats.byCategory.length === 0 ? (
              <p className="empty">Belum ada pengeluaran bulan ini.</p>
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
