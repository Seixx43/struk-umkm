import type { Category } from "./types";

export const CATEGORIES: ReadonlyArray<readonly [Category, string]> = [
  ["bahan-baku", "Bahan Baku"],
  ["kemasan", "Kemasan"],
  ["transport", "Transport"],
  ["listrik-air", "Listrik & Air"],
  ["sewa", "Sewa"],
  ["gaji", "Gaji"],
  ["pemasaran", "Pemasaran"],
  ["peralatan", "Peralatan"],
  ["operasional", "Operasional"],
  ["lainnya", "Lainnya"],
];

export function categoryLabel(category: string): string {
  const found = CATEGORIES.find(([value]) => value === category);
  return found ? found[1] : category;
}

const rupiah = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  minimumFractionDigits: 0,
  maximumFractionDigits: 0,
});

/** 1250000 -> "Rp1.250.000" */
export function formatRupiah(value: number | null | undefined): string {
  return rupiah.format(value || 0);
}

const MONTHS = [
  "Januari", "Februari", "Maret", "April", "Mei", "Juni",
  "Juli", "Agustus", "September", "Oktober", "November", "Desember",
];

/** "2026-12-13" -> "13 Desember 2026" */
export function formatDateId(value: string | null | undefined): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value || "");
  if (!match) return value || "";
  const monthName = MONTHS[Number(match[2]) - 1];
  if (!monthName) return value || "";
  return `${Number(match[3])} ${monthName} ${match[1]}`;
}

/** "2026-12" -> "Desember 2026" */
export function formatMonthId(month: string | null | undefined): string {
  const match = /^(\d{4})-(\d{2})$/.exec(month || "");
  if (!match) return month || "";
  const monthName = MONTHS[Number(match[2]) - 1];
  if (!monthName) return month || "";
  return `${monthName} ${match[1]}`;
}

export function currentMonth(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

/** ISO timestamp -> "13 Desember 2026, 14.30" (waktu lokal pengguna). */
export function formatDateTimeId(value: string | null | undefined): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString("id-ID", {
    day: "numeric",
    month: "long",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/**
 * Tujuan redirect setelah masuk/daftar hanya boleh path internal,
 * supaya parameter `next` tidak bisa dipakai open-redirect ke situs lain.
 */
export function safeInternalPath(
  value: string | null | undefined,
  fallback = "/",
): string {
  if (
    !value ||
    !value.startsWith("/") ||
    value.startsWith("//") ||
    value.startsWith("/\\")
  ) {
    return fallback;
  }
  return value;
}
