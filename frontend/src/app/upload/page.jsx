"use client";

import { useRequireAuth } from "@/components/AuthProvider";
import UploadFlow from "@/components/UploadFlow";

export default function UploadPage() {
  const auth = useRequireAuth();
  return (
    <>
      <section className="hero">
        <h1>Upload struk, sisanya biar StrukKu.</h1>
        <p>
          Hasil bacaan selalu Anda periksa dulu sebelum masuk buku kas —
          tidak ada angka yang tersimpan tanpa persetujuan Anda.
          {auth.role === "staff" &&
            " Sebagai staff, transaksi yang Anda simpan masuk antrean review owner/admin."}
          {auth.sampleMode &&
            " Anda sedang di mode data contoh: hasil ekstraksi contoh dan belum bisa disimpan."}
        </p>
      </section>
      {!auth.loading && (auth.user || auth.sampleMode) && <UploadFlow />}
    </>
  );
}
