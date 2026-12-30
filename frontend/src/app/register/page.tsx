"use client";

import { Suspense, useState, type FormEvent } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useAuth } from "@/components/AuthProvider";
import { errorMessage } from "@/lib/api";
import { safeInternalPath } from "@/lib/format";
import type { RegisterPayload } from "@/lib/types";

function RegisterForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  // Tujuan setelah daftar (mis. tautan undangan); hanya path internal.
  const nextPath = safeInternalPath(searchParams.get("next"));
  const { register, enterSampleMode } = useAuth();
  const [form, setForm] = useState<Required<RegisterPayload>>({
    name: "",
    email: "",
    password: "",
    workspaceName: "",
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  function update<K extends keyof RegisterPayload>(field: K, value: RegisterPayload[K]) {
    setForm((prev) => ({ ...prev, [field]: value }));
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await register(form);
      router.push(nextPath);
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  return (
    <>
      <section className="hero">
        <h1>Buat akun StrukKu</h1>
        <p>
          Workspace pertama Anda langsung dibuat dan Anda menjadi owner-nya.
          Rekan tim bisa ditambahkan setelah mereka mendaftar.
        </p>
      </section>

      <section className="glass panel auth-panel" aria-labelledby="daftar-judul">
        <h2 id="daftar-judul">Daftar</h2>
        <form onSubmit={handleSubmit}>
          <label className="field">
            <span>Nama</span>
            <input
              type="text"
              required
              autoComplete="name"
              value={form.name}
              onChange={(event) => update("name", event.target.value)}
            />
          </label>
          <label className="field">
            <span>Email</span>
            <input
              type="email"
              required
              autoComplete="email"
              value={form.email}
              onChange={(event) => update("email", event.target.value)}
            />
          </label>
          <label className="field">
            <span>Password (minimal 8 karakter)</span>
            <input
              type="password"
              required
              minLength={8}
              autoComplete="new-password"
              value={form.password}
              onChange={(event) => update("password", event.target.value)}
            />
          </label>
          <label className="field">
            <span>Nama bisnis / workspace</span>
            <input
              type="text"
              placeholder="cth. Dapur Bu Sari"
              value={form.workspaceName}
              onChange={(event) => update("workspaceName", event.target.value)}
            />
          </label>
          {error && (
            <p className="error-box" role="alert">
              {error}
            </p>
          )}
          <button type="submit" className="btn btn-primary" disabled={busy}>
            {busy ? "Memproses…" : "Daftar dan mulai"}
          </button>
        </form>
        <p className="sub" style={{ marginTop: 16 }}>
          Sudah punya akun?{" "}
          <Link href={nextPath === "/" ? "/login" : `/login?next=${encodeURIComponent(nextPath)}`}>
            Masuk
          </Link>
          {" · "}
          <button type="button" className="link-button" onClick={enterSampleMode}>
            Lihat data contoh tanpa login
          </button>
        </p>
      </section>
    </>
  );
}

export default function RegisterPage() {
  return (
    <Suspense
      fallback={
        <section className="glass panel">
          <p className="empty">Memuat…</p>
        </section>
      }
    >
      <RegisterForm />
    </Suspense>
  );
}
