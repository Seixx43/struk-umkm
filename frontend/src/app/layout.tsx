import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Bricolage_Grotesque, Inter } from "next/font/google";
import AuthProvider from "@/components/AuthProvider";
import TopBar from "@/components/TopBar";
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

export const metadata: Metadata = {
  title: "StrukKu — Ekstraktor Struk untuk UMKM",
  description:
    "Foto struk belanja, StrukKu mengubahnya menjadi catatan pengeluaran terstruktur untuk UMKM Indonesia.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="id" className={`${display.variable} ${body.variable}`}>
      <body>
        <AuthProvider>
          <div className="shell">
            <TopBar />
            <main>{children}</main>
            <footer className="footer">
              StrukKu mengubah foto struk menjadi catatan pengeluaran
              terstruktur untuk tim UMKM Anda.
            </footer>
          </div>
        </AuthProvider>
      </body>
    </html>
  );
}
