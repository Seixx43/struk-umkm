"use client";

/**
 * Alur upload -> antrean ekstraksi -> edit -> simpan.
 * Pola dropzone: drag & drop, preview, validasi tipe/ukuran, paste.
 * Ekstraksi berjalan sebagai job di server: klien mem-poll statusnya
 * sampai selesai/gagal. Mode data contoh tidak memakai antrean.
 */
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import {
  createTransaction,
  demoExtractResult,
  errorMessage,
  getExtractJob,
  isSampleMode,
  retryExtractJob,
  startExtractJob,
} from "@/lib/api";
import { CATEGORIES, formatRupiah } from "@/lib/format";
import type { Category, ExtractResult } from "@/lib/types";

const MAX_BYTES = 5 * 1024 * 1024;
const ALLOWED = ["image/jpeg", "image/png", "image/webp"];
const POLL_INTERVAL_MS = 1000;
const MAX_POLLS = 60;

type FlowStatus = "idle" | "extracting" | "editing" | "saving";
type JobPhase = "queued" | "processing";

interface FormItem {
  name: string;
  qty: number | string;
  unitPrice: number | string;
}

interface ExtractionForm {
  merchant: string;
  date: string;
  items: FormItem[];
  tax: number | string;
  discount: number | string;
  total: number | string;
  paymentMethod: string;
  category: Category;
}

function emptyItem(): FormItem {
  return { name: "", qty: 1, unitPrice: 0 };
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export default function UploadFlow() {
  const router = useRouter();
  const inputRef = useRef<HTMLInputElement>(null);
  const previewRef = useRef<string | null>(null);
  // Generasi polling: naik saat file baru dipilih / komponen dilepas,
  // supaya poll lama tidak menimpa state yang lebih baru.
  const pollGeneration = useRef(0);
  const [dragging, setDragging] = useState(false);
  const [preview, setPreview] = useState<string | null>(null);
  const [fileName, setFileName] = useState("");
  const [status, setStatus] = useState<FlowStatus>("idle");
  const [jobPhase, setJobPhase] = useState<JobPhase | null>(null);
  const [failedJob, setFailedJob] = useState<{ id: string; error: string } | null>(null);
  const [extractionJobId, setExtractionJobId] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [mode, setMode] = useState<string | null>(null);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [form, setForm] = useState<ExtractionForm | null>(null);

  useEffect(
    () => () => {
      pollGeneration.current += 1;
      if (previewRef.current) URL.revokeObjectURL(previewRef.current);
    },
    [],
  );

  function applyResult(result: ExtractResult, jobId: string | null) {
    setMode(result.mode);
    setWarnings(result.warnings || []);
    setExtractionJobId(jobId);
    setFailedJob(null);
    setJobPhase(null);
    setForm({
      ...result.extraction,
      items: result.extraction.items.length ? result.extraction.items : [emptyItem()],
    });
    setStatus("editing");
  }

  async function pollJob(jobId: string, generation: number): Promise<void> {
    for (let attempt = 0; attempt < MAX_POLLS; attempt += 1) {
      if (pollGeneration.current !== generation) return;
      try {
        const job = await getExtractJob(jobId);
        if (pollGeneration.current !== generation) return;
        if (job.status === "done" && job.result) {
          applyResult(job.result, job.id);
          return;
        }
        if (job.status === "failed") {
          setJobPhase(null);
          setStatus("idle");
          setFailedJob({
            id: job.id,
            error: job.error || "Ekstraksi struk gagal. Silakan coba lagi.",
          });
          return;
        }
        setJobPhase(job.status === "processing" ? "processing" : "queued");
      } catch {
        // Gangguan sesaat saat polling tidak langsung menggagalkan job;
        // batas percobaan di bawah yang menentukan timeout-nya.
        if (pollGeneration.current !== generation) return;
      }
      await sleep(POLL_INTERVAL_MS);
    }
    if (pollGeneration.current !== generation) return;
    setJobPhase(null);
    setStatus("idle");
    setFailedJob({
      id: jobId,
      error:
        "Proses ekstraksi memakan waktu terlalu lama. Periksa koneksi Anda, lalu coba lagi.",
    });
  }

  async function handleFile(file: File | undefined) {
    if (!file || status === "extracting" || status === "saving") return;
    setError("");
    if (!ALLOWED.includes(file.type)) {
      setError("Tipe file tidak didukung. Gunakan foto JPG, PNG, atau WebP.");
      return;
    }
    if (file.size > MAX_BYTES) {
      setError("Ukuran file melebihi batas 5MB. Perkecil foto lalu coba lagi.");
      return;
    }
    pollGeneration.current += 1;
    const generation = pollGeneration.current;
    setFileName(file.name);
    if (previewRef.current) URL.revokeObjectURL(previewRef.current);
    const objectUrl = URL.createObjectURL(file);
    previewRef.current = objectUrl;
    setPreview(objectUrl);
    setFailedJob(null);
    setStatus("extracting");
    try {
      if (isSampleMode()) {
        // Mode data contoh: hasil contoh berlabel, tanpa antrean job.
        const result = await demoExtractResult();
        if (pollGeneration.current === generation) applyResult(result, null);
        return;
      }
      setJobPhase("queued");
      const job = await startExtractJob(file);
      if (pollGeneration.current !== generation) return;
      if (job.status === "done" && job.result) {
        applyResult(job.result, job.id);
        return;
      }
      if (job.status === "failed") {
        setJobPhase(null);
        setStatus("idle");
        setFailedJob({
          id: job.id,
          error: job.error || "Ekstraksi struk gagal. Silakan coba lagi.",
        });
        return;
      }
      setJobPhase(job.status === "processing" ? "processing" : "queued");
      await pollJob(job.id, generation);
    } catch (err) {
      if (pollGeneration.current !== generation) return;
      setJobPhase(null);
      setStatus("idle");
      setError(errorMessage(err));
    }
  }

  async function handleRetry() {
    if (!failedJob || status === "extracting") return;
    pollGeneration.current += 1;
    const generation = pollGeneration.current;
    setError("");
    setStatus("extracting");
    setJobPhase("queued");
    try {
      const job = await retryExtractJob(failedJob.id);
      if (pollGeneration.current !== generation) return;
      setFailedJob(null);
      if (job.status === "done" && job.result) {
        applyResult(job.result, job.id);
        return;
      }
      if (job.status === "failed") {
        setJobPhase(null);
        setStatus("idle");
        setFailedJob({
          id: job.id,
          error: job.error || "Ekstraksi struk gagal. Silakan coba lagi.",
        });
        return;
      }
      setJobPhase(job.status === "processing" ? "processing" : "queued");
      await pollJob(job.id, generation);
    } catch (err) {
      if (pollGeneration.current !== generation) return;
      setJobPhase(null);
      setStatus("idle");
      setError(errorMessage(err));
    }
  }

  function updateField<K extends keyof ExtractionForm>(field: K, value: ExtractionForm[K]) {
    setForm((prev) => (prev ? { ...prev, [field]: value } : prev));
  }

  function updateItem<K extends keyof FormItem>(index: number, field: K, value: FormItem[K]) {
    setForm((prev) =>
      prev
        ? {
            ...prev,
            items: prev.items.map((item, i) => (i === index ? { ...item, [field]: value } : item)),
          }
        : prev,
    );
  }

  const itemsTotal = form
    ? form.items.reduce((sum, item) => sum + (Number(item.qty) || 0) * (Number(item.unitPrice) || 0), 0)
    : 0;
  const expectedTotal = form ? itemsTotal + Number(form.tax || 0) - Number(form.discount || 0) : 0;
  const totalMismatch = Boolean(
    form && Math.abs(expectedTotal - Number(form.total || 0)) > Math.max(100, Number(form.total || 0) / 100),
  );

  async function handleSave(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!form) return;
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
      const saved = await createTransaction(
        payload,
        mode === "ai" ? "ai" : "contoh",
        extractionJobId ?? undefined,
      );
      router.push(`/transactions/${saved.id}`);
      router.refresh();
    } catch (err) {
      setStatus("editing");
      setError(errorMessage(err));
    }
  }

  const progressText =
    status === "extracting"
      ? jobPhase === "processing"
        ? "Memproses struk…"
        : "Mengantre…"
      : null;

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
            void handleFile(e.dataTransfer.files?.[0]);
          }}
          onPaste={(e) => {
            const file = e.clipboardData?.files?.[0];
            if (file) void handleFile(file);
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
            {progressText || fileName || "Jatuhkan foto struk di sini, atau klik untuk memilih"}
          </p>
          <p>Struk warung, toko bahan, SPBU, invoice supplier — semua bisa.</p>
        </div>

        <input
          ref={inputRef}
          type="file"
          accept="image/jpeg,image/png,image/webp"
          hidden
          aria-label="Pilih foto struk"
          onChange={(e) => void handleFile(e.target.files?.[0])}
        />

        {status === "extracting" && (
          <p className="warn-box" role="status" aria-live="polite" style={{ marginTop: 16 }}>
            {jobPhase === "processing"
              ? "Memproses struk… membaca merchant, item, dan totalnya."
              : "Mengantre… foto struk Anda menunggu giliran diproses."}
          </p>
        )}

        {failedJob && status !== "extracting" && (
          <div className="error-box" role="alert" style={{ marginTop: 16 }}>
            <p style={{ margin: "0 0 12px" }}>{failedJob.error}</p>
            <button type="button" className="btn btn-primary btn-small" onClick={() => void handleRetry()}>
              Coba lagi
            </button>
          </div>
        )}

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
                ? "Hasil ekstraksi AI"
                : mode === "demo"
                  ? "Mode data contoh — hasil contoh, belum bisa disimpan"
                  : "Mode ekstraksi contoh berlabel"}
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
              <select
                value={form.category}
                onChange={(e) => updateField("category", e.target.value as Category)}
              >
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
                        setForm((prev) =>
                          prev
                            ? { ...prev, items: prev.items.filter((_, i) => i !== index) }
                            : prev,
                        )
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
            onClick={() =>
              setForm((prev) => (prev ? { ...prev, items: [...prev.items, emptyItem()] } : prev))
            }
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
