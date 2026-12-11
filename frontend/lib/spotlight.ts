import type { IconName, Locale, MembershipVM, RoleKey, SessionVM, WorkspaceMode } from "@/lib/api/types";
import { SCHOOL_ROLES } from "@/lib/config/school-roles";
import { MODE_LABEL, accountGroups, platformGroups, tenantNavigation } from "@/lib/navigation";

export type SpotlightGroup =
  | "Recent"
  | "Navigation"
  | "Settings"
  | "Account"
  | "Workspaces"
  | "Branches"
  | "Platform"
  | "Quick actions";

export type SpotlightCatalogGroup = Exclude<SpotlightGroup, "Recent">;

export type SpotlightAction =
  | { kind: "navigate"; href: string; mode?: WorkspaceMode }
  | { kind: "switch-tenant"; tenantId: string; href: string }
  | { kind: "switch-branch"; branchId: string | "all" }
  | { kind: "switch-mode"; mode: WorkspaceMode; href: string }
  | { kind: "set-locale"; locale: Locale }
  | { kind: "toggle-sidebar" };

export interface SpotlightItem {
  id: string;
  group: SpotlightCatalogGroup;
  label: string;
  subtitle?: string;
  subtitleParts?: string[];
  keywords: string[];
  icon: IconName;
  badge?: string;
  action: SpotlightAction;
  active?: boolean;
}

export const SPOTLIGHT_GROUP_ORDER: SpotlightCatalogGroup[] = [
  "Navigation",
  "Settings",
  "Account",
  "Workspaces",
  "Branches",
  "Platform",
  "Quick actions",
];

type Translator = (message: string, vars?: Record<string, string | number>) => string;

const ROUTE_KEYWORDS: Array<{ match: string; keywords: string[] }> = [
  { match: "/overview", keywords: ["dashboard", "home", "beranda", "ringkasan", "kpi"] },
  { match: "/teach", keywords: ["teaching", "instructor", "mengajar", "pengajar"] },
  { match: "/learn", keywords: ["learning", "student", "belajar", "siswa"] },
  { match: "/branches", keywords: ["branch", "cabang", "lokasi", "campus", "kampus"] },
  { match: "/members", keywords: ["users", "people", "staff", "invite", "anggota", "pengguna", "user"] },
  { match: "/roles", keywords: ["permissions", "access", "rbac", "peran", "izin", "hak akses"] },
  { match: "/courses", keywords: ["subjects", "curriculum", "kursus", "pelajaran", "materi"] },
  { match: "/offerings", keywords: ["cohorts", "sections", "kelas", "jadwal", "angkatan"] },
  { match: "/question-bank", keywords: ["questions", "quiz", "bank soal", "pertanyaan"] },
  { match: "/assessments", keywords: ["quiz", "exam", "test", "asesmen", "evaluasi", "ujian"] },
  { match: "/assignments", keywords: ["homework", "task", "tugas"] },
  { match: "/evaluation", keywords: ["review", "grading", "penilaian", "koreksi"] },
  { match: "/grades", keywords: ["gradebook", "score", "nilai", "rapor"] },
  { match: "/calendar", keywords: ["schedule", "agenda", "kalender", "jadwal"] },
  { match: "/media", keywords: ["video", "files", "uploads", "pustaka media", "berkas"] },
  { match: "/certificates", keywords: ["diploma", "credential", "sertifikat", "ijazah"] },
  { match: "/notifications", keywords: ["alerts", "inbox", "notifikasi", "pemberitahuan"] },
  { match: "/live/", keywords: ["classroom", "meeting", "video", "kelas live", "sesi langsung"] },
  { match: "/exams/", keywords: ["cbt", "proctor", "incidents", "ujian", "pengawasan"] },
  { match: "/ai/", keywords: ["assistant", "copilot", "authoring", "tutor", "ai", "kecerdasan"] },
  { match: "/ai/settings", keywords: ["settings", "pengaturan", "setelan", "model", "retention", "consent"] },
  { match: "/school/", keywords: ["academic", "roster", "attendance", "report cards", "tuition", "sekolah", "spp", "absensi"] },
  { match: "/university/", keywords: ["campus", "semester", "faculty", "universitas", "krs", "nilai"] },
  { match: "/corporate/", keywords: ["employee", "competency", "training", "korporat", "karyawan", "kompetensi"] },
  { match: "/community", keywords: ["feed", "moderation", "groups", "achievements", "komunitas", "forum"] },
  { match: "/commerce", keywords: ["storefront", "checkout", "orders", "listings", "toko", "pesanan", "penjualan"] },
  { match: "/reports", keywords: ["analytics", "exports", "csv", "laporan", "ekspor", "analitik"] },
  { match: "/integrations", keywords: ["webhooks", "api", "imports", "integrasi", "impor"] },
  { match: "/automation", keywords: ["rules", "workflows", "runs", "otomatisasi", "aturan"] },
  { match: "/settings/branding", keywords: ["settings", "pengaturan", "setelan", "logo", "theme", "color", "warna", "tampilan", "brand"] },
  { match: "/modules", keywords: ["settings", "pengaturan", "features", "addons", "modul", "fitur"] },
  { match: "/billing", keywords: ["settings", "pengaturan", "subscription", "plan", "invoice", "usage", "tagihan", "langganan", "kuota"] },
  { match: "/settings/privacy", keywords: ["settings", "pengaturan", "gdpr", "retention", "privasi", "data"] },
  { match: "/settings/audit", keywords: ["settings", "pengaturan", "logs", "security", "support", "audit", "keamanan"] },
  { match: "/settings/white-label", keywords: ["settings", "pengaturan", "domain", "custom", "white-label"] },
];

function keywordsForRoute(href: string, extra: string[] = []): string[] {
  const collected = new Set<string>(extra);
  for (const entry of ROUTE_KEYWORDS) {
    if (href.includes(entry.match)) {
      for (const word of entry.keywords) collected.add(word);
    }
  }
  return Array.from(collected);
}

function hasAnyRole(membership: MembershipVM, roles: RoleKey[]): boolean {
  return roles.some((role) => membership.roles.includes(role));
}

function defaultTenantRoute(membership: MembershipVM): string {
  if (membership.modes.includes("manage")) return `/t/${membership.slug}/overview`;
  if (membership.modes.includes("teach")) return `/t/${membership.slug}/teach`;
  return `/t/${membership.slug}/learn`;
}

export interface BuildSpotlightInput {
  session: SessionVM | null;
  activeMembership: MembershipVM | null;
  variant: "tenant" | "platform" | "account";
  pathname: string;
  locale: Locale;
  collapsed: boolean;
  isDemo?: boolean;
}

export function buildSpotlightItems({
  session,
  activeMembership,
  variant,
  pathname,
  locale,
  collapsed,
  isDemo,
}: BuildSpotlightInput): SpotlightItem[] {
  const items: SpotlightItem[] = [];
  const seenHrefs = new Set<string>();

  if (activeMembership && session) {
    const slug = activeMembership.slug;
    const orderedModes: WorkspaceMode[] = [
      session.mode,
      ...activeMembership.modes.filter((mode) => mode !== session.mode),
    ];

    for (const mode of orderedModes) {
      const groups = tenantNavigation(activeMembership, slug, mode, isDemo);
      const isActiveMode = mode === session.mode;
      for (const navGroup of groups) {
        for (const navItem of navGroup.items) {
          if (seenHrefs.has(navItem.href)) continue;
          seenHrefs.add(navItem.href);
          const isSettings = navGroup.label === "Settings" || navItem.href.endsWith("/ai/settings");
          const current = pathname === navItem.href;
          items.push({
            id: `nav:${navItem.href}`,
            group: isSettings ? "Settings" : "Navigation",
            label: navItem.label,
            subtitleParts: isActiveMode ? [navGroup.label] : [MODE_LABEL[mode], navGroup.label],
            keywords: keywordsForRoute(navItem.href, [navGroup.label, MODE_LABEL[mode]]),
            icon: navItem.icon,
            badge: current ? "Current" : undefined,
            active: current,
            action: {
              kind: "navigate",
              href: navItem.href,
              mode: isActiveMode ? undefined : mode,
            },
          });
        }
      }
    }

    const pushSecondary = (
      href: string,
      label: string,
      subtitleParts: string[],
      icon: IconName,
      extraKeywords: string[],
      isSettings = false,
    ) => {
      if (seenHrefs.has(href)) return;
      seenHrefs.add(href);
      const current = pathname === href;
      items.push({
        id: `nav:${href}`,
        group: isSettings ? "Settings" : "Navigation",
        label,
        subtitleParts,
        keywords: keywordsForRoute(href, extraKeywords),
        icon,
        badge: current ? "Current" : undefined,
        active: current,
        action: { kind: "navigate", href },
      });
    };

    if (hasAnyRole(activeMembership, ["owner", "admin", "branch_admin", "instructor", "evaluator"])) {
      pushSecondary(
        `/t/${slug}/exams/sessions`,
        "CBT sessions",
        ["Examinations"],
        "clock",
        ["exams", "cbt", "sessions", "ujian"],
      );
      pushSecondary(
        `/t/${slug}/exams/incidents`,
        "Exam incidents",
        ["Examinations"],
        "alert",
        ["exams", "incidents", "accommodations", "proctor", "ujian", "insiden"],
      );
    }

    if (activeMembership.modules.includes("Commerce")) {
      pushSecondary(
        `/t/${slug}/commerce`,
        "Storefront",
        ["Commerce"],
        "credit-card",
        ["catalog", "store", "shop", "toko", "kursus"],
      );
      pushSecondary(
        `/t/${slug}/commerce/my-orders`,
        "My orders",
        ["Commerce"],
        "folder",
        ["orders", "receipts", "purchases", "pesanan", "pembelian"],
      );
    }

    if (hasAnyRole(activeMembership, ["owner", "admin"])) {
      pushSecondary(
        `/t/${slug}/integrations/imports`,
        "Import mapping",
        ["Operations"],
        "upload",
        ["csv", "import", "roster", "impor", "integrasi"],
      );
      if (activeMembership.modules.includes("Automation")) {
        pushSecondary(
          `/t/${slug}/automation/runs`,
          "Automation runs",
          ["Operations"],
          "activity",
          ["jobs", "logs", "automation", "otomatisasi", "riwayat"],
        );
      }
    }

    if (
      activeMembership.preset === "school" &&
      hasAnyRole(activeMembership, SCHOOL_ROLES["SC-07"] ?? [])
    ) {
      pushSecondary(
        `/t/${slug}/guardian`,
        "Guardian portal",
        ["School"],
        "users",
        ["parent", "guardian", "child", "orang tua", "wali"],
      );
    }
  }

  for (const accountGroup of accountGroups) {
    for (const item of accountGroup.items) {
      const current = pathname === item.href;
      const isProfile = item.href === "/account/profile";
      items.push({
        id: `account:${item.href}`,
        group: "Account",
        label: item.label,
        subtitle:
          isProfile && session?.user
            ? `${session.user.name} · ${session.user.email}`
            : undefined,
        subtitleParts: !isProfile ? ["Account"] : undefined,
        keywords: [
          "account",
          "user",
          "akun",
          "pengguna",
          "profil",
          "profile",
          "preferences",
          "preferensi",
          "settings",
          "pengaturan",
          "password",
          "security",
          "keamanan",
          "language",
          "bahasa",
          ...(session?.user ? [session.user.name, session.user.email] : []),
        ],
        icon: item.icon,
        badge: current ? "Current" : undefined,
        active: current,
        action: { kind: "navigate", href: item.href },
      });
    }
  }

  if (session?.memberships.length) {
    for (const membership of session.memberships) {
      const isCurrent = membership.tenantId === activeMembership?.tenantId;
      items.push({
        id: `workspace:${membership.tenantId}`,
        group: "Workspaces",
        label: membership.tenantName,
        subtitle: `${membership.planName} · ${membership.roles.join(", ")}`,
        keywords: [
          "workspace",
          "tenant",
          "organization",
          "switch",
          "ruang kerja",
          "ganti",
          membership.slug,
          membership.preset,
          ...membership.roles,
        ],
        icon: "building",
        badge: isCurrent ? "Active" : undefined,
        active: isCurrent,
        action: {
          kind: "switch-tenant",
          tenantId: membership.tenantId,
          href: defaultTenantRoute(membership),
        },
      });
    }
  }

  if (variant === "tenant" && activeMembership && session && activeMembership.branches.length > 1) {
    const allActive = session.activeBranchId === "all";
    items.push({
      id: "branch:all",
      group: "Branches",
      label: "All branches",
      subtitle: activeMembership.tenantName,
      keywords: ["branch", "cabang", "all", "semua", "scope", "cakupan"],
      icon: "workflow",
      badge: allActive ? "Active" : undefined,
      active: allActive,
      action: { kind: "switch-branch", branchId: "all" },
    });
    for (const branch of activeMembership.branches) {
      const active = session.activeBranchId === branch.id;
      items.push({
        id: `branch:${branch.id}`,
        group: "Branches",
        label: branch.name,
        subtitle: `${branch.code} · ${activeMembership.tenantName}`,
        keywords: ["branch", "cabang", "lokasi", branch.code, branch.name],
        icon: "workflow",
        badge: active ? "Active" : undefined,
        active,
        action: { kind: "switch-branch", branchId: branch.id },
      });
    }
  }

  if (session?.user.platformAccess || variant === "platform") {
    for (const group of platformGroups) {
      for (const item of group.items) {
        const current = pathname === item.href;
        const label = item.label === "Settings" ? "Platform settings" : item.label;
        items.push({
          id: `platform:${item.href}`,
          group: "Platform",
          label,
          subtitleParts: ["Platform", "Control plane"],
          keywords: [
            "platform",
            "control plane",
            "superadmin",
            "tenants",
            "plans",
            "settings",
            "pengaturan",
            item.label,
          ],
          icon: item.icon,
          badge: current ? "Current" : undefined,
          active: current,
          action: { kind: "navigate", href: item.href },
        });
      }
    }
  }

  if (variant === "tenant" && activeMembership && session && activeMembership.modes.length > 1) {
    const modeTargets: Record<WorkspaceMode, string> = {
      manage: `/t/${activeMembership.slug}/overview`,
      teach: `/t/${activeMembership.slug}/teach`,
      learn: `/t/${activeMembership.slug}/learn`,
    };
    const modeLabels: Record<WorkspaceMode, string> = {
      manage: "Switch to Manage mode",
      teach: "Switch to Teach mode",
      learn: "Switch to Learn mode",
    };
    for (const mode of activeMembership.modes) {
      const current = session.mode === mode;
      items.push({
        id: `action:mode:${mode}`,
        group: "Quick actions",
        label: modeLabels[mode],
        subtitleParts: ["Workspace mode", MODE_LABEL[mode]],
        keywords: ["mode", "manage", "teach", "learn", "kelola", "ajar", "belajar", "switch", "ganti"],
        icon: "layers",
        badge: current ? "Active" : undefined,
        active: current,
        action: { kind: "switch-mode", mode, href: modeTargets[mode] },
      });
    }
  }

  items.push({
    id: `action:locale:${locale === "en" ? "id" : "en"}`,
    group: "Quick actions",
    label: locale === "en" ? "Switch language to Bahasa Indonesia" : "Switch language to English",
    subtitleParts: ["Interface language"],
    keywords: ["language", "bahasa", "indonesia", "english", "locale", "i18n", "translate", "terjemahan"],
    icon: "globe",
    action: { kind: "set-locale", locale: locale === "en" ? "id" : "en" },
  });

  items.push({
    id: "action:toggle-sidebar",
    group: "Quick actions",
    label: collapsed ? "Expand sidebar" : "Collapse sidebar",
    subtitleParts: ["Workspace"],
    keywords: ["sidebar", "rail", "menu", "collapse", "expand", "bilah samping", "ciutkan"],
    icon: "menu",
    action: { kind: "toggle-sidebar" },
  });

  return items;
}

export function formatSpotlightSubtitle(item: SpotlightItem, t: Translator): string | undefined {
  if (item.subtitle) return item.subtitle;
  if (item.subtitleParts?.length) {
    return item.subtitleParts.map((part) => t(part)).join(" · ");
  }
  return undefined;
}

function isSubsequence(needle: string, haystack: string): boolean {
  if (!needle) return true;
  let ni = 0;
  for (let hi = 0; hi < haystack.length && ni < needle.length; hi++) {
    if (haystack[hi] === needle[ni]) ni++;
  }
  return ni === needle.length;
}

function scoreToken(
  token: string,
  title: string,
  rawTitle: string,
  subtitle: string,
  group: string,
  keywords: string,
  hrefText: string,
): number {
  if (title === token || rawTitle === token) return 100;
  if (title.startsWith(token) || rawTitle.startsWith(token)) return 80;
  const wordPrefix = title.split(/[\s/&·-]+/).some((part) => part.startsWith(token));
  if (wordPrefix) return 65;
  if (title.includes(token) || rawTitle.includes(token)) return 50;
  if (keywords.includes(token) || subtitle.includes(token)) return 35;
  if (group.includes(token) || hrefText.includes(token)) return 20;
  if (token.length >= 2 && (isSubsequence(token, title) || isSubsequence(token, rawTitle))) return 12;
  return 0;
}

export function filterSpotlightItems(
  items: SpotlightItem[],
  query: string,
  t: Translator = (m) => m,
): SpotlightItem[] {
  const trimmed = query.trim().toLowerCase();
  if (!trimmed) {
    const rank = new Map(SPOTLIGHT_GROUP_ORDER.map((group, index) => [group, index]));
    return [...items].sort((a, b) => (rank.get(a.group) ?? 99) - (rank.get(b.group) ?? 99));
  }

  const tokens = trimmed.split(/\s+/).filter(Boolean);
  const scored: Array<{ item: SpotlightItem; score: number; order: number }> = [];

  items.forEach((item, order) => {
    const title = t(item.label).toLowerCase();
    const rawTitle = item.label.toLowerCase();
    const subtitle = (formatSpotlightSubtitle(item, t) ?? "").toLowerCase();
    const group = `${item.group} ${t(item.group)}`.toLowerCase();
    const keywords = item.keywords.join(" ").toLowerCase();
    const hrefText =
      item.action.kind === "navigate" || item.action.kind === "switch-tenant" || item.action.kind === "switch-mode"
        ? item.action.href.toLowerCase()
        : "";

    let total = 0;
    for (const token of tokens) {
      const partScore = scoreToken(token, title, rawTitle, subtitle, group, keywords, hrefText);
      if (partScore === 0) return;
      total += partScore;
    }
    scored.push({ item, score: total, order });
  });

  scored.sort((a, b) => b.score - a.score || a.order - b.order);
  return scored.map((entry) => entry.item);
}
