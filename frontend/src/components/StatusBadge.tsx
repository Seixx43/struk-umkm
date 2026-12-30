import type { TxStatus } from "@/lib/types";

const LABELS: Record<TxStatus, string> = {
  pending: "Menunggu review",
  approved: "Disetujui",
  rejected: "Ditolak",
};

export default function StatusBadge({ status }: { status: TxStatus | null | undefined }) {
  if (!status) return null;
  return <span className={`status-badge is-${status}`}>{LABELS[status] || status}</span>;
}
