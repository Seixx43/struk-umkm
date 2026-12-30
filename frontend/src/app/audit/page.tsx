"use client";

import { useCallback, useEffect, useState } from "react";
import { useRequireAuth } from "@/components/AuthProvider";
import { errorMessage, listAuditLogs } from "@/lib/api";
import type { AuditLog } from "@/lib/types";

const ACTION_LABELS: Record<string, string> = {
  "workspace.create": "Workspace dibuat",
  "member.add": "Member ditambahkan",
  "member.role": "Peran member diubah",
  "member.remove": "Member dihapus",
  "member.invite": "Undangan dibuat",
  "member.invite_accept": "Undangan diterima",
  "member.invite_revoke": "Undangan dicabut",
  "invite.create": "Undangan dibuat",
  "invite.accept": "Undangan diterima",
  "invite.revoke": "Undangan dicabut",
  "transaction.create": "Transaksi dibuat",
  "transaction.update": "Transaksi diubah",
  "transaction.approve": "Transaksi disetujui",
  "transaction.reject": "Transaksi ditolak",
  "transaction.delete": "Transaksi dihapus",
  "budget.create": "Budget dibuat",
  "budget.update": "Budget diubah",
  "budget.delete": "Budget dihapus",
};

export default function AuditPage() {
  const auth = useRequireAuth();
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      const result = await listAuditLogs();
      setLogs(result.auditLogs);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoaded(true);
    }
  }, []);

  useEffect(() => {
    if (!auth.loading && auth.user) void load();
  }, [auth.loading, auth.user, auth.workspaceVersion, load]);

  return (
    <>
      <section className="hero">
        <h1>Audit log</h1>
        <p>
          Jejak perubahan di workspace aktif: transaksi, review, member, dan
          budget. Hanya owner/admin yang bisa melihat halaman ini.
        </p>
      </section>

      <section className="glass panel" aria-labelledby="daftar-audit">
        <h2 id="daftar-audit">Aktivitas terakhir</h2>
        {auth.sampleMode ? (
          <p className="warn-box" role="status">
            Mode data contoh tidak punya audit log. Masuk dengan akun
            owner/admin untuk melihatnya.
          </p>
        ) : error ? (
          <p className="error-box" role="alert">{error}</p>
        ) : !loaded ? (
          <p className="empty">Memuat audit log…</p>
        ) : logs.length === 0 ? (
          <p className="empty">Belum ada aktivitas tercatat di workspace ini.</p>
        ) : (
          <ul className="member-list">
            {logs.map((log) => (
              <li key={log.id} className="member-row">
                <span>
                  <strong>{ACTION_LABELS[log.action] || log.action}</strong>
                  {log.detail && (
                    <span className="tx-meta" style={{ display: "block" }}>{log.detail}</span>
                  )}
                </span>
                <span className="tx-meta">
                  {log.actorName || "Sistem"} ·{" "}
                  {new Date(log.createdAt).toLocaleString("id-ID")}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}
