"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useRequireAuth } from "@/components/AuthProvider";
import {
  addMember,
  changeMemberRole,
  createInvite,
  errorMessage,
  listInvites,
  listMembers,
  removeMember,
  revokeInvite,
} from "@/lib/api";
import { formatDateTimeId } from "@/lib/format";
import type { Invite, Member, Role } from "@/lib/types";

const ROLE_LABELS: Record<Role, string> = { owner: "Owner", admin: "Admin", staff: "Staff" };

export default function MembersPage() {
  const auth = useRequireAuth();
  const [members, setMembers] = useState<Member[]>([]);
  const [invites, setInvites] = useState<Invite[]>([]);
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("staff");
  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteRole, setInviteRole] = useState<Role>("staff");
  // Tautan undangan hanya ditampilkan sekali, tepat setelah dibuat.
  const [inviteLink, setInviteLink] = useState("");
  const [copied, setCopied] = useState(false);
  const inviteLinkRef = useRef<HTMLInputElement>(null);
  const [workspaceName, setWorkspaceName] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const canInvite = auth.canReview && !auth.sampleMode;

  const load = useCallback(async () => {
    if (auth.sampleMode) return;
    setError("");
    try {
      const result = await listMembers();
      setMembers(result.members);
      if (auth.canReview) {
        const inviteResult = await listInvites();
        setInvites(inviteResult.invites);
      } else {
        setInvites([]);
      }
    } catch (err) {
      setError(errorMessage(err));
    }
  }, [auth.sampleMode, auth.canReview]);

  useEffect(() => {
    if (!auth.loading && auth.user) void load();
  }, [auth.loading, auth.user, auth.workspaceVersion, load]);

  async function run(action: () => Promise<unknown>, successMessage: string) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await action();
      setNotice(successMessage);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function handleCreateInvite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setNotice("");
    setCopied(false);
    try {
      const result = await createInvite(inviteEmail, inviteRole);
      setInviteLink(`${window.location.origin}${result.invitePath}`);
      setNotice(
        `Undangan untuk ${inviteEmail} dibuat. Salin tautannya sekarang — tautan hanya ditampilkan sekali ini.`,
      );
      setInviteEmail("");
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function handleCopyInviteLink() {
    try {
      await navigator.clipboard.writeText(inviteLink);
      setCopied(true);
    } catch {
      // Clipboard bisa ditolak browser; pilih teksnya agar bisa disalin manual.
      inviteLinkRef.current?.select();
      setCopied(false);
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
                      onChange={(event) => {
                        const nextRole = event.target.value as Role;
                        void run(
                          () => changeMemberRole(member.userId, nextRole),
                          `Peran ${member.name} diubah menjadi ${ROLE_LABELS[nextRole]}.`,
                        );
                      }}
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
                      void run(() => removeMember(member.userId), `${member.name} dihapus dari workspace.`)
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

      {canInvite && (
        <section className="glass panel" style={{ marginTop: 20 }} aria-labelledby="undang-member">
          <h2 id="undang-member">Undang member lewat tautan</h2>
          <p className="sub">
            Buat tautan undangan untuk email rekan Anda, lalu kirimkan tautannya
            lewat chat atau email. Rekan harus masuk (atau mendaftar) dengan
            email yang sama persis untuk menerima undangan.
          </p>
          <form className="filter-bar" onSubmit={handleCreateInvite}>
            <label className="field">
              <span>Email rekan</span>
              <input
                type="email"
                required
                value={inviteEmail}
                onChange={(event) => setInviteEmail(event.target.value)}
              />
            </label>
            <label className="field">
              <span>Peran</span>
              <select
                value={inviteRole}
                onChange={(event) => setInviteRole(event.target.value as Role)}
              >
                <option value="staff">Staff</option>
                <option value="admin">Admin</option>
                {auth.isOwner && <option value="owner">Owner</option>}
              </select>
            </label>
            <button type="submit" className="btn btn-primary" disabled={busy}>
              Buat tautan undangan
            </button>
          </form>

          {inviteLink && (
            <div className="invite-link-box" role="status">
              <p>
                <strong>Tautan undangan (hanya ditampilkan sekali):</strong> salin
                dan kirimkan sekarang. Setelah halaman ini ditinggalkan, tautan
                tidak bisa ditampilkan lagi — buat undangan baru bila hilang.
              </p>
              <div className="invite-link-row">
                <input
                  ref={inviteLinkRef}
                  type="text"
                  readOnly
                  value={inviteLink}
                  aria-label="Tautan undangan"
                  onFocus={(event) => event.target.select()}
                />
                <button type="button" className="btn btn-primary btn-small" onClick={handleCopyInviteLink}>
                  {copied ? "Tersalin" : "Salin tautan"}
                </button>
              </div>
            </div>
          )}

          <h3 style={{ marginTop: 24 }}>Undangan menunggu</h3>
          {invites.length === 0 ? (
            <p className="empty">Belum ada undangan yang menunggu diterima.</p>
          ) : (
            <ul className="member-list">
              {invites.map((invite) => (
                <li key={invite.id} className="member-row">
                  <span>
                    <strong>{invite.email}</strong>
                    <span className="tx-meta" style={{ display: "block" }}>
                      Peran {ROLE_LABELS[invite.role] || invite.role} · berlaku sampai{" "}
                      {formatDateTimeId(invite.expiresAt)}
                    </span>
                  </span>
                  <button
                    type="button"
                    className="btn btn-ghost btn-small"
                    disabled={busy}
                    onClick={() =>
                      void run(
                        () => revokeInvite(invite.id),
                        `Undangan untuk ${invite.email} dicabut.`,
                      )
                    }
                  >
                    Cabut undangan
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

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
              void run(async () => {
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
              <select value={role} onChange={(event) => setRole(event.target.value as Role)}>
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
            void run(async () => {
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
