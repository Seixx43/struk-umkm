"use client";

import { use, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useAuth } from "@/components/AuthProvider";
import { acceptInvite, errorMessage } from "@/lib/api";
import type { Role } from "@/lib/types";

const ROLE_LABELS: Record<Role, string> = { owner: "Owner", admin: "Admin", staff: "Staff" };

export default function InvitePage({
  params,
}: {
  params: Promise<{ token: string }>;
}) {
  const { token } = use(params);
  const router = useRouter();
  const auth = useAuth();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [joined, setJoined] = useState<{ name: string; role: Role } | null>(null);
  const redirectTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (redirectTimer.current) clearTimeout(redirectTimer.current);
    },
    [],
  );

  const invitePath = `/invite/${encodeURIComponent(token)}`;
  const loginHref = `/login?next=${encodeURIComponent(invitePath)}`;
  const registerHref = `/register?next=${encodeURIComponent(invitePath)}`;

  async function handleAccept() {
    setBusy(true);
    setError("");
    try {
      const result = await acceptInvite(token);
      auth.applyJoinedWorkspace(result.workspace);
      setJoined({ name: result.workspace.name, role: result.workspace.role });
      redirectTimer.current = setTimeout(() => router.push("/"), 1600);
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  }

  return (
    <>
      <section className="hero">
        <h1>Undangan workspace StrukKu</h1>
        <p>
          Anda diundang bergabung ke workspace tim di StrukKu untuk mencatat
          pengeluaran bersama dari foto struk.
        </p>
      </section>

      <section className="glass panel auth-panel" aria-labelledby="undangan-judul">
        <h2 id="undangan-judul">Terima undangan</h2>

        {joined ? (
          <div role="status">
            <p className="warn-box">
              Berhasil! Anda sekarang bergabung ke workspace{" "}
              <strong>{joined.name}</strong> sebagai {ROLE_LABELS[joined.role]}.
              Workspace tersebut sudah menjadi workspace aktif Anda.
              Mengalihkan ke dashboard…
            </p>
            <p style={{ marginTop: 16 }}>
              <Link href="/" className="btn btn-primary">
                Ke dashboard sekarang
              </Link>
            </p>
          </div>
        ) : auth.loading ? (
          <p className="empty">Memuat…</p>
        ) : auth.user && !auth.sampleMode ? (
          <>
            <p className="sub">
              Anda masuk sebagai <strong>{auth.user.email}</strong>. Undangan
              hanya bisa diterima oleh akun dengan email yang diundang. Klik
              tombol di bawah untuk bergabung.
            </p>
            {error && (
              <div className="error-box" role="alert">
                <p style={{ margin: 0 }}>{error}</p>
                <p style={{ margin: "8px 0 0" }}>
                  Bila undangan sudah kedaluwarsa atau pernah dipakai, minta
                  pengundang membuat tautan baru. Bila email Anda berbeda dari
                  yang diundang, keluar lalu masuk dengan email tersebut.
                </p>
              </div>
            )}
            <button
              type="button"
              className="btn btn-primary"
              disabled={busy}
              onClick={handleAccept}
            >
              {busy ? "Memproses…" : "Terima undangan"}
            </button>
          </>
        ) : (
          <>
            <p className="sub">
              {auth.sampleMode
                ? "Anda sedang di mode data contoh. Untuk menerima undangan, masuk dengan akun asli yang emailnya diundang."
                : "Untuk menerima undangan, masuk dulu dengan akun yang emailnya diundang. Belum punya akun? Daftar dengan email yang sama persis seperti yang diundang, lalu Anda akan kembali ke halaman ini."}
            </p>
            <div className="auth-actions">
              <Link href={loginHref} className="btn btn-primary">
                Masuk untuk menerima
              </Link>
              <Link href={registerHref} className="btn btn-ghost">
                Daftar akun baru
              </Link>
            </div>
          </>
        )}
      </section>
    </>
  );
}
