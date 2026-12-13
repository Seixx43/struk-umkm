export const CATEGORIES = [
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

export function categoryLabel(category) {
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
export function formatRupiah(value) {
  return rupiah.format(value || 0);
}

const MONTHS = [
  "Januari", "Februari", "Maret", "April", "Mei", "Juni",
  "Juli", "Agustus", "September", "Oktober", "November", "Desember",
];

/** "2026-12-13" -> "13 Desember 2026" */
export function formatDateId(value) {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value || "");
  if (!match) return value;
  return `${Number(match[3])} ${MONTHS[Number(match[2]) - 1]} ${match[1]}`;
}

/** "2026-12" -> "Desember 2026" */
export function formatMonthId(month) {
  const match = /^(\d{4})-(\d{2})$/.exec(month || "");
  if (!match) return month;
  return `${MONTHS[Number(match[2]) - 1]} ${match[1]}`;
}

export function currentMonth() {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}
