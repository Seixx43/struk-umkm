"use client";

import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { deleteTransaction, errorMessage } from "@/lib/api";

export default function DeleteButton({ id, merchant }: { id: string; merchant: string }) {
  const router = useRouter();
  const dialogRef = useRef<HTMLDialogElement>(null);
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
      setError(errorMessage(err));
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
