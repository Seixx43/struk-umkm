"use client";

import { useEffect, useState, type ReactNode } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useAuth } from "@/components/AuthProvider";
import type { Role } from "@/lib/types";

function ReceiptIcon() {
  return (
    <svg width="30" height="30" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M6 3h12v18l-2-1.4L14 21l-2-1.4L10 21l-2-1.4L6 21V3Z" fill="#0f766e" />
      <path d="M9 8h6M9 12h6" stroke="#fff" strokeWidth="1.7" strokeLinecap="round" />
    </svg>
  );
}

const ROLE_LABELS: Record<Role, string> = { owner: "Owner", admin: "Admin", staff: "Staff" };

export default function TopBar() {
  const pathname = usePathname();
  const {
    user, workspaces, workspaceId, role, sampleMode, loading,
    selectWorkspace, logout, exitSampleMode,
  } = useAuth();
  const signedIn = Boolean(user) || sampleMode;
  const [menuOpen, setMenuOpen] = useState(false);

  // Tutup menu mobile setiap pindah halaman.
  useEffect(() => { setMenuOpen(false); }, [pathname]);

  function navLink(href: string, label: string): ReactNode {
    return (
      <Link href={href} aria-current={pathname === href ? "page" : undefined}>
        {label}
      </Link>
    );
  }

  return (
    <header className="topbar glass">
      <Link href="/" className="wordmark" aria-label="StrukKu, ke dashboard">
        <ReceiptIcon />
        <span>
          StrukKu
          <small>Ekstraktor struk untuk UMKM</small>
        </span>
      </Link>

      <button
        type="button"
        className="nav-toggle"
        aria-expanded={menuOpen}
        aria-controls="topbar-menu"
        aria-label={menuOpen ? "Tutup menu navigasi" : "Buka menu navigasi"}
        onClick={() => setMenuOpen((open) => !open)}
      >
        <span aria-hidden="true" />
        <span aria-hidden="true" />
        <span aria-hidden="true" />
      </button>

      <div id="topbar-menu" className={`topbar-menu${menuOpen ? " is-open" : ""}`}>
      {signedIn && (
        <nav className="nav" aria-label="Navigasi utama">
          {navLink("/", "Dashboard")}
          {navLink("/upload", "Upload Struk")}
          {navLink("/transactions", "Transaksi")}
          {navLink("/budgets", "Budget")}
          {!sampleMode && navLink("/members", "Member")}
          {!sampleMode && (role === "owner" || role === "admin") && navLink("/audit", "Audit")}
        </nav>
      )}

      <div className="topbar-account">
        {loading ? (
          <span className="topbar-muted">Memuat…</span>
        ) : sampleMode ? (
          <>
            <span className="badge is-demo">
              <span className="dot" aria-hidden="true" />
              Mode data contoh
            </span>
            <button type="button" className="btn btn-ghost btn-small" onClick={exitSampleMode}>
              Masuk
            </button>
          </>
        ) : user ? (
          <>
            {workspaces.length > 0 && (
              <label className="workspace-switcher">
                <span className="sr-only">Workspace aktif</span>
                <select
                  value={workspaceId}
                  onChange={(event) => selectWorkspace(event.target.value)}
                  aria-label="Workspace aktif"
                >
                  {workspaces.map((ws) => (
                    <option key={ws.id} value={ws.id}>
                      {ws.name} ({ROLE_LABELS[ws.role] || ws.role})
                    </option>
                  ))}
                </select>
              </label>
            )}
            <span className="topbar-user" title={user.email}>
              {user.name}
            </span>
            <button type="button" className="btn btn-ghost btn-small" onClick={logout}>
              Keluar
            </button>
          </>
        ) : (
          <>
            <Link href="/login" className="btn btn-ghost btn-small">
              Masuk
            </Link>
            <Link href="/register" className="btn btn-primary btn-small">
              Daftar
            </Link>
          </>
        )}
      </div>
      </div>
    </header>
  );
}
