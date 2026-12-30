const LABELS = {
  pending: "Menunggu review",
  approved: "Disetujui",
  rejected: "Ditolak",
};

export default function StatusBadge({ status }) {
  if (!status) return null;
  return <span className={`status-badge is-${status}`}>{LABELS[status] || status}</span>;
}
