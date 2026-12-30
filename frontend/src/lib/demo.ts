/**
 * Mode data contoh frontend: hanya aktif bila pengguna memilihnya
 * eksplisit dari halaman masuk (tanpa login). Datanya contoh, selalu
 * dilabeli demo di UI, dan tidak ada yang tersimpan — simpan/hapus
 * tetap membutuhkan akun dan backend.
 */

import type {
  BudgetSummary,
  BudgetSummaryRow,
  Category,
  ExtractResult,
  Extraction,
  Health,
  Stats,
  Transaction,
  TransactionFilters,
} from "./types";

function seedDate(monthOffset: number, day: number): string {
  const now = new Date();
  const date = new Date(now.getFullYear(), now.getMonth() + monthOffset, Math.min(day, 28));
  const effective = date > now ? now : date;
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${effective.getFullYear()}-${pad(effective.getMonth() + 1)}-${pad(effective.getDate())}`;
}

const SEED: Extraction[] = [
  {
    merchant: "Toko Bahan Kue Sinar Jaya", date: seedDate(0, 2),
    items: [
      { name: "Tepung terigu protein sedang 1kg", qty: 10, unitPrice: 12500 },
      { name: "Gula pasir 1kg", qty: 5, unitPrice: 17500 },
      { name: "Mentega 200g", qty: 8, unitPrice: 22000 },
      { name: "Telur ayam 1 tray", qty: 2, unitPrice: 58000 },
    ],
    subtotal: 504500, tax: 0, discount: 4500, total: 500000,
    paymentMethod: "Transfer bank", category: "bahan-baku",
  },
  {
    merchant: "Pasar Induk Kramat Jati", date: seedDate(0, 4),
    items: [
      { name: "Cabai rawit merah 1kg", qty: 3, unitPrice: 45000 },
      { name: "Bawang merah 1kg", qty: 5, unitPrice: 38000 },
      { name: "Minyak goreng 2L", qty: 4, unitPrice: 42000 },
    ],
    subtotal: 493000, tax: 0, discount: 0, total: 493000,
    paymentMethod: "Tunai", category: "bahan-baku",
  },
  {
    merchant: "SPBU Pertamina 34.171.02", date: seedDate(0, 5),
    items: [{ name: "Pertalite", qty: 15, unitPrice: 10000 }],
    subtotal: 150000, tax: 0, discount: 0, total: 150000,
    paymentMethod: "Tunai", category: "transport",
  },
  {
    merchant: "PLN Token Listrik", date: seedDate(0, 6),
    items: [{ name: "Token listrik prabayar", qty: 1, unitPrice: 200000 }],
    subtotal: 200000, tax: 0, discount: 0, total: 200000,
    paymentMethod: "E-wallet", category: "listrik-air",
  },
  {
    merchant: "Toko Plastik & Kemasan Berkah", date: seedDate(0, 8),
    items: [
      { name: "Box makanan 750ml (isi 50)", qty: 4, unitPrice: 42000 },
      { name: "Kantong plastik HD 25x40 (1 pak)", qty: 3, unitPrice: 28000 },
      { name: "Label stiker logo (1 roll)", qty: 1, unitPrice: 65000 },
    ],
    subtotal: 317000, tax: 0, discount: 7000, total: 310000,
    paymentMethod: "QRIS", category: "kemasan",
  },
  {
    merchant: "J&T Express", date: seedDate(0, 9),
    items: [{ name: "Ongkir paket reguler", qty: 12, unitPrice: 9000 }],
    subtotal: 108000, tax: 0, discount: 0, total: 108000,
    paymentMethod: "E-wallet", category: "transport",
  },
  {
    merchant: "Meta Ads", date: seedDate(0, 10),
    items: [{ name: "Iklan Instagram 7 hari", qty: 1, unitPrice: 150000 }],
    subtotal: 150000, tax: 16500, discount: 0, total: 166500,
    paymentMethod: "Kartu debit", category: "pemasaran",
  },
  {
    merchant: "Toko Bahan Kue Sinar Jaya", date: seedDate(-1, 12),
    items: [
      { name: "Cokelat bubuk 500g", qty: 6, unitPrice: 68000 },
      { name: "Susu UHT 1L", qty: 12, unitPrice: 19500 },
    ],
    subtotal: 642000, tax: 0, discount: 0, total: 642000,
    paymentMethod: "Transfer bank", category: "bahan-baku",
  },
  {
    merchant: "Sewa Kios Pasar Modern", date: seedDate(-1, 1),
    items: [{ name: "Sewa kios bulanan", qty: 1, unitPrice: 1500000 }],
    subtotal: 1500000, tax: 0, discount: 0, total: 1500000,
    paymentMethod: "Transfer bank", category: "sewa",
  },
  {
    merchant: "Toko Peralatan Dapur Makmur", date: seedDate(-1, 15),
    items: [
      { name: "Loyang aluminium 20cm", qty: 6, unitPrice: 35000 },
      { name: "Spatula silikon", qty: 4, unitPrice: 25000 },
    ],
    subtotal: 310000, tax: 0, discount: 10000, total: 300000,
    paymentMethod: "QRIS", category: "peralatan",
  },
];

const TRANSACTIONS: Transaction[] = SEED.map((tx, index) => ({
  ...tx,
  id: `demo-${index + 1}`,
  source: "contoh",
  status: index === 1 || index === 4 ? ("pending" as const) : ("approved" as const),
  createdAt: `${tx.date}T00:00:00.000Z`,
  demo: true,
})).sort((a, b) => b.date.localeCompare(a.date));

export const DEMO_WRITE_ERROR =
  "Mode demo — backend belum terhubung, jadi perubahan belum bisa disimpan. " +
  "Jalankan backend-nya (docker compose up --build) lalu coba lagi.";

export function demoHealth(): Health {
  return { status: "demo", mode: "demo", demo: true };
}

export function demoListTransactions(
  params: TransactionFilters = {},
): { transactions: Transaction[]; demo: boolean } {
  const { month = "", category = "", q = "", status = "" } = params;
  const transactions = TRANSACTIONS.filter(
    (tx) =>
      (!month || tx.date.startsWith(month)) &&
      (!category || tx.category === category) &&
      (!status || tx.status === status) &&
      (!q || tx.merchant.toLowerCase().includes(q.toLowerCase())),
  );
  return { transactions, demo: true };
}

export function demoGetTransaction(id: string): Transaction {
  const tx = TRANSACTIONS.find((item) => item.id === id);
  if (!tx) throw new Error("Transaksi tidak ditemukan.");
  return tx;
}

export function demoStats(month?: string): Stats {
  const effectiveMonth =
    month || `${new Date().getFullYear()}-${String(new Date().getMonth() + 1).padStart(2, "0")}`;
  const monthTxs = TRANSACTIONS.filter((tx) => tx.date.startsWith(effectiveMonth));
  const txs = monthTxs.filter((tx) => tx.status === "approved");
  const byCategory = new Map<Category, { category: Category; total: number; count: number }>();
  for (const tx of txs) {
    const entry = byCategory.get(tx.category) || { category: tx.category, total: 0, count: 0 };
    entry.total += tx.total;
    entry.count += 1;
    byCategory.set(tx.category, entry);
  }
  return {
    month: effectiveMonth,
    total: txs.reduce((sum, tx) => sum + tx.total, 0),
    count: txs.length,
    pendingCount: monthTxs.filter((tx) => tx.status === "pending").length,
    byCategory: [...byCategory.values()].sort((a, b) => b.total - a.total),
    demo: true,
  };
}

export function demoExtract(): ExtractResult {
  return {
    mode: "demo",
    demo: true,
    extraction: {
      merchant: "Toko Bahan Kue Sinar Jaya",
      date: seedDate(0, new Date().getDate()),
      items: [
        { name: "Tepung terigu protein sedang 1kg", qty: 10, unitPrice: 12500 },
        { name: "Gula pasir 1kg", qty: 5, unitPrice: 17500 },
        { name: "Mentega 200g", qty: 8, unitPrice: 22000 },
      ],
      subtotal: 388500,
      tax: 0,
      discount: 0,
      total: 388500,
      paymentMethod: "Tunai",
      category: "bahan-baku",
    },
    warnings: [
      "Mode demo: backend belum terhubung, jadi ini hasil contoh dan belum bisa disimpan.",
    ],
  };
}

export function demoBudgetSummary(period?: string): BudgetSummary {
  const effectivePeriod =
    period || `${new Date().getFullYear()}-${String(new Date().getMonth() + 1).padStart(2, "0")}`;
  const rows = new Map<Category, BudgetSummaryRow>();
  const ensure = (category: Category): BudgetSummaryRow => {
    let row = rows.get(category);
    if (!row) {
      row = {
        category, period: effectivePeriod, limitAmount: 0,
        approvedSpend: 0, pendingSpend: 0, percentUsed: 0,
      };
      rows.set(category, row);
    }
    return row;
  };
  ensure("bahan-baku").limitAmount = 1500000;
  for (const tx of TRANSACTIONS.filter((item) => item.date.startsWith(effectivePeriod))) {
    if (tx.status === "approved") ensure(tx.category).approvedSpend += tx.total;
    if (tx.status === "pending") ensure(tx.category).pendingSpend += tx.total;
  }
  for (const row of rows.values()) {
    row.percentUsed = row.limitAmount > 0 ? (row.approvedSpend / row.limitAmount) * 100 : 0;
  }
  return { period: effectivePeriod, rows: [...rows.values()], demo: true };
}
