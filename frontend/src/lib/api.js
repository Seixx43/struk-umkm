/**
 * Klien API StrukKu (multi-tenant).
 *
 * - Cookie sesi HttpOnly dikirim lewat credentials: "include".
 * - Workspace aktif dikirim sebagai header X-Workspace-ID; server
 *   selalu memvalidasi membership, header ini bukan bukti hak akses.
 * - Mode data contoh (tanpa login) hanya aktif bila pengguna memilihnya
 *   eksplisit; datanya berlabel demo dan tidak pernah tersimpan.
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
 * @typedef {Extraction & {id: string, source: string, status: string,
 *   workspaceId: string, createdAt: string}} Transaction
 */

import {
  DEMO_WRITE_ERROR,
  demoBudgetSummary,
  demoExtract,
  demoGetTransaction,
  demoHealth,
  demoListTransactions,
  demoStats,
} from "./demo";

const PUBLIC_API_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";
export const WORKSPACE_KEY = "strukku_workspace_id";
export const SAMPLE_KEY = "strukku_sample_mode";

export function isSampleMode() {
  return typeof window !== "undefined" && window.localStorage.getItem(SAMPLE_KEY) === "1";
}

export function setSampleMode(enabled) {
  if (typeof window === "undefined") return;
  if (enabled) window.localStorage.setItem(SAMPLE_KEY, "1");
  else window.localStorage.removeItem(SAMPLE_KEY);
}

export function storedWorkspaceId() {
  return typeof window === "undefined" ? "" : window.localStorage.getItem(WORKSPACE_KEY) || "";
}

export function storeWorkspaceId(id) {
  if (typeof window === "undefined") return;
  if (id) window.localStorage.setItem(WORKSPACE_KEY, id);
  else window.localStorage.removeItem(WORKSPACE_KEY);
}

export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.status = status;
  }
}

async function request(path, options = {}) {
  const headers = { ...(options.headers || {}) };
  const workspaceId = storedWorkspaceId();
  if (workspaceId) headers["X-Workspace-ID"] = workspaceId;
  let response;
  try {
    response = await fetch(`${PUBLIC_API_URL}${path}`, {
      cache: "no-store",
      credentials: "include",
      ...options,
      headers,
    });
  } catch {
    throw new ApiError(
      "Backend belum terjangkau. Periksa koneksi atau jalankan backend-nya, lalu coba lagi.",
      0,
    );
  }
  if (!response.ok) {
    let message = `Permintaan gagal (status ${response.status}).`;
    try {
      const body = await response.json();
      if (body.error) message = body.error;
    } catch {
      // abaikan, pakai pesan default
    }
    throw new ApiError(message, response.status);
  }
  if (response.status === 204) return null;
  return response.json();
}

function jsonOptions(method, body) {
  return {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  };
}

// --- Auth & workspace ---

export function registerAccount(payload) {
  return request("/api/auth/register", jsonOptions("POST", payload));
}

export function loginAccount(email, password) {
  return request("/api/auth/login", jsonOptions("POST", { email, password }));
}

export function demoLogin() {
  return loginAccount("demo@strukku.id", "demo12345");
}

export function logoutAccount() {
  return request("/api/auth/logout", { method: "POST" });
}

export function getMe() {
  return request("/api/auth/me");
}

export function createWorkspace(name) {
  return request("/api/workspaces", jsonOptions("POST", { name }));
}

export function listMembers() {
  return request("/api/members");
}

export function addMember(email, role) {
  return request("/api/members", jsonOptions("POST", { email, role }));
}

export function changeMemberRole(userId, role) {
  return request(`/api/members/${userId}`, jsonOptions("PATCH", { role }));
}

export function removeMember(userId) {
  return request(`/api/members/${userId}`, { method: "DELETE" });
}

export function listAuditLogs() {
  return request("/api/audit-logs");
}

// --- Transaksi ---

/** @returns {Promise<{transactions: Transaction[]}>} */
export function listTransactions(params = {}) {
  if (isSampleMode()) return Promise.resolve(demoListTransactions(params));
  const query = new URLSearchParams(
    Object.entries(params).filter(([, value]) => value),
  ).toString();
  return request(`/api/transactions${query ? `?${query}` : ""}`);
}

/** @returns {Promise<Transaction>} */
export function getTransaction(id) {
  if (isSampleMode()) {
    try {
      return Promise.resolve(demoGetTransaction(id));
    } catch (err) {
      return Promise.reject(err);
    }
  }
  return request(`/api/transactions/${id}`);
}

export function createTransaction(extraction, source) {
  if (isSampleMode()) return Promise.reject(new Error(DEMO_WRITE_ERROR));
  return request("/api/transactions", jsonOptions("POST", { ...extraction, source }));
}

export function deleteTransaction(id) {
  if (isSampleMode()) return Promise.reject(new Error(DEMO_WRITE_ERROR));
  return request(`/api/transactions/${id}`, { method: "DELETE" });
}

export function reviewTransaction(id, approve) {
  return request(`/api/transactions/${id}/${approve ? "approve" : "reject"}`, {
    method: "POST",
  });
}

/** @returns {Promise<{mode: string, extraction: Extraction, warnings: string[]}>} */
export function extractReceipt(file) {
  if (isSampleMode()) return Promise.resolve(demoExtract());
  const form = new FormData();
  form.append("file", file);
  return request("/api/extract", { method: "POST", body: form });
}

export function getStats(month) {
  if (isSampleMode()) return Promise.resolve(demoStats(month));
  return request(`/api/stats${month ? `?month=${month}` : ""}`);
}

export function getHealth() {
  if (isSampleMode()) return Promise.resolve(demoHealth());
  return request("/api/health");
}

/** Unduh CSV approved dengan cookie + header workspace (bukan tautan polos). */
export async function downloadCsv(params = {}) {
  const query = new URLSearchParams({
    ...Object.fromEntries(Object.entries(params).filter(([, value]) => value)),
    format: "csv",
  }).toString();
  const headers = {};
  const workspaceId = storedWorkspaceId();
  if (workspaceId) headers["X-Workspace-ID"] = workspaceId;
  const response = await fetch(`${PUBLIC_API_URL}/api/transactions?${query}`, {
    credentials: "include",
    headers,
  });
  if (!response.ok) {
    throw new ApiError("Ekspor CSV gagal. Silakan masuk lagi lalu coba kembali.", response.status);
  }
  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = "transaksi-strukku.csv";
  link.click();
  URL.revokeObjectURL(url);
}

// --- Budget ---

export function listBudgets(period) {
  return request(`/api/budgets${period ? `?period=${period}` : ""}`);
}

export function createBudget(payload) {
  return request("/api/budgets", jsonOptions("POST", payload));
}

export function updateBudget(id, payload) {
  return request(`/api/budgets/${id}`, jsonOptions("PUT", payload));
}

export function deleteBudget(id) {
  return request(`/api/budgets/${id}`, { method: "DELETE" });
}

export function getBudgetSummary(period) {
  if (isSampleMode()) return Promise.resolve(demoBudgetSummary(period));
  return request(`/api/budgets/summary${period ? `?period=${period}` : ""}`);
}
