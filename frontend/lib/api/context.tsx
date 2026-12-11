"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { isPortError, PortError } from "./errors";
import type { AppPorts, AppRuntime, ScreenId, ScreenQuery } from "./ports";
import { createRuntime } from "./runtime";
import type { Scenario, SessionVM, WorkspaceMode } from "./types";

interface AppContextValue {
  ports: AppPorts;
  isDemo: boolean;
  session: SessionVM | null;
  sessionStatus: "loading" | "ready" | "error";
  sessionError: PortError | null;
  scopeKey: string;
  busy: boolean;
  scenario: Scenario;
  setScenario: (scenario: Scenario) => void;
  switchTenant: (tenantId: string) => Promise<void>;
  switchBranch: (branchId: string | "all") => Promise<void>;
  switchMode: (mode: WorkspaceMode) => Promise<void>;
  switchIdentity: (userId: string) => Promise<SessionVM>;
  refreshSession: () => Promise<void>;
  activeMembership: SessionVM["memberships"][number] | null;
}

const AppContext = createContext<AppContextValue | null>(null);

export function useApp(): AppContextValue {
  const value = useContext(AppContext);
  if (!value) throw new Error("useApp must be used inside AppProviders");
  return value;
}

export function usePorts(): AppPorts {
  return useApp().ports;
}

interface AppProvidersProps {
  children: ReactNode;
  /** Test/demo injection only. Production passes nothing and uses the selected runtime. */
  runtime?: AppRuntime;
  initialSession?: SessionVM;
}

export function AppProviders({ children, runtime, initialSession }: AppProvidersProps) {
  const [runtimeValue] = useState<AppRuntime>(() => runtime ?? createRuntime());
  const ports = runtimeValue.ports;
  const [session, setSession] = useState<SessionVM | null>(initialSession ?? null);
  const [sessionStatus, setSessionStatus] = useState<"loading" | "ready" | "error">(
    initialSession ? "ready" : "loading",
  );
  const [sessionError, setSessionError] = useState<PortError | null>(null);
  const [scopeVersion, setScopeVersion] = useState(0);
  const sessionRevision = useRef(0);
  const [busy, setBusy] = useState(false);
  const [scenario, setScenarioState] = useState<Scenario>(() => ports.demo?.getScenario() ?? "success");
  const storedIdentity = useRef<string | null>(
    typeof window === "undefined" ? null : window.sessionStorage.getItem("lms.demoIdentity"),
  );

  useEffect(() => {
    if (initialSession) return;
    let cancelled = false;
    const revision = sessionRevision.current;
    const load = async () => {
      if (runtimeValue.demo && ports.demo && storedIdentity.current) {
        try {
          return await ports.demo.switchIdentity(storedIdentity.current);
        } catch {
          storedIdentity.current = null;
          window.sessionStorage.removeItem("lms.demoIdentity");
        }
      }
      return ports.session.get();
    };
    load()
      .then((next) => {
        if (cancelled || sessionRevision.current !== revision) return;
        setSession(next);
        setSessionStatus("ready");
      })
      .catch((error: unknown) => {
        if (cancelled || sessionRevision.current !== revision) return;
        const failure =
          isPortError(error)
            ? error
            : new PortError("error", error instanceof Error ? error.message : "Session could not be loaded.");
        setSessionError(failure);
        setSessionStatus("error");
      });
    return () => {
      cancelled = true;
    };
  }, [ports, initialSession, runtimeValue.demo]);

  const applySession = useCallback((next: SessionVM | null) => {
    sessionRevision.current += 1;
    setSession(next);
    setSessionError(null);
    setSessionStatus("ready");
    setScopeVersion((version) => version + 1);
  }, []);

  const switchTenant = useCallback(
    async (tenantId: string) => {
      setBusy(true);
      try {
        applySession(await ports.session.switchTenant(tenantId));
      } finally {
        setBusy(false);
      }
    },
    [applySession, ports.session],
  );

  const switchBranch = useCallback(
    async (branchId: string | "all") => {
      setBusy(true);
      try {
        applySession(await ports.session.switchBranch(branchId));
      } finally {
        setBusy(false);
      }
    },
    [applySession, ports.session],
  );

  const switchMode = useCallback(
    async (mode: WorkspaceMode) => {
      setBusy(true);
      try {
        applySession(await ports.session.switchMode(mode));
      } finally {
        setBusy(false);
      }
    },
    [applySession, ports.session],
  );

  const switchIdentity = useCallback(
    async (userId: string) => {
      if (!ports.demo) throw new Error("Identity switching is a demo-only control.");
      setBusy(true);
      try {
        const next = await ports.demo.switchIdentity(userId);
        window.sessionStorage.setItem("lms.demoIdentity", userId);
        storedIdentity.current = userId;
        applySession(next);
        return next;
      } finally {
        setBusy(false);
      }
    },
    [applySession, ports.demo],
  );

  const refreshSession = useCallback(async () => {
    applySession(await ports.session.refresh());
  }, [applySession, ports.session]);

  const setScenario = useCallback(
    (next: Scenario) => {
      ports.demo?.setScenario(next);
      setScenarioState(next);
      setScopeVersion((version) => version + 1);
    },
    [ports],
  );

  const activeMembership = useMemo(
    () => session?.memberships.find((membership) => membership.tenantId === session.activeTenantId) ?? null,
    [session],
  );

  const scopeKey = session
    ? `${session.user.id}:${session.activeTenantId ?? "none"}:${session.activeBranchId}:${session.mode}:${scopeVersion}`
    : `anon:${scopeVersion}`;

  const value: AppContextValue = {
    ports,
    isDemo: runtimeValue.demo,
    session,
    sessionStatus,
    sessionError,
    scopeKey,
    busy,
    scenario,
    setScenario,
    switchTenant,
    switchBranch,
    switchMode,
    switchIdentity,
    refreshSession,
    activeMembership,
  };

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

interface ScreenState<K extends ScreenId> {
  status: "loading" | "success" | "error";
  data: import("./ports").ScreenPayloads[K] | null;
  error: PortError | null;
  reload: () => void;
}

export function useScreenData<K extends ScreenId>(screen: K, query: ScreenQuery = {}, scope: "session" | "public" = "session"): ScreenState<K> {
  const { ports, session, scopeKey, scenario } = useApp();
  const queryKey = JSON.stringify(query);
  const [reloadKey, setReloadKey] = useState(0);
  const [state, setState] = useState<Omit<ScreenState<K>, "reload">>({
    status: "loading",
    data: null,
    error: null,
  });
  const tenantSlug = scope === "session"
    ? session?.memberships.find((membership) => membership.tenantId === session.activeTenantId)?.slug
    : undefined;
  const requestScope = scope === "session" ? scopeKey : "public";

  useEffect(() => {
    let cancelled = false;
    // eslint-disable-next-line react-hooks/set-state-in-effect -- a new request identity must reset to loading before the async read
    setState({ status: "loading", data: null, error: null });
    ports.data
      .get(screen, { tenantSlug, ...(JSON.parse(queryKey) as ScreenQuery) })
      .then((data) => {
        if (cancelled) return;
        setState({ status: "success", data, error: null });
      })
      .catch((error: unknown) => {
        if (cancelled) return;
        const failure =
          isPortError(error) ? error : new PortError("error", "The request failed before confirmation.");
        setState({ status: "error", data: null, error: failure });
      });
    return () => {
      cancelled = true;
    };
  }, [ports, screen, queryKey, requestScope, scenario, tenantSlug, reloadKey]);

  const reload = useCallback(() => setReloadKey((key) => key + 1), []);
  return { ...state, reload };
}
