"use client";

/**
 * Alur upload -> ekstraksi -> edit -> simpan.
 * Pola dropzone (drag & drop, preview, validasi tipe/ukuran, paste)
 * diadaptasi dari komponen "File Dropzone" di 21st.dev; material dan
 * warnanya diganti liquid glass StrukKu. Lihat README untuk atribusi.
 */
import { useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { createTransaction, extractReceipt } from "@/lib/api";
import { CATEGORIES, formatRupiah } from "@/lib/format";

const MAX_BYTES = 5 * 1024 * 1024;
const ALLOWED = ["image/jpeg", "image/png", "image/webp"];

function emptyItem() {
  return { name: "", qty: 1, unitPrice: 0 };
}

export default function UploadFlow() {
  const router = useRouter();
  const inputRef = useRef(null);
  const [dragging, setDragging] = useState(false);
  const [preview, setPreview] = useState(null);
  const [fileName, setFileName] = useState("");
  const [status, setStatus] = useState("idle"); // idle | extracting | editing | saving
  const [error, setError] = useState("");
  const [mode, setMode] = useState(null);
  const [warnings, setWarnings] = useState([]);
  const [form, setForm] = useState(null);

  async function handleFile(file) {
    setError("");
    if (!file) return;
    if (!ALLOWED.includes(file.type)) {
      setError("Tipe file tidak didukung. Gunakan foto JPG, PNG, atau WebP.");
      return;
    }
    if (file.size > MAX_BYTES) {
      setError("Ukuran file melebihi batas 5MB. Perkecil foto lalu coba lagi.");
      return;
    }
    setFileName(file.name);
    setPreview(URL.createObjectURL(file));
    setStatus("extracting");
    try {
      const result = await extractReceipt(file);
      setMode(result.mode);
      setWarnings(result.warnings || []);
      setForm({
        ...result.extraction,
        items: result.extraction.items.length ? result.extraction.items : [emptyItem()],
      });
      setStatus("editing");
    } catch (err) {
      setStatus("idle");
      setError(err.message);
    }
  }

  function updateField(field, value) {
    setForm((prev) => ({ ...prev, [field]: value }));
  }

  function updateItem(index, field, value) {
    setForm((prev) => ({
      ...prev,
      items: prev.items.map((item, i) => (i === index ? { ...item, [field]: value } : item)),
    }));
  }

  const itemsTotal = form
    ? form.items.reduce((sum, item) => sum + (Number(item.qty) || 0) * (Number(item.unitPrice) || 0), 0)
    : 0;
  const expectedTotal = form ? itemsTotal + Number(form.tax || 0) - Number(form.discount || 0) : 0;
  const totalMismatch = form && Math.abs(expectedTotal - Number(form.total || 0)) > Math.max(100, Number(form.total || 0) / 100);

  async function handleSave(event) {
    event.preventDefault();
    setError("");
    setStatus("saving");
    try {
      const payload = {
        merchant: form.merchant,
        date: form.date,
        items: form.items.map((item) => ({
          name: item.name,
          qty: Number(item.qty),
          unitPrice: Number(item.unitPrice),
        })),
        subtotal: itemsTotal,
        tax: Number(form.tax || 0),
        discount: Number(form.discount || 0),
        total: Number(form.total),
        paymentMethod: form.paymentMethod,
        category: form.category,
      };
      const saved = await createTransaction(payload, mode === "ai" ? "ai" : "contoh");
      router.push(`/transactions/${saved.id}`);
      router.refresh();
    } catch (err) {
      setStatus("editing");
      setError(err.message);
    }
  }

  return (
    <>
      <section className="glass panel" aria-labelledby="upload-judul">
        <h2 id="upload-judul">Foto struk atau invoice</h2>
        <p className="sub">
          Format JPG, PNG, atau WebP, maksimal 5MB. Anda juga bisa menempel
          gambar dari clipboard (Ctrl+V) saat area ini fokus.
        </p>

        <div
          className={`dropzone${dragging ? " is-dragging" : ""}`}
          role="button"
          tabIndex={0}
          aria-label="Pilih atau jatuhkan foto struk"
          onClick={() => inputRef.current?.click()}
          onKeyDown={(e) => {
            if (e.key === "Enter" || e.key === " ") {
              e.preventDefault();
              inputRef.current?.click();
            }
          }}
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={(e) => {
            e.preventDefault();
            setDragging(false);
            handleFile(e.dataTransfer.files?.[0]);
          }}
          onPaste={(e) => {
            const file = e.clipboardData?.files?.[0];
            if (file) handleFile(file);
          }}
        >
          {preview ? (
            // Preview lokal dari file user; bukan aset yang perlu dioptimasi Next Image.
            // eslint-disable-next-line @next/next/no-img-element
            <img className="preview" src={preview} alt={`Pratinjau foto struk ${fileName}`} />
          ) : (
            <svg width="44" height="44" viewBox="0 0 24 24" fill="none" aria-hidden="true">
              <path d="M12 16V5m0 0 4 4m-4-4L8 9" stroke="#0f766e" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
              <path d="M4 16v3a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3" stroke="#0f766e" strokeWidth="1.8" strokeLinecap="round" />
            </svg>
          )}
          <p className="dz-title">
            {status === "extracting"
              ? "Membaca struk…"
              : fileName || "Jatuhkan foto struk di sini, atau klik untuk memilih"}
          </p>
          <p>Struk warung, toko bahan, SPBU, invoice supplier — semua bisa.</p>
        </div>

        <input
          ref={inputRef}
          type="file"
          accept="image/jpeg,image/png,image/webp"
          hidden
          aria-label="Pilih foto struk"
          onChange={(e) => handleFile(e.target.files?.[0])}
        />

        {error && (
          <p className="error-box" role="alert" style={{ marginTop: 16 }}>
            {error}
          </p>
        )}
      </section>

      {form && status !== "extracting" && (
        <form className="glass panel" style={{ marginTop: 20 }} onSubmit={handleSave} aria-labelledby="edit-judul">
          <h2 id="edit-judul">Periksa hasil ekstraksi</h2>
          <p className="sub">
            Koreksi angka yang salah baca sebelum disimpan.{" "}
            <span className={`badge${mode === "ai" ? " is-ai" : ""}`}>
              <span className="dot" aria-hidden="true" />
              {mode === "ai"
                ? "Hasil ekstraksi AI (Gemini)"
                : mode === "demo"
                  ? "Mode demo — hasil contoh, belum bisa disimpan"
                  : "Mode contoh — isi GEMINI_API_KEY untuk ekstraksi AI asli"}
            </span>
          </p>

          {warnings.length > 0 && (
            <div className="warn-box" role="alert" style={{ marginBottom: 18 }}>
              <strong>Perlu diperiksa:</strong>
              <ul>
                {warnings.map((warning) => (
                  <li key={warning}>{warning}</li>
                ))}
              </ul>
            </div>
          )}

          <div className="form-grid">
            <label className="field">
              <span>Nama merchant</span>
              <input
                type="text"
                required
                value={form.merchant}
                onChange={(e) => updateField("merchant", e.target.value)}
              />
            </label>
            <label className="field">
              <span>Tanggal transaksi</span>
              <input
                type="date"
                required
                value={form.date}
                onChange={(e) => updateField("date", e.target.value)}
              />
            </label>
            <label className="field">
              <span>Kategori pengeluaran</span>
              <select value={form.category} onChange={(e) => updateField("category", e.target.value)}>
                {CATEGORIES.map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              <span>Metode pembayaran</span>
              <input
                type="text"
                value={form.paymentMethod}
                onChange={(e) => updateField("paymentMethod", e.target.value)}
              />
            </label>
          </div>

          <table className="items-table">
            <thead>
              <tr>
                <th scope="col">Item</th>
                <th scope="col" style={{ width: 80 }}>Qty</th>
                <th scope="col" style={{ width: 150 }}>Harga satuan (Rp)</th>
                <th scope="col" style={{ width: 130 }}>Subtotal</th>
                <th scope="col" style={{ width: 48 }}>
                  <span className="sr-only">Hapus</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {form.items.map((item, index) => (
                <tr key={index}>
                  <td>
                    <input
                      type="text"
                      required
                      aria-label={`Nama item ${index + 1}`}
                      value={item.name}
                      onChange={(e) => updateItem(index, "name", e.target.value)}
                    />
                  </td>
                  <td>
                    <input
                      type="number"
                      min="1"
                      step="1"
                      required
                      aria-label={`Qty item ${index + 1}`}
                      value={item.qty}
                      onChange={(e) => updateItem(index, "qty", e.target.value)}
                    />
                  </td>
                  <td>
                    <input
                      type="number"
                      min="0"
                      step="1"
                      required
                      aria-label={`Harga satuan item ${index + 1}`}
                      value={item.unitPrice}
                      onChange={(e) => updateItem(index, "unitPrice", e.target.value)}
                    />
                  </td>
                  <td className="subtotal-cell">
                    {formatRupiah((Number(item.qty) || 0) * (Number(item.unitPrice) || 0))}
                  </td>
                  <td>
                    <button
                      type="button"
                      className="icon-btn"
                      aria-label={`Hapus item ${index + 1}`}
                      disabled={form.items.length === 1}
                      onClick={() =>
                        setForm((prev) => ({
                          ...prev,
                          items: prev.items.filter((_, i) => i !== index),
                        }))
                      }
                    >
                      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true">
                        <path d="M5 5l14 14M19 5L5 19" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
                      </svg>
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>

          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => setForm((prev) => ({ ...prev, items: [...prev.items, emptyItem()] }))}
          >
            Tambah item
          </button>

          <div className="form-grid" style={{ marginTop: 20 }}>
            <label className="field">
              <span>Pajak (Rp)</span>
              <input type="number" min="0" step="1" value={form.tax} onChange={(e) => updateField("tax", e.target.value)} />
            </label>
            <label className="field">
              <span>Diskon (Rp)</span>
              <input type="number" min="0" step="1" value={form.discount} onChange={(e) => updateField("discount", e.target.value)} />
            </label>
            <label className="field">
              <span>Total dibayar (Rp)</span>
              <input
                type="number"
                min="1"
                step="1"
                required
                aria-invalid={totalMismatch || undefined}
                value={form.total}
                onChange={(e) => updateField("total", e.target.value)}
              />
            </label>
            <p className="field" aria-live="polite">
              <span>Hitungan item + pajak − diskon</span>
              <strong>{formatRupiah(expectedTotal)}</strong>
              {totalMismatch && (
                <span style={{ display: "block", color: "#b45309", fontWeight: 600, marginTop: 4 }}>
                  Belum sama dengan total struk — periksa itemnya.
                </span>
              )}
            </p>
          </div>

          <button type="submit" className="btn btn-primary" disabled={status === "saving"}>
            {status === "saving" ? "Menyimpan…" : "Simpan transaksi"}
          </button>
        </form>
      )}
    </>
  );
}
