import { Bricolage_Grotesque, Inter } from "next/font/google";
import Link from "next/link";
import "./globals.css";

const display = Bricolage_Grotesque({
  subsets: ["latin"],
  weight: ["600", "700"],
  variable: "--font-display",
});
const body = Inter({
  subsets: ["latin"],
  weight: ["400", "500", "600"],
  variable: "--font-body",
});

export const metadata = {
  title: "StrukKu — Ekstraktor Struk untuk UMKM",
  description:
    "Foto struk belanja, StrukKu mengubahnya menjadi catatan pengeluaran terstruktur untuk UMKM Indonesia.",
};

function ReceiptIcon() {
  return (
    <svg width="30" height="30" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path
        d="M6 3h12v18l-2-1.4L14 21l-2-1.4L10 21l-2-1.4L6 21V3Z"
        fill="#0f766e"
      />
      <path d="M9 8h6M9 12h6" stroke="#fff" strokeWidth="1.7" strokeLinecap="round" />
    </svg>
  );
}

export default function RootLayout({ children }) {
  return (
    <html lang="id" className={`${display.variable} ${body.variable}`}>
      <body>
        <div className="shell">
          <header className="topbar glass">
            <Link href="/" className="wordmark" aria-label="StrukKu, ke dashboard">
              <ReceiptIcon />
              <span>
                StrukKu
                <small>Ekstraktor struk untuk UMKM</small>
              </span>
            </Link>
            <nav className="nav" aria-label="Navigasi utama">
              <Link href="/">Dashboard</Link>
              <Link href="/upload">Upload Struk</Link>
              <Link href="/transactions">Transaksi</Link>
            </nav>
          </header>
          <main>{children}</main>
          <footer className="footer">
            StrukKu mengubah foto struk menjadi catatan pengeluaran terstruktur.
            Data tersimpan di PostgreSQL melalui API Go; ekstraksi memakai Gemini
            vision bila kunci API terpasang, atau mode contoh bila belum.
          </footer>
        </div>
      </body>
    </html>
  );
}
