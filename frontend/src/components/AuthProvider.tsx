"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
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
import type {
  AuthResult,
  RegisterPayload,
  Role,
  User,
  WorkspaceMembership,
} from "@/lib/types";

export interface AuthContextValue {
  user: User | null;
  workspaces: WorkspaceMembership[];
  workspace: WorkspaceMembership | null;
  workspaceId: string;
  role: Role | null;
  canReview: boolean;
  isOwner: boolean;
  sampleMode: boolean;
  loading: boolean;
  workspaceVersion: number;
  login: (email: string, password: string) => Promise<AuthResult>;
  register: (payload: RegisterPayload) => Promise<AuthResult>;
  demoLogin: () => Promise<AuthResult>;
  logout: () => Promise<void>;
  enterSampleMode: () => void;
  exitSampleMode: () => void;
  selectWorkspace: (id: string) => void;
  createWorkspace: (name: string) => Promise<WorkspaceMembership>;
  /** Catat workspace hasil menerima undangan lalu jadikan workspace aktif. */
  applyJoinedWorkspace: (workspace: WorkspaceMembership) => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth harus dipakai di dalam AuthProvider");
  return value;
}

/**
 * State auth + workspace aktif. Peran selalu berasal dari respons
 * server (membership), bukan dari pilihan klien.
 */
export default function AuthProvider({ children }: { children: ReactNode }) {
  const router = useRouter();
  const [user, setUser] = useState<User | null>(null);
  const [workspaces, setWorkspaces] = useState<WorkspaceMembership[]>([]);
  const [workspaceId, setWorkspaceId] = useState("");
  const [sampleMode, setSample] = useState(false);
  const [loading, setLoading] = useState(true);
  // Naik setiap workspace berganti supaya halaman memuat ulang datanya.
  const [workspaceVersion, setWorkspaceVersion] = useState(0);

  const applyAuth = useCallback((result: AuthResult) => {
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
    async (email: string, password: string) => {
      const result = await loginAccount(email, password);
      applyAuth(result);
      return result;
    },
    [applyAuth],
  );

  const register = useCallback(
    async (payload: RegisterPayload) => {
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

  const selectWorkspace = useCallback((id: string) => {
    setWorkspaceId(id);
    storeWorkspaceId(id);
    setWorkspaceVersion((v) => v + 1);
  }, []);

  const createWorkspace = useCallback(
    async (name: string) => {
      const workspace = await apiCreateWorkspace(name);
      setWorkspaces((prev) => [...prev, workspace]);
      selectWorkspace(workspace.id);
      return workspace;
    },
    [selectWorkspace],
  );

  const applyJoinedWorkspace = useCallback(
    (workspace: WorkspaceMembership) => {
      setSampleMode(false);
      setSample(false);
      setWorkspaces((prev) =>
        prev.some((ws) => ws.id === workspace.id)
          ? prev.map((ws) => (ws.id === workspace.id ? workspace : ws))
          : [...prev, workspace],
      );
      selectWorkspace(workspace.id);
    },
    [selectWorkspace],
  );

  const workspace = workspaces.find((ws) => ws.id === workspaceId) || null;
  const role: Role | null = sampleMode ? "owner" : workspace?.role || null;

  const value = useMemo<AuthContextValue>(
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
      applyJoinedWorkspace,
    }),
    [
      user, workspaces, workspace, workspaceId, role, sampleMode, loading,
      workspaceVersion, login, register, demoLogin, logout, enterSampleMode,
      exitSampleMode, selectWorkspace, createWorkspace, applyJoinedWorkspace,
    ],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

/** Guard halaman terproteksi: mode contoh boleh lewat, selain itu wajib masuk. */
export function useRequireAuth(): AuthContextValue {
  const auth = useAuth();
  const router = useRouter();
  useEffect(() => {
    if (!auth.loading && !auth.user && !auth.sampleMode) {
      router.replace("/login");
    }
  }, [auth.loading, auth.user, auth.sampleMode, router]);
  return auth;
}
