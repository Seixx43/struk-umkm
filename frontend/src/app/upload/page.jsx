import UploadFlow from "@/components/UploadFlow";

export const metadata = { title: "Upload Struk — StrukKu" };

export default function UploadPage() {
  return (
    <>
      <section className="hero">
        <h1>Upload struk, sisanya biar StrukKu.</h1>
        <p>
          Hasil bacaan selalu Anda periksa dulu sebelum masuk buku kas —
          tidak ada angka yang tersimpan tanpa persetujuan Anda.
        </p>
      </section>
      <UploadFlow />
    </>
  );
}
