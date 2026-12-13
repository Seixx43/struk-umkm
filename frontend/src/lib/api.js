/**
 * Klien API StrukKu. Data berasal dari backend Go; frontend tidak
 * menyimpan data sendiri. Bila backend tidak terjangkau sama sekali
 * (mis. frontend dijalankan tanpa Docker), baca/ekstraksi jatuh ke
 * mode demo berlabel jelas (lihat lib/demo.js), sedangkan simpan dan
 * hapus tetap gagal dengan pesan yang jujur.
 *
 * @typedef {Object} ReceiptItem
 * @property {string} name
 * @property {number} qty
 * @property {number} unitPrice - integer rupiah
 *
 * @typedef {Object} Extraction
 * @property {string} merchant
 * @property {string} date - YYYY-MM-DD
 * @property {ReceiptItem[]} items
 * @property {number} subtotal
 * @property {number} tax
 * @property {number} discount
 * @property {number} total
 * @property {string} paymentMethod
 * @property {string} category
 *
 * @typedef {Extraction & {id: string, source: string, createdAt: string}} Transaction
 */

import {
  DEMO_WRITE_ERROR,
  demoExtract,
  demoGetTransaction,
  demoHealth,
  demoListTransactions,
  demoStats,
} from "./demo";

const PUBLIC_API_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

/** Di server (docker compose) backend dijangkau lewat nama service. */
function serverApiUrl() {
  return process.env.API_URL_INTERNAL || PUBLIC_API_URL;
}

export function clientApiUrl() {
  return PUBLIC_API_URL;
}

async function request(path, options = {}, demoFallback = null) {
  const base = typeof window === "undefined" ? serverApiUrl() : PUBLIC_API_URL;
  let response;
  try {
    response = await fetch(`${base}${path}`, { cache: "no-store", ...options });
  } catch {
    // Backend tidak terjangkau (bukan error HTTP): mode demo bila ada.
    if (demoFallback) return demoFallback();
    throw new Error(DEMO_WRITE_ERROR);
  }
  if (!response.ok) {
    let message = `Permintaan gagal (status ${response.status}).`;
    try {
      const body = await response.json();
      if (body.error) message = body.error;
    } catch {
      // abaikan, pakai pesan default
    }
    throw new Error(message);
  }
  if (response.status === 204) return null;
  return response.json();
}

/** @returns {Promise<{transactions: Transaction[]}>} */
export function listTransactions(params = {}) {
  const query = new URLSearchParams(
    Object.entries(params).filter(([, value]) => value),
  ).toString();
  return request(`/api/transactions${query ? `?${query}` : ""}`, {}, () => demoListTransactions(params));
}

/** @returns {Promise<Transaction>} */
export function getTransaction(id) {
  return request(`/api/transactions/${id}`, {}, () => demoGetTransaction(id));
}

export function createTransaction(extraction, source) {
  return request("/api/transactions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ...extraction, source }),
  });
}

export function deleteTransaction(id) {
  return request(`/api/transactions/${id}`, { method: "DELETE" });
}

/** @returns {Promise<{mode: string, extraction: Extraction, warnings: string[]}>} */
export function extractReceipt(file) {
  const form = new FormData();
  form.append("file", file);
  return request("/api/extract", { method: "POST", body: form }, demoExtract);
}

export function getStats(month) {
  return request(`/api/stats${month ? `?month=${month}` : ""}`, {}, () => demoStats(month));
}

export function getHealth() {
  return request("/api/health", {}, demoHealth);
}

export function csvExportUrl(params = {}) {
  const query = new URLSearchParams({
    ...Object.fromEntries(Object.entries(params).filter(([, value]) => value)),
    format: "csv",
  }).toString();
  return `${PUBLIC_API_URL}/api/transactions?${query}`;
}
