/**
 * Session plumbing shared by every live adapter module.
 *
 * These helpers resolve the verified session from the Go API. A domain adapter
 * calls `withSession(...)` around its fetches so a missing/expired token becomes
 * a typed `unavailable`/`denied` port error — never a fabricated payload.
 *
 * Extracted from `runtime.live.ts` so domain modules can import them without
 * importing the composition root (and without a circular dependency).
 */
import { PortError } from "../errors";
import type {
  BranchVM,
  LearningMutationResult,
  MembershipVM,
  PresetKey,
  RoleKey,
  SessionVM,
  TenantLifecycle,
  TenantScopeVM,
  UserVM,
  WorkspaceMode,
} from "../types";
import { ApiError, clearToken, liveApi, readToken, toPortError, type MeDTO, type WorkspaceDTO } from "./client";
import { humanize } from "./shared";

export function initialsOf(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean).slice(0, 2);
  return parts.map((part) => part[0]?.toUpperCase() ?? "").join("") || "?";
}

export function mapUser(dto: MeDTO["user"]): UserVM {
  return {
    id: dto.id,
    name: dto.displayName,
    email: dto.email,
    initials: initialsOf(dto.displayName),
    // Provisional app defaults; recorded in ADR-003. Not tenant business data.
    locale: "id",
    timeZone: "Asia/Jakarta",
    // Server-reported operator allowlist result (ADR-004); Go re-checks every
    // platform route, this flag only gates the shell surface.
    platformAccess: dto.platformAccess === true,
  };
}

export function asMode(value: string): WorkspaceMode {
  return value === "manage" || value === "teach" || value === "learn" ? value : "learn";
}

export function branchStatus(status: string): BranchVM["status"] {
  return status === "active" ? "active" : "inactive";
}

export function mapMembership(dto: WorkspaceDTO, branches: BranchVM[]): MembershipVM {
  return {
    tenantId: dto.tenantId,
    tenantName: dto.tenantName,
    slug: dto.slug,
    preset: dto.preset as PresetKey,
    lifecycle: dto.lifecycle as TenantLifecycle,
    roles: [dto.role as RoleKey],
    modes: dto.modes.map(asMode),
    branches,
    // No branding module is implemented yet: no accent is configured and the
    // shell inherits its default foreground. Initials are derived from the name.
    brand: {
      accent: null,
      accentValid: false,
      foreground: "",
      logoInitials: initialsOf(dto.tenantName),
    },
    modules: dto.modules ?? [],
    planName: dto.planName,
    unreadNotifications: dto.unreadNotifications,
  };
}

export function grantsFor(roles: RoleKey[]): TenantScopeVM["grants"] {
  const owner = roles.includes("owner");
  const admin = roles.includes("admin");
  const branchAdmin = roles.includes("branch_admin");
  const finance = roles.includes("finance");
  return {
    organization: owner || admin || branchAdmin,
    roles: owner || admin,
    billing: owner || admin || finance,
    billingWrite: owner || finance,
    modules: owner || admin,
    privacy: owner || admin,
    audit: owner || admin,
    whiteLabel: owner,
  };
}

/** Pick the workspace the screen asked for, else the active one, else a single membership. */
export function pickMembership(session: SessionVM, slug?: string): MembershipVM {
  const chosen = slug
    ? session.memberships.find((membership) => membership.slug === slug)
    : session.memberships.find((membership) => membership.tenantId === session.activeTenantId) ??
      (session.memberships.length === 1 ? session.memberships[0] : undefined);
  if (!chosen) {
    throw new PortError("not_found", "That workspace is not available to this account.", { retryable: false });
  }
  return chosen;
}

export function scopeFrom(session: SessionVM, membership: MembershipVM): TenantScopeVM {
  const branch = membership.branches.find((item) => item.id === session.activeBranchId);
  return {
    tenantName: membership.tenantName,
    slug: membership.slug,
    preset: membership.preset,
    lifecycle: membership.lifecycle,
    planName: membership.planName || "No plan assigned",
    roleLabel: humanize(membership.roles[0] ?? "member"),
    branchLabel: branch ? branch.name : "All branches",
    branchScope: branch ? "single" : "all",
    grants: grantsFor(membership.roles),
  };
}

export async function loadSession(verifiedUser?: MeDTO): Promise<SessionVM> {
  const [me, workspaces] = await Promise.all([verifiedUser ?? liveApi.me(), liveApi.workspaces()]);
  const memberships = await Promise.all(
    workspaces.memberships.map(async (workspace) => {
      const branches = await liveApi.branches(workspace.slug);
      return mapMembership(
        workspace,
        branches.branches.map((branch) => ({
          id: branch.id,
          name: branch.name,
          code: branch.code,
          status: branchStatus(branch.status),
        })),
      );
    }),
  );
  return {
    user: mapUser(me.user),
    canCreateWorkspace: workspaces.canCreate,
    memberships,
    activeTenantId: me.workspace.activeTenantId || null,
    activeBranchId: me.workspace.activeBranchId || "all",
    mode: asMode(me.workspace.mode),
  };
}

export async function getSession(): Promise<SessionVM | null> {
  const token = readToken();
  if (!token) return null;

  let me: MeDTO;
  try {
    me = await liveApi.me();
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
      if (readToken() === token) clearToken();
      return null;
    }
    throw error;
  }
  return loadSession(me);
}

export async function withSession<T>(fn: () => Promise<T>, fallback: string): Promise<T> {
  try {
    return await fn();
  } catch (error) {
    throw toPortError(error, fallback);
  }
}

/** Convert a verified API failure into the action-port vocabulary, or null. */
export function mutationFailure(error: unknown, expiredMessage: string): LearningMutationResult | null {
  if (error instanceof ApiError) {
    if (error.status === 400) {
      return { status: "validation_error", message: error.message, fields: [] };
    }
    if (error.status === 403 || error.status === 409) {
      return { status: "blocked", message: error.message };
    }
    if (error.status === 401) {
      return { status: "blocked", message: expiredMessage };
    }
  }
  return null;
}

/** Resolve the tenant slug for the active workspace, or a single membership. */
export async function resolveActiveSlug(): Promise<string> {
  const [me, workspaces] = await Promise.all([liveApi.me(), liveApi.workspaces()]);
  const active = workspaces.memberships.find((item) => item.tenantId === me.workspace.activeTenantId);
  if (active) return active.slug;
  const only = workspaces.memberships[0];
  if (workspaces.memberships.length === 1 && only) return only.slug;
  throw new PortError("denied", "Select a workspace before inviting members.", { retryable: false });
}
