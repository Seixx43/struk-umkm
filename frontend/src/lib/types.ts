/**
 * Model data StrukKu (multi-tenant). Bentuknya mengikuti respons API
 * backend; peran dan status selalu berasal dari server.
 */

export type Role = "owner" | "admin" | "staff";

export type TxStatus = "pending" | "approved" | "rejected";

export type Category =
  | "bahan-baku"
  | "kemasan"
  | "transport"
  | "listrik-air"
  | "sewa"
  | "gaji"
  | "pemasaran"
  | "peralatan"
  | "operasional"
  | "lainnya";

export interface User {
  id: string;
  name: string;
  email: string;
}

/** Keanggotaan pengguna pada satu workspace, termasuk perannya di sana. */
export interface WorkspaceMembership {
  id: string;
  name: string;
  role: Role;
}

export interface Member {
  userId: string;
  name: string;
  email: string;
  role: Role;
}

/** Undangan bergabung yang masih menunggu diterima. */
export interface Invite {
  id: string;
  email: string;
  role: Role;
  /** ISO timestamp kedaluwarsa undangan. */
  expiresAt: string;
  createdAt?: string;
  status?: string;
}

export interface Item {
  name: string;
  qty: number;
  /** Harga satuan dalam integer rupiah. */
  unitPrice: number;
}

/** Hasil ekstraksi struk (semua nominal integer rupiah). */
export interface Extraction {
  merchant: string;
  /** YYYY-MM-DD */
  date: string;
  items: Item[];
  subtotal: number;
  tax: number;
  discount: number;
  total: number;
  paymentMethod: string;
  category: Category;
}

export interface Transaction extends Extraction {
  id: string;
  source: string;
  status: TxStatus;
  workspaceId?: string;
  createdAt: string;
  /** Ada foto struk tersimpan yang bisa diambil lewat endpoint receipt. */
  hasReceipt?: boolean;
  receiptContentType?: string;
  receiptSize?: number;
  /** Hanya pada data contoh mode demo. */
  demo?: boolean;
}

export interface Budget {
  id: string;
  category: Category;
  /** YYYY-MM */
  period: string;
  limitAmount: number;
}

export interface BudgetSummaryRow {
  category: Category;
  period: string;
  limitAmount: number;
  approvedSpend: number;
  pendingSpend: number;
  percentUsed: number;
}

export interface BudgetSummary {
  period: string;
  rows: BudgetSummaryRow[];
  demo?: boolean;
}

export interface AuditLog {
  id: string;
  action: string;
  detail?: string;
  actorName?: string;
  createdAt: string;
}

/** Status job ekstraksi yang sudah dinormalisasi di klien API. */
export type JobStatus = "queued" | "processing" | "done" | "failed";

/** Hasil akhir ekstraksi dari job yang selesai (atau mode demo). */
export interface ExtractResult {
  mode: string;
  extraction: Extraction;
  warnings: string[];
  demo?: boolean;
}

export interface ExtractionJob {
  id: string;
  status: JobStatus;
  /** Terisi saat status "done". */
  result?: ExtractResult;
  /** Pesan kegagalan saat status "failed". */
  error?: string;
}

export interface StatsCategoryRow {
  category: Category;
  total: number;
  count: number;
}

export interface Stats {
  month: string;
  total: number;
  count: number;
  pendingCount: number;
  byCategory: StatsCategoryRow[];
  demo?: boolean;
}

export interface Health {
  status: string;
  mode: string;
  demo?: boolean;
}

export interface AuthResult {
  user: User;
  workspaces: WorkspaceMembership[];
}

export interface RegisterPayload {
  name: string;
  email: string;
  password: string;
  workspaceName?: string;
}

export interface TransactionFilters {
  month?: string;
  category?: string;
  q?: string;
  status?: string;
}

export interface CreateTransactionPayload extends Extraction {
  source: string;
  /** Job ekstraksi asal transaksi ini, bila disimpan dari hasil antrean. */
  extractionJobId?: string;
}
