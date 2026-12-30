/**
 * Klien API StrukKu (multi-tenant).
 *
 * - Cookie sesi HttpOnly dikirim lewat credentials: "include".
 * - Workspace aktif dikirim sebagai header X-Workspace-ID; server
 *   selalu memvalidasi membership, header ini bukan bukti hak akses.
 * - Mode data contoh (tanpa login) hanya aktif bila pengguna memilihnya
 *   eksplisit; datanya berlabel demo dan tidak pernah tersimpan.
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
import type {
  AuditLog,
  AuthResult,
  Budget,
  BudgetSummary,
  Extraction,
  ExtractionJob,
  ExtractResult,
  Health,
  Invite,
  JobStatus,
  Member,
  RegisterPayload,
  Role,
  Stats,
  Transaction,
  TransactionFilters,
  WorkspaceMembership,
} from "./types";

const PUBLIC_API_URL = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";
export const WORKSPACE_KEY = "strukku_workspace_id";
export const SAMPLE_KEY = "strukku_sample_mode";

export function isSampleMode(): boolean {
  return typeof window !== "undefined" && window.localStorage.getItem(SAMPLE_KEY) === "1";
}

export function setSampleMode(enabled: boolean): void {
  if (typeof window === "undefined") return;
  if (enabled) window.localStorage.setItem(SAMPLE_KEY, "1");
  else window.localStorage.removeItem(SAMPLE_KEY);
}

export function storedWorkspaceId(): string {
  return typeof window === "undefined" ? "" : window.localStorage.getItem(WORKSPACE_KEY) || "";
}

export function storeWorkspaceId(id: string): void {
  if (typeof window === "undefined") return;
  if (id) window.localStorage.setItem(WORKSPACE_KEY, id);
  else window.localStorage.removeItem(WORKSPACE_KEY);
}

export class ApiError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

/** Pesan galat berbahasa Indonesia dari nilai catch yang tidak dikenal. */
export function errorMessage(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  return "Terjadi kesalahan. Silakan coba lagi.";
}

interface RequestOptions extends RequestInit {
  /** Jangan kirim header X-Workspace-ID (mis. menerima undangan). */
  skipWorkspace?: boolean;
}

async function parseErrorMessage(response: Response): Promise<string> {
  let message = `Permintaan gagal (status ${response.status}).`;
  try {
    const body = (await response.json()) as { error?: string } | null;
    if (body?.error) message = body.error;
  } catch {
    // abaikan, pakai pesan default
  }
  return message;
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { skipWorkspace, ...init } = options;
  const headers: Record<string, string> = {
    ...((init.headers as Record<string, string> | undefined) || {}),
  };
  const workspaceId = storedWorkspaceId();
  if (workspaceId && !skipWorkspace) headers["X-Workspace-ID"] = workspaceId;
  let response: Response;
  try {
    response = await fetch(`${PUBLIC_API_URL}${path}`, {
      cache: "no-store",
      credentials: "include",
      ...init,
      headers,
    });
  } catch {
    throw new ApiError(
      "Backend belum terjangkau. Periksa koneksi atau jalankan backend-nya, lalu coba lagi.",
      0,
    );
  }
  if (!response.ok) {
    throw new ApiError(await parseErrorMessage(response), response.status);
  }
  if (response.status === 204) return null as T;
  // Batas kepercayaan API: bentuk JSON dipercaya sesuai kontrak backend.
  return (await response.json()) as T;
}

function jsonOptions(method: string, body: unknown): RequestOptions {
  return {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  };
}

/** Ambil blob (CSV/PDF/foto struk) dengan cookie + header workspace. */
async function requestBlob(path: string, fallbackMessage: string): Promise<Blob> {
  const headers: Record<string, string> = {};
  const workspaceId = storedWorkspaceId();
  if (workspaceId) headers["X-Workspace-ID"] = workspaceId;
  let response: Response;
  try {
    response = await fetch(`${PUBLIC_API_URL}${path}`, {
      cache: "no-store",
      credentials: "include",
      headers,
    });
  } catch {
    throw new ApiError(
      "Backend belum terjangkau. Periksa koneksi atau jalankan backend-nya, lalu coba lagi.",
      0,
    );
  }
  if (!response.ok) {
    let message = fallbackMessage;
    try {
      const body = (await response.clone().json()) as { error?: string } | null;
      if (body?.error) message = body.error;
    } catch {
      // abaikan, pakai pesan cadangan
    }
    throw new ApiError(message, response.status);
  }
  return response.blob();
}

function saveBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.click();
  URL.revokeObjectURL(url);
}

// --- Auth & workspace ---

export function registerAccount(payload: RegisterPayload): Promise<AuthResult> {
  return request<AuthResult>("/api/auth/register", jsonOptions("POST", payload));
}

export function loginAccount(email: string, password: string): Promise<AuthResult> {
  return request<AuthResult>("/api/auth/login", jsonOptions("POST", { email, password }));
}

export function demoLogin(): Promise<AuthResult> {
  return loginAccount("demo@strukku.id", "demo12345");
}

export function logoutAccount(): Promise<null> {
  return request<null>("/api/auth/logout", { method: "POST" });
}

export function getMe(): Promise<AuthResult> {
  return request<AuthResult>("/api/auth/me");
}

export function createWorkspace(name: string): Promise<WorkspaceMembership> {
  return request<WorkspaceMembership>("/api/workspaces", jsonOptions("POST", { name }));
}

export function listMembers(): Promise<{ members: Member[] }> {
  return request<{ members: Member[] }>("/api/members");
}

export function addMember(email: string, role: Role): Promise<Member> {
  return request<Member>("/api/members", jsonOptions("POST", { email, role }));
}

export function changeMemberRole(userId: string, role: Role): Promise<Member> {
  return request<Member>(`/api/members/${userId}`, jsonOptions("PATCH", { role }));
}

export function removeMember(userId: string): Promise<null> {
  return request<null>(`/api/members/${userId}`, { method: "DELETE" });
}

export function listAuditLogs(): Promise<{ auditLogs: AuditLog[] }> {
  return request<{ auditLogs: AuditLog[] }>("/api/audit-logs");
}

// --- Undangan workspace ---

export interface CreateInviteResult {
  invite: Invite;
  /** Token mentah; hanya dikembalikan sekali saat undangan dibuat. */
  token: string;
  /** Path relatif, mis. /invite/<token>. */
  invitePath: string;
}

export function createInvite(email: string, role: Role): Promise<CreateInviteResult> {
  return request<CreateInviteResult>("/api/invites", jsonOptions("POST", { email, role }));
}

export function listInvites(): Promise<{ invites: Invite[] }> {
  return request<{ invites: Invite[] }>("/api/invites");
}

export function revokeInvite(id: string): Promise<null> {
  return request<null>(`/api/invites/${id}`, { method: "DELETE" });
}

/**
 * Terima undangan. Butuh sesi login, tetapi tanpa header workspace:
 * workspace tujuan ditentukan token, bukan workspace aktif saat ini.
 */
export function acceptInvite(token: string): Promise<{ workspace: WorkspaceMembership }> {
  return request<{ workspace: WorkspaceMembership }>("/api/invites/accept", {
    ...jsonOptions("POST", { token }),
    skipWorkspace: true,
  });
}

// --- Transaksi ---

export function listTransactions(
  params: TransactionFilters = {},
): Promise<{ transactions: Transaction[]; demo?: boolean }> {
  if (isSampleMode()) return Promise.resolve(demoListTransactions(params));
  const query = new URLSearchParams(
    Object.entries(params).filter((entry): entry is [string, string] => Boolean(entry[1])),
  ).toString();
  return request(`/api/transactions${query ? `?${query}` : ""}`);
}

export function getTransaction(id: string): Promise<Transaction> {
  if (isSampleMode()) {
    try {
      return Promise.resolve(demoGetTransaction(id));
    } catch (err) {
      return Promise.reject(err instanceof Error ? err : new Error(errorMessage(err)));
    }
  }
  return request<Transaction>(`/api/transactions/${id}`);
}

export function createTransaction(
  extraction: Extraction,
  source: string,
  extractionJobId?: string,
): Promise<Transaction> {
  if (isSampleMode()) return Promise.reject(new Error(DEMO_WRITE_ERROR));
  return request<Transaction>(
    "/api/transactions",
    jsonOptions("POST", {
      ...extraction,
      source,
      ...(extractionJobId ? { extractionJobId } : {}),
    }),
  );
}

export function deleteTransaction(id: string): Promise<null> {
  if (isSampleMode()) return Promise.reject(new Error(DEMO_WRITE_ERROR));
  return request<null>(`/api/transactions/${id}`, { method: "DELETE" });
}

export function reviewTransaction(id: string, approve: boolean): Promise<Transaction> {
  return request<Transaction>(`/api/transactions/${id}/${approve ? "approve" : "reject"}`, {
    method: "POST",
  });
}

/** Foto struk tersimpan sebagai blob; pemanggil mengelola object URL-nya. */
export function fetchReceiptBlob(id: string): Promise<Blob> {
  return requestBlob(
    `/api/transactions/${id}/receipt`,
    "Foto struk gagal dimuat. Silakan coba lagi.",
  );
}

// --- Ekstraksi (antrean job) ---

interface RawExtractionJob {
  id: string;
  status: string;
  result?: ExtractResult;
  error?: string;
}

function normalizeJobStatus(status: string): JobStatus {
  switch (status.toLowerCase()) {
    case "done":
    case "completed":
    case "succeeded":
    case "success":
      return "done";
    case "failed":
    case "error":
      return "failed";
    case "processing":
    case "running":
      return "processing";
    default:
      return "queued";
  }
}

/** Respons job bisa terbungkus { job } atau job-nya langsung. */
function unwrapJob(body: { job?: RawExtractionJob } | RawExtractionJob): ExtractionJob {
  const raw = "job" in body && body.job ? body.job : (body as RawExtractionJob);
  return {
    id: raw.id,
    status: normalizeJobStatus(raw.status || ""),
    result: raw.result,
    error: raw.error,
  };
}

/** Mulai job ekstraksi; server menjawab 202 dengan job yang mengantre. */
export async function startExtractJob(file: File): Promise<ExtractionJob> {
  const form = new FormData();
  form.append("file", file);
  const body = await request<{ job: RawExtractionJob }>("/api/extract", {
    method: "POST",
    body: form,
  });
  return unwrapJob(body);
}

export async function getExtractJob(id: string): Promise<ExtractionJob> {
  const body = await request<{ job: RawExtractionJob }>(`/api/extract/jobs/${id}`);
  return unwrapJob(body);
}

export async function retryExtractJob(id: string): Promise<ExtractionJob> {
  const body = await request<{ job: RawExtractionJob }>(`/api/extract/jobs/${id}/retry`, {
    method: "POST",
  });
  return unwrapJob(body);
}

/** Hasil contoh mode demo (tanpa antrean, selalu berlabel demo). */
export function demoExtractResult(): Promise<ExtractResult> {
  return Promise.resolve(demoExtract());
}

export function getStats(month?: string): Promise<Stats> {
  if (isSampleMode()) return Promise.resolve(demoStats(month));
  return request<Stats>(`/api/stats${month ? `?month=${month}` : ""}`);
}

export function getHealth(): Promise<Health> {
  if (isSampleMode()) return Promise.resolve(demoHealth());
  return request<Health>("/api/health");
}

/** Unduh CSV approved dengan cookie + header workspace (bukan tautan polos). */
export async function downloadCsv(params: TransactionFilters = {}): Promise<void> {
  const query = new URLSearchParams({
    ...Object.fromEntries(Object.entries(params).filter(([, value]) => value)),
    format: "csv",
  }).toString();
  const blob = await requestBlob(
    `/api/transactions?${query}`,
    "Ekspor CSV gagal. Silakan masuk lagi lalu coba kembali.",
  );
  saveBlob(blob, "transaksi-strukku.csv");
}

/** Unduh laporan PDF bulanan (month = YYYY-MM). */
export async function downloadMonthlyPdf(month: string): Promise<void> {
  const blob = await requestBlob(
    `/api/reports/monthly?month=${encodeURIComponent(month)}`,
    "Unduh laporan PDF gagal. Silakan masuk lagi lalu coba kembali.",
  );
  saveBlob(blob, `laporan-strukku-${month}.pdf`);
}

// --- Budget ---

export interface BudgetPayload {
  category: string;
  period: string;
  limitAmount: number;
}

export function listBudgets(period?: string): Promise<{ budgets: Budget[] }> {
  return request<{ budgets: Budget[] }>(`/api/budgets${period ? `?period=${period}` : ""}`);
}

export function createBudget(payload: BudgetPayload): Promise<Budget> {
  return request<Budget>("/api/budgets", jsonOptions("POST", payload));
}

export function updateBudget(id: string, payload: BudgetPayload): Promise<Budget> {
  return request<Budget>(`/api/budgets/${id}`, jsonOptions("PUT", payload));
}

export function deleteBudget(id: string): Promise<null> {
  return request<null>(`/api/budgets/${id}`, { method: "DELETE" });
}

export function getBudgetSummary(period?: string): Promise<BudgetSummary> {
  if (isSampleMode()) return Promise.resolve(demoBudgetSummary(period));
  return request<BudgetSummary>(`/api/budgets/summary${period ? `?period=${period}` : ""}`);
}
