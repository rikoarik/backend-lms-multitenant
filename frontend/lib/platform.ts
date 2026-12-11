/**
 * Platform console presentation logic (FE03).
 *
 * Pure, dependency-free helpers shared by the demo adapter and the platform screens. They describe
 * presentation rules only — lifecycle tone, module dependency closure, plan diff, grant expiry and
 * currency formatting. No authorization decision is made here.
 */
import type {
  PlatformAccessVM,
  PlatformModuleVM,
  PlatformRole,
  PlanDiffVM,
  PlanVersionVM,
  StatusTone,
  TenantLifecycle,
} from "@/lib/api/types";

/** Canonical labels for the first-party module catalog, shared by fixtures and screens. */
export const PLATFORM_MODULE_LABELS: Record<string, string> = {
  learning: "Learning",
  assessment: "Assessment",
  live: "Live",
  media: "Media",
  commerce: "Commerce",
  ai: "AI",
  school: "School",
  higher_ed: "Higher education",
  corporate: "Corporate",
  community: "Community",
  automation: "Automation",
  white_label: "White-label",
  reports: "Reports",
  integrations: "Integrations",
};

export function moduleLabel(key: string): string {
  return PLATFORM_MODULE_LABELS[key] ?? key;
}

export const LIFECYCLE_TONE: Record<TenantLifecycle, StatusTone> = {
  provisioning: "info",
  trial: "info",
  active: "success",
  past_due: "warning",
  restricted: "warning",
  suspended: "danger",
  archived: "neutral",
};

export const LIFECYCLE_LABEL: Record<TenantLifecycle, string> = {
  provisioning: "Provisioning",
  trial: "Trial",
  active: "Active",
  past_due: "Past due",
  restricted: "Restricted",
  suspended: "Suspended",
  archived: "Archived",
};

/** Status tone mapping for tenant lifecycle. Never colour-only: screens pair it with the label. */
export function lifecycleTone(lifecycle: TenantLifecycle): StatusTone {
  return LIFECYCLE_TONE[lifecycle] ?? "neutral";
}

export function lifecycleLabel(lifecycle: TenantLifecycle): string {
  return LIFECYCLE_LABEL[lifecycle] ?? lifecycle;
}

/**
 * Presentation grants per platform role. Support is read-only outside the case queue (PL-07) and
 * may never approve its own access. Authoritative authorization stays with the Go API.
 */
export function platformRoleGrants(role: PlatformRole): PlatformAccessVM["grants"] {
  if (role === "support") {
    return {
      tenantLifecycle: false,
      planPublish: false,
      whiteLabelBuild: false,
      providerVerify: false,
      supportCaseWrite: true,
      supportApproval: false,
    };
  }
  return {
    tenantLifecycle: true,
    planPublish: true,
    whiteLabelBuild: true,
    providerVerify: true,
    supportCaseWrite: true,
    supportApproval: true,
  };
}

export function platformAccess(role: PlatformRole): PlatformAccessVM {
  const grants = platformRoleGrants(role);
  return {
    role,
    roleLabel: role === "support" ? "Platform support" : "Platform administrator",
    grants,
    readOnlyReason:
      role === "support"
        ? "Support scope is read-only outside the case queue. Lifecycle, plan, build and provider actions require a platform administrator."
        : undefined,
  };
}

export interface ModuleNode {
  key: string;
  dependencies: string[];
}

export interface ModuleDependencyResult {
  key: string;
  /** Declared direct dependencies present in the catalog. */
  direct: string[];
  /** Transitive closure, excluding the module itself. */
  closure: string[];
  /** Required keys that are not in the catalog; activation cannot proceed. */
  missing: string[];
  /** Modules that declare this module as a direct dependency. */
  dependents: string[];
  /** Reverse closure: everything that would be blocked if this module were disabled. */
  dependentsClosure: string[];
}

/**
 * Dependency closure for a first-party module. Activating `school` pulls in
 * `learning` + `assessment`, `commerce`/`ai` pull in `learning`, `white_label` pulls in `media`.
 */
export function moduleDependency(moduleKey: string, catalog: ModuleNode[]): ModuleDependencyResult {
  const byKey = new Map(catalog.map((node) => [node.key, node]));
  const direct = (byKey.get(moduleKey)?.dependencies ?? []).filter((key) => byKey.has(key));
  const missing = (byKey.get(moduleKey)?.dependencies ?? []).filter((key) => !byKey.has(key));

  const closure: string[] = [];
  const queue = [...direct];
  while (queue.length > 0) {
    const next = queue.shift();
    if (!next || next === moduleKey || closure.includes(next)) continue;
    closure.push(next);
    for (const dependency of byKey.get(next)?.dependencies ?? []) {
      if (!closure.includes(dependency) && dependency !== moduleKey) queue.push(dependency);
    }
  }

  const dependents = catalog.filter((node) => node.dependencies.includes(moduleKey)).map((node) => node.key);
  const dependentsClosure: string[] = [];
  const reverseQueue = [...dependents];
  while (reverseQueue.length > 0) {
    const next = reverseQueue.shift();
    if (!next || next === moduleKey || dependentsClosure.includes(next)) continue;
    dependentsClosure.push(next);
    for (const node of catalog) {
      if (node.dependencies.includes(next) && !dependentsClosure.includes(node.key)) reverseQueue.push(node.key);
    }
  }

  return { key: moduleKey, direct, closure, missing, dependents, dependentsClosure };
}

/** True when a module is activation-ready: its dependencies exist and every closure member is enabled. */
export function isActivationReady(
  module: Pick<PlatformModuleVM, "key" | "dependencies">,
  enabledKeys: string[],
  catalog: ModuleNode[],
): { ready: boolean; missingDependencies: string[] } {
  const dependency = moduleDependency(module.key, catalog);
  const missingDependencies = dependency.closure.filter((key) => !enabledKeys.includes(key));
  return {
    ready: dependency.missing.length === 0 && missingDependencies.length === 0,
    missingDependencies: [...dependency.missing, ...missingDependencies],
  };
}

/** A grant is active only while its expiry is in the future; expiry is recomputed on every read. */
export function isGrantExpired(expiresAt: string, nowIso: string): boolean {
  const expiry = new Date(expiresAt).getTime();
  const now = new Date(nowIso).getTime();
  if (Number.isNaN(expiry) || Number.isNaN(now)) return true;
  return expiry <= now;
}

/** Structural diff between two plan versions. Publishing itself is a server action. */
export function buildPlanDiff(from: PlanVersionVM, to: PlanVersionVM): PlanDiffVM {
  const added = to.modules.filter((key) => !from.modules.includes(key));
  const removed = from.modules.filter((key) => !to.modules.includes(key));
  const keys = [...new Set([...from.limits, ...to.limits].map((limit) => limit.key))];
  const limitChanges = keys.flatMap((key) => {
    const before = from.limits.find((limit) => limit.key === key);
    const after = to.limits.find((limit) => limit.key === key);
    if (!before || !after || before.value === after.value) return [];
    if (before.value === null || after.value === null) return [];
    return [
      {
        key,
        label: after.label,
        from: before.valueLabel,
        to: after.valueLabel,
        direction: (after.value > before.value ? "increase" : "decrease") as "increase" | "decrease",
      },
    ];
  });

  const impacts = [
    `${to.versionLabel} applies to new subscriptions from ${to.effectiveLabel}; existing tenants keep ${from.versionLabel} entitlements until renewal.`,
    "No entitlement changes retroactively and no tenant is migrated by publishing the version.",
    added.length > 0
      ? `Added modules (${added.map(moduleLabel).join(", ")}) still need a per-tenant dependency check and an owner-visible notice.`
      : "No modules are added by this version.",
    limitChanges.some((change) => change.direction === "decrease")
      ? "A limit decrease never deletes existing content; it blocks new usage past the new limit."
      : "A limit increase is available on renewal, not immediately.",
  ];

  return {
    from: { id: from.id, label: from.versionLabel },
    to: { id: to.id, label: to.versionLabel },
    effectiveAt: to.effectiveAt,
    effectiveRule: `Effective ${to.effectiveLabel} — the next billing period for each tenant.`,
    modulesAdded: added,
    modulesRemoved: removed,
    limitChanges,
    impacts,
    publishable: to.status === "draft",
    publishBlockedReason:
      to.status === "draft"
        ? undefined
        : `Only a draft version can be published; ${to.versionLabel} is ${to.status}.`,
  };
}

/** Integer minor units per currency. Never floats. */
export function formatMoneyMinor(amountMinor: number, currency: "IDR"): string {
  const amount = Number.isFinite(amountMinor) ? amountMinor : 0;
  const formatted = new Intl.NumberFormat("id-ID", {
    maximumFractionDigits: 0,
  }).format(amount);
  return currency === "IDR" ? `Rp ${formatted}` : `${formatted} ${currency}`;
}

/** Null is "not reported"; zero is a reported zero. Screens use this to keep them distinct. */
export function quantityLabel(value: number | null, unit: string): string {
  if (value === null) return "Not reported";
  const formatted = new Intl.NumberFormat("en-GB").format(value);
  return unit ? `${formatted} ${unit}` : formatted;
}
