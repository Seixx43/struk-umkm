"use client";

import { useCallback, useEffect, useState } from "react";
import { useRequireAuth } from "@/components/AuthProvider";
import {
  addMember,
  changeMemberRole,
  listMembers,
  removeMember,
} from "@/lib/api";

const ROLE_LABELS = { owner: "Owner", admin: "Admin", staff: "Staff" };

export default function MembersPage() {
  const auth = useRequireAuth();
  const [members, setMembers] = useState([]);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState("staff");
  const [workspaceName, setWorkspaceName] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (auth.sampleMode) return;
    setError("");
    try {
      const result = await listMembers();
      setMembers(result.members);
    } catch (err) {
      setError(err.message);
    }
  }, [auth.sampleMode]);

  useEffect(() => {
    if (!auth.loading && auth.user) load();
  }, [auth.loading, auth.user, auth.workspaceVersion, load]);

  async function run(action, successMessage) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await action();
      setNotice(successMessage);
      await load();
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }

  if (auth.sampleMode) {
    return (
      <section className="glass panel">
        <h1>Member workspace</h1>
        <p className="warn-box" role="status" style={{ marginTop: 16 }}>
          Mode data contoh tidak punya member. Masuk dengan akun untuk
          mengelola tim workspace Anda.
        </p>
      </section>
    );
  }

  return (
    <>
      <section className="hero">
        <h1>Member workspace</h1>
        <p>
          {auth.workspace ? `Workspace aktif: ${auth.workspace.name}. ` : ""}
          Owner mengelola member; admin mereview transaksi dan budget;
          staff mencatat transaksi yang masuk antrean review.
        </p>
      </section>

      <section className="glass panel" aria-labelledby="daftar-member">
        <h2 id="daftar-member">Anggota tim</h2>
        {error && (
          <p className="error-box" role="alert">{error}</p>
        )}
        {notice && (
          <p className="warn-box" role="status">{notice}</p>
        )}
        <ul className="member-list">
          {members.map((member) => (
            <li key={member.userId} className="member-row">
              <span>
                <strong>{member.name}</strong>
                <span className="tx-meta" style={{ display: "block" }}>{member.email}</span>
              </span>
              {auth.isOwner ? (
                <span className="member-actions">
                  <label>
                    <span className="sr-only">Peran {member.name}</span>
                    <select
                      value={member.role}
                      disabled={busy}
                      onChange={(event) =>
                        run(
                          () => changeMemberRole(member.userId, event.target.value),
                          `Peran ${member.name} diubah menjadi ${ROLE_LABELS[event.target.value]}.`,
                        )
                      }
                    >
                      <option value="owner">Owner</option>
                      <option value="admin">Admin</option>
                      <option value="staff">Staff</option>
                    </select>
                  </label>
                  <button
                    type="button"
                    className="btn btn-ghost btn-small"
                    disabled={busy}
                    onClick={() =>
                      run(() => removeMember(member.userId), `${member.name} dihapus dari workspace.`)
                    }
                  >
                    Hapus
                  </button>
                </span>
              ) : (
                <span className="status-badge">{ROLE_LABELS[member.role] || member.role}</span>
              )}
            </li>
          ))}
        </ul>
        {members.length === 0 && !error && <p className="empty">Memuat member…</p>}
      </section>

      {auth.isOwner && (
        <section className="glass panel" style={{ marginTop: 20 }} aria-labelledby="tambah-member">
          <h2 id="tambah-member">Tambah member</h2>
          <p className="sub">
            Rekan harus sudah mendaftar akun StrukKu dengan email tersebut.
          </p>
          <form
            className="filter-bar"
            onSubmit={(event) => {
              event.preventDefault();
              run(async () => {
                await addMember(email, role);
                setEmail("");
              }, "Member ditambahkan.");
            }}
          >
            <label className="field">
              <span>Email rekan</span>
              <input
                type="email"
                required
                value={email}
                onChange={(event) => setEmail(event.target.value)}
              />
            </label>
            <label className="field">
              <span>Peran</span>
              <select value={role} onChange={(event) => setRole(event.target.value)}>
                <option value="staff">Staff</option>
                <option value="admin">Admin</option>
                <option value="owner">Owner</option>
              </select>
            </label>
            <button type="submit" className="btn btn-primary" disabled={busy}>
              Tambah member
            </button>
          </form>
        </section>
      )}

      <section className="glass panel" style={{ marginTop: 20 }} aria-labelledby="buat-workspace">
        <h2 id="buat-workspace">Buat workspace baru</h2>
        <p className="sub">Untuk bisnis atau cabang lain; Anda menjadi owner-nya.</p>
        <form
          className="filter-bar"
          onSubmit={(event) => {
            event.preventDefault();
            run(async () => {
              await auth.createWorkspace(workspaceName);
              setWorkspaceName("");
            }, "Workspace baru dibuat dan menjadi workspace aktif.");
          }}
        >
          <label className="field">
            <span>Nama workspace</span>
            <input
              type="text"
              required
              placeholder="cth. Cabang Bekasi"
              value={workspaceName}
              onChange={(event) => setWorkspaceName(event.target.value)}
            />
          </label>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            Buat workspace
          </button>
        </form>
      </section>
    </>
  );
}
