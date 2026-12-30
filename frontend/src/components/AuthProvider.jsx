"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import {
  createWorkspace as apiCreateWorkspace,
  demoLogin as apiDemoLogin,
  getMe,
  isSampleMode,
  loginAccount,
  logoutAccount,
  registerAccount,
  setSampleMode,
  storeWorkspaceId,
  storedWorkspaceId,
} from "@/lib/api";

const AuthContext = createContext(null);

export function useAuth() {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth harus dipakai di dalam AuthProvider");
  return value;
}

/**
 * State auth + workspace aktif. Peran selalu berasal dari respons
 * server (membership), bukan dari pilihan klien.
 */
export default function AuthProvider({ children }) {
  const router = useRouter();
  const [user, setUser] = useState(null);
  const [workspaces, setWorkspaces] = useState([]);
  const [workspaceId, setWorkspaceId] = useState("");
  const [sampleMode, setSample] = useState(false);
  const [loading, setLoading] = useState(true);
  // Naik setiap workspace berganti supaya halaman memuat ulang datanya.
  const [workspaceVersion, setWorkspaceVersion] = useState(0);

  const applyAuth = useCallback((result) => {
    setSampleMode(false);
    setSample(false);
    setUser(result.user);
    setWorkspaces(result.workspaces || []);
    const stored = storedWorkspaceId();
    const chosen =
      (result.workspaces || []).find((ws) => ws.id === stored) || result.workspaces?.[0];
    const id = chosen?.id || "";
    setWorkspaceId(id);
    storeWorkspaceId(id);
    setWorkspaceVersion((v) => v + 1);
  }, []);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      if (isSampleMode()) {
        if (!cancelled) {
          setSample(true);
          setLoading(false);
        }
        return;
      }
      try {
        const result = await getMe();
        if (!cancelled) applyAuth(result);
      } catch {
        if (!cancelled) {
          setUser(null);
          setWorkspaces([]);
          setWorkspaceId("");
          storeWorkspaceId("");
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    load();
    return () => {
      cancelled = true;
    };
  }, [applyAuth]);

  const login = useCallback(
    async (email, password) => {
      const result = await loginAccount(email, password);
      applyAuth(result);
      return result;
    },
    [applyAuth],
  );

  const register = useCallback(
    async (payload) => {
      const result = await registerAccount(payload);
      applyAuth(result);
      return result;
    },
    [applyAuth],
  );

  const demoLogin = useCallback(async () => {
    const result = await apiDemoLogin();
    applyAuth(result);
    return result;
  }, [applyAuth]);

  const logout = useCallback(async () => {
    try {
      await logoutAccount();
    } catch {
      // Sesi lokal tetap dibersihkan walau server tidak terjangkau.
    }
    setUser(null);
    setWorkspaces([]);
    setWorkspaceId("");
    storeWorkspaceId("");
    setSampleMode(false);
    setSample(false);
    router.push("/login");
  }, [router]);

  const enterSampleMode = useCallback(() => {
    setSampleMode(true);
    setSample(true);
    setWorkspaceVersion((v) => v + 1);
    router.push("/");
  }, [router]);

  const exitSampleMode = useCallback(() => {
    setSampleMode(false);
    setSample(false);
    router.push("/login");
  }, [router]);

  const selectWorkspace = useCallback((id) => {
    setWorkspaceId(id);
    storeWorkspaceId(id);
    setWorkspaceVersion((v) => v + 1);
  }, []);

  const createWorkspace = useCallback(
    async (name) => {
      const workspace = await apiCreateWorkspace(name);
      setWorkspaces((prev) => [...prev, workspace]);
      selectWorkspace(workspace.id);
      return workspace;
    },
    [selectWorkspace],
  );

  const workspace = workspaces.find((ws) => ws.id === workspaceId) || null;
  const role = sampleMode ? "owner" : workspace?.role || null;

  const value = useMemo(
    () => ({
      user,
      workspaces,
      workspace,
      workspaceId,
      role,
      canReview: role === "owner" || role === "admin",
      isOwner: role === "owner",
      sampleMode,
      loading,
      workspaceVersion,
      login,
      register,
      demoLogin,
      logout,
      enterSampleMode,
      exitSampleMode,
      selectWorkspace,
      createWorkspace,
    }),
    [
      user, workspaces, workspace, workspaceId, role, sampleMode, loading,
      workspaceVersion, login, register, demoLogin, logout, enterSampleMode,
      exitSampleMode, selectWorkspace, createWorkspace,
    ],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

/** Guard halaman terproteksi: mode contoh boleh lewat, selain itu wajib masuk. */
export function useRequireAuth() {
  const auth = useAuth();
  const router = useRouter();
  useEffect(() => {
    if (!auth.loading && !auth.user && !auth.sampleMode) {
      router.replace("/login");
    }
  }, [auth.loading, auth.user, auth.sampleMode, router]);
  return auth;
}
