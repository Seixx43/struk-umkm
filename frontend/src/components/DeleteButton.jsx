"use client";

import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { deleteTransaction } from "@/lib/api";

export default function DeleteButton({ id, merchant }) {
  const router = useRouter();
  const dialogRef = useRef(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function handleDelete() {
    setBusy(true);
    setError("");
    try {
      await deleteTransaction(id);
      router.push("/transactions");
      router.refresh();
    } catch (err) {
      setBusy(false);
      setError(err.message);
    }
  }

  return (
    <>
      <button type="button" className="btn btn-ghost" onClick={() => dialogRef.current?.showModal()}>
        Hapus transaksi
      </button>
      <dialog ref={dialogRef} className="confirm" aria-labelledby="hapus-judul">
        <h2 id="hapus-judul">Hapus transaksi ini?</h2>
        <p style={{ lineHeight: 1.6, color: "var(--muted)" }}>
          Transaksi dari <strong>{merchant}</strong> akan dihapus permanen dari
          buku kas. Tindakan ini tidak bisa dibatalkan.
        </p>
        {error && (
          <p className="error-box" role="alert">
            {error}
          </p>
        )}
        <div className="dialog-actions">
          <button type="button" className="btn btn-ghost" onClick={() => dialogRef.current?.close()}>
            Batal
          </button>
          <button type="button" className="btn btn-danger" disabled={busy} onClick={handleDelete}>
            {busy ? "Menghapus…" : "Ya, hapus"}
          </button>
        </div>
      </dialog>
    </>
  );
}
