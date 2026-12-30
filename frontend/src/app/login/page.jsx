"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useAuth } from "@/components/AuthProvider";

export default function LoginPage() {
  const router = useRouter();
  const { login, demoLogin, enterSampleMode } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  async function handleSubmit(event) {
    event.preventDefault();
    setBusy("login");
    setError("");
    try {
      await login(email, password);
      router.push("/");
    } catch (err) {
      setError(err.message);
      setBusy("");
    }
  }

  async function handleDemo() {
    setBusy("demo");
    setError("");
    try {
      await demoLogin();
      router.push("/");
    } catch (err) {
      setError(
        `${err.message} Akun demo hanya tersedia bila server mengaktifkan seed demo.`,
      );
      setBusy("");
    }
  }

  return (
    <>
      <section className="hero">
        <h1>Masuk ke StrukKu</h1>
        <p>Catatan pengeluaran tim UMKM Anda, terpisah rapi per workspace.</p>
      </section>

      <section className="glass panel auth-panel" aria-labelledby="masuk-judul">
        <h2 id="masuk-judul">Masuk</h2>
        <form onSubmit={handleSubmit}>
          <label className="field">
            <span>Email</span>
            <input
              type="email"
              required
              autoComplete="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
            />
          </label>
          <label className="field">
            <span>Password</span>
            <input
              type="password"
              required
              autoComplete="current-password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
          </label>
          {error && (
            <p className="error-box" role="alert">
              {error}
            </p>
          )}
          <button type="submit" className="btn btn-primary" disabled={busy !== ""}>
            {busy === "login" ? "Memproses…" : "Masuk"}
          </button>
        </form>

        <div className="auth-divider" aria-hidden="true">
          <span>atau</span>
        </div>

        <div className="auth-actions">
          <button type="button" className="btn btn-ghost" disabled={busy !== ""} onClick={handleDemo}>
            {busy === "demo" ? "Memproses…" : "Masuk sebagai demo"}
          </button>
          <button type="button" className="btn btn-ghost" disabled={busy !== ""} onClick={enterSampleMode}>
            Lihat data contoh tanpa login
          </button>
        </div>
        <p className="sub" style={{ marginTop: 14 }}>
          Akun demo publik: demo@strukku.id — datanya contoh dan bisa berubah.
          Mode data contoh tidak menyimpan apa pun.
        </p>
        <p className="sub">
          Belum punya akun? <Link href="/register">Daftar gratis</Link>
        </p>
      </section>
    </>
  );
}
